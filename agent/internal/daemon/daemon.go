package daemon

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"log/slog"
	"math/big"
	"net"
	"slices"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/LunarLabsLLC/Ark/agent/internal/disk"
	"github.com/LunarLabsLLC/Ark/agent/internal/identity"
	"github.com/LunarLabsLLC/Ark/agent/internal/inventory"
	"github.com/LunarLabsLLC/Ark/agent/internal/link"
	"github.com/LunarLabsLLC/Ark/agent/internal/policy"
	"github.com/LunarLabsLLC/Ark/agent/internal/queue"
	"github.com/LunarLabsLLC/Ark/packages/contracts/agentapi"
	"github.com/LunarLabsLLC/Ark/packages/engine"
)

const (
	shortestPause = time.Second
	longestPause  = 2 * time.Minute
	untilConfirm  = 10 * time.Second
	betweenBeats  = time.Minute
	betweenTests  = time.Hour
	longestTest   = 30 * time.Second
	longestOrder  = 2 * time.Minute
)

var ErrEnded = errors.New("the identity of this machine has ended")

type Options struct {
	Folder    string
	Policy    string
	Root      uint32
	Proc      string
	Isolation string
	Status    string
	Version   string
	Log       *slog.Logger
}

type daemon struct {
	Options
	held       identity.Identity
	connection *identity.Connection
	queue      *queue.Queue
	client     *link.Client
	status     *status
}

func Run(ctx context.Context, options Options) error {
	lock, err := disk.Lock(options.Folder)
	if err != nil {
		return err
	}
	defer lock.Close()
	held, err := identity.Load(options.Folder)
	if err != nil {
		return err
	}
	certificate, err := held.TLS()
	if err != nil {
		return err
	}
	connection, err := identity.OpenConnection(options.Folder)
	if err != nil {
		return err
	}
	waiting, err := queue.Open(options.Folder)
	if err != nil {
		return err
	}
	client, err := link.New(held.Address, held.Authority, certificate)
	if err != nil {
		return err
	}
	d := &daemon{Options: options, held: held, connection: connection, queue: waiting, client: client, status: &status{path: options.Status}}
	d.status.set(Connecting, false)
	d.keep(ctx, agentapi.Report{Kind: agentapi.Started, At: time.Now().UTC()})
	group, ctx := errgroup.WithContext(ctx)
	group.Go(func() error { return d.follow(ctx) })
	group.Go(func() error { return d.tell(ctx) })
	err = group.Wait()
	if err == nil {
		d.status.set(notRunning, true)
	}
	return err
}

func (d *daemon) keep(ctx context.Context, report agentapi.Report) {
	if err := d.queue.Add(report); err != nil {
		d.Log.ErrorContext(ctx, "a report could not be kept", "kind", report.Kind, "cause", err.Error())
	}
}

func between(least, most time.Duration) time.Duration {
	extra, _ := rand.Int(rand.Reader, big.NewInt(int64(most-least)+1))
	return least + time.Duration(extra.Int64())
}

func pause(ctx context.Context, least, most time.Duration) {
	timer := time.NewTimer(between(least, most))
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}

type tries int

func (t *tries) wait(ctx context.Context) {
	most := longestPause
	if *t < 7 {
		most = min(longestPause, shortestPause<<*t)
		*t++
	}
	pause(ctx, 0, most)
}

func (d *daemon) failed(ctx context.Context, doing string, err error) error {
	state, ends := Unreachable, false
	switch {
	case link.Refused(err, "not_confirmed"):
		state = Unconfirmed
	case link.Refused(err, "machine_revoked"):
		state, ends = Revoked, true
	case link.Refused(err, "machine_stopped"):
		state, ends = Stopped, true
	case link.Refused(err, "unknown_machine"):
		state, ends = Replaced, true
	case time.Now().After(d.client.Certificate().Leaf.NotAfter):
		state, ends = Expired, link.Expired(err)
	}
	if d.status.set(state, ends) {
		d.Log.WarnContext(ctx, "no connection to Ark", "doing", doing, "state", state, "cause", err.Error())
	}
	if ends {
		return ErrEnded
	}
	return nil
}

func (d *daemon) reached(ctx context.Context) {
	if d.status.set(Connected, false) {
		d.queue.Ring()
		d.Log.InfoContext(ctx, "connected to Ark")
	}
}

func (d *daemon) follow(ctx context.Context) error {
	var failures tries
	full := ""
	for ctx.Err() == nil {
		problem := d.queue.Problem()
		if problem != full {
			full = problem
			d.Log.WarnContext(ctx, "the queue of reports has changed", "problem", problem)
		}
		if problem != "" {
			pause(ctx, betweenBeats/4, betweenBeats/2)
			continue
		}
		d.work(ctx)
		list, err := d.client.Orders(ctx, d.connection.Shown().String(), d.queue.LastOrder())
		if ctx.Err() != nil {
			continue
		}
		if link.Refused(err, "not_confirmed") {
			_ = d.failed(ctx, "wait for orders", err)
			pause(ctx, untilConfirm/2, untilConfirm)
			continue
		}
		if err != nil {
			if err := d.failed(ctx, "wait for orders", err); err != nil {
				return err
			}
			failures.wait(ctx)
			continue
		}
		d.reached(ctx)
		if err := errors.Join(d.connection.Advance(), d.queue.Store(list.Orders)); err != nil {
			d.Log.ErrorContext(ctx, "the answer of Ark cannot be stored", "cause", err.Error())
			failures.wait(ctx)
			continue
		}
		failures = 0
	}
	return nil
}

func (d *daemon) work(ctx context.Context) {
	for _, order := range d.queue.Orders() {
		if ctx.Err() != nil {
			return
		}
		report := d.carryOut(ctx, order)
		if ctx.Err() != nil {
			return
		}
		report.Order, report.At = order.Number, time.Now().UTC()
		d.Log.InfoContext(ctx, "order", "number", order.Number, "kind", order.Kind, "result", report.Kind, "reason", report.Reason)
		d.keep(ctx, report)
	}
}

func (d *daemon) carryOut(ctx context.Context, order agentapi.Order) agentapi.Report {
	allowed := policy.Read(d.Policy, d.Root)
	switch {
	case allowed.Problem != "":
		return agentapi.Report{Kind: agentapi.Refused, Reason: allowed.Problem}
	case !slices.Contains(agentapi.OrderKinds, order.Kind):
		return agentapi.Report{Kind: agentapi.Refused, Reason: "unknown_kind"}
	case !slices.Contains(allowed.AllowedOrders, order.Kind):
		return agentapi.Report{Kind: agentapi.Refused, Reason: "outside_policy"}
	}
	switch order.Kind {
	case agentapi.InventoryScan:
		return d.scan(ctx)
	}
	return agentapi.Report{Kind: agentapi.Refused, Reason: "unknown_kind"}
}

func (d *daemon) scan(ctx context.Context) agentapi.Report {
	done := make(chan agentapi.Report, 1)
	go func() {
		found, err := inventory.Scan(d.Proc)
		if err != nil {
			d.Log.ErrorContext(ctx, "the inventory failed", "cause", err.Error())
			done <- agentapi.Report{Kind: agentapi.Failed, Reason: "unreadable"}
			return
		}
		done <- agentapi.Report{Kind: agentapi.Done, Inventory: &found}
	}()
	select {
	case report := <-done:
		return report
	case <-ctx.Done():
	case <-time.After(longestOrder):
	}
	return agentapi.Report{Kind: agentapi.Failed, Reason: "timed_out"}
}

func (d *daemon) tell(ctx context.Context) error {
	var failures tries
	var tested time.Time
	isolation := agentapi.IsolationUnavailable
	for ctx.Err() == nil {
		if time.Since(tested) > betweenTests {
			tested, isolation = time.Now(), testIsolation(ctx, d.Isolation)
		}
		more, err := d.send(ctx, isolation)
		if err != nil && ctx.Err() == nil {
			if err := d.failed(ctx, "report", err); err != nil {
				return err
			}
			if !link.Refused(err, "not_confirmed") {
				failures.wait(ctx)
				continue
			}
		}
		if err == nil {
			d.reached(ctx)
		}
		failures = 0
		if more {
			continue
		}
		d.renew(ctx)
		beat := time.NewTimer(between(betweenBeats/2, betweenBeats))
		select {
		case <-ctx.Done():
		case <-beat.C:
		case <-d.queue.Fresh():
		}
		beat.Stop()
	}
	return nil
}

func (d *daemon) send(ctx context.Context, isolation string) (more bool, err error) {
	reports, err := d.queue.Next()
	if err != nil {
		return false, err
	}
	received, err := d.report(ctx, isolation, reports)
	switch {
	case err == nil:
		err = d.queue.Received(received.LastReport)
	case link.Unacceptable(err) && len(reports) > 0:
		if _, alone := d.report(ctx, isolation, []agentapi.Report{}); alone != nil {
			return false, alone
		}
		d.Log.WarnContext(ctx, "Ark has refused reports", "first", reports[0].Number, "count", len(reports), "cause", err.Error())
		err = d.queue.Refused(reports)
	default:
		return false, err
	}
	if err != nil {
		d.Log.ErrorContext(ctx, "the answer of Ark cannot be stored", "cause", err.Error())
		return false, nil
	}
	left, _ := d.queue.Count()
	return len(reports) > 0 && left > 0, nil
}

func (d *daemon) report(ctx context.Context, isolation string, reports []agentapi.Report) (received agentapi.Received, err error) {
	waiting, lost := d.queue.Count()
	batch := agentapi.Batch{Reports: reports, Heartbeat: agentapi.Heartbeat{
		Version: d.Version, Platform: platform(), Isolation: isolation, Problem: d.queue.Problem(), WaitingReports: waiting, LostReports: lost, Policy: policy.Read(d.Policy, d.Root),
	}}
	err = d.connection.Use(func(shown identity.Pair) (err error) {
		received, err = d.client.Report(ctx, shown.String(), batch)
		return err
	})
	return received, err
}

func (d *daemon) renew(ctx context.Context) {
	if !identity.NeedsRenewal(d.client.Certificate(), time.Now()) {
		return
	}
	request, err := d.held.Request()
	if err != nil {
		d.Log.ErrorContext(ctx, "the certificate cannot be renewed", "cause", err.Error())
		return
	}
	next := d.held
	err = d.connection.Use(func(shown identity.Pair) error {
		answer, err := d.client.Renew(ctx, shown.String(), agentapi.Renewal{CertificateRequest: request})
		next.Certificate = answer.Certificate
		return err
	})
	if err == nil {
		certificate, broken := next.TLS()
		if err = broken; err == nil {
			err = next.Save(d.Folder)
		}
		if err == nil {
			d.held = next
			d.client.Replace(certificate)
			d.Log.InfoContext(ctx, "the certificate was renewed", "until", certificate.Leaf.NotAfter)
			return
		}
	}
	d.Log.WarnContext(ctx, "the certificate was not renewed", "until", d.client.Certificate().Leaf.NotAfter, "cause", err.Error())
}

func testIsolation(ctx context.Context, socket string) string {
	ctx, cancel := context.WithTimeout(ctx, longestTest)
	defer cancel()
	conn, err := new(net.Dialer).DialContext(ctx, "unix", socket)
	if err != nil {
		return agentapi.IsolationUnavailable
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(longestTest))
	said, err := io.ReadAll(io.LimitReader(conn, 200))
	switch engine.Code(strings.TrimSpace(string(said))) {
	case engine.Complete:
		return agentapi.IsolationComplete
	case engine.Closed:
		return agentapi.IsolationClosed
	}
	if err != nil {
		return agentapi.IsolationUnavailable
	}
	return agentapi.IsolationFailed
}

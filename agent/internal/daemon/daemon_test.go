package daemon_test

import (
	"bytes"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LunarLabsLLC/Ark/agent/internal/daemon"
	"github.com/LunarLabsLLC/Ark/agent/internal/disk"
	"github.com/LunarLabsLLC/Ark/agent/internal/enrollment"
	"github.com/LunarLabsLLC/Ark/agent/internal/identity"
	"github.com/LunarLabsLLC/Ark/agent/internal/link"
	"github.com/LunarLabsLLC/Ark/agent/internal/queue"
	"github.com/LunarLabsLLC/Ark/packages/contracts/agentapi"
	"github.com/LunarLabsLLC/Ark/packages/engine"
)

const scanning = `allowed_orders = ["inventory.scan"]`

func (a *ark) enroll(options daemon.Options) {
	a.t.Helper()
	if _, err := enrollment.Enroll(a.t.Context(), options.Folder, a.server.URL, a.token); err != nil {
		a.t.Fatal(err)
	}
}

func (a *ark) order(number int64, kind string) {
	a.change(func() { a.orders = append(a.orders, agentapi.Order{Number: number, Kind: kind}) })
}

func (a *ark) told() (kinds string) {
	for i, report := range a.reports {
		if report.Number != int64(i+3) {
			a.t.Errorf("report %d has the number %d", i, report.Number)
		}
		kinds += strings.TrimSpace(fmt.Sprintf("%s %s", report.Kind, report.Reason)) + "; "
	}
	return kinds
}

func TestG3(t *testing.T) { t.Run("agent-token-hidden", testTokenHidden) }

func testTokenHidden(t *testing.T) {
	t.Parallel()
	a := newArk(t)
	options, _ := settings(t, scanning)
	text, err := a.token.Text()
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(file, []byte(text+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	for _, given := range [][]string{{a.server.URL, text}, {text}, {a.server.URL, "--token", text}, {a.server.URL, "--token-file", text}, {}, {"http://ark.test", "--token-file", file}} {
		err := enrollment.Command(t.Context(), options.Folder, given, &out)
		if err == nil || strings.Contains(err.Error(), a.token.Secret) {
			t.Errorf("%d arguments: %v", len(given), err)
		}
	}
	other := newArk(t)
	stranger := other.token
	stranger.Authority = a.token.Authority
	wrong := a.token
	wrong.Secret = "marked-wrong"
	stolen := a.start(&x509.Certificate{IPAddresses: []net.IP{net.IPv4(127, 0, 0, 2)}, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}})
	posing := a.start(&x509.Certificate{IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)}, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}})
	closed := a.start(&x509.Certificate{})
	closed.Close()
	for what, c := range map[string]struct {
		address string
		token   agentapi.Token
		want    error
	}{
		"another authority":             {other.server.URL, stranger, link.ErrOther},
		"a certificate for another":     {stolen.URL, a.token, link.ErrOther},
		"the certificate of a machine":  {posing.URL, a.token, link.ErrOther},
		"a token that Ark does not use": {a.server.URL, wrong, nil},
		"nobody there":                  {closed.URL, a.token, nil},
	} {
		_, err := enrollment.Enroll(t.Context(), options.Folder, c.address, c.token)
		if err == nil || strings.Contains(err.Error(), "marked-") || c.want != nil && !errors.Is(err, c.want) {
			t.Errorf("%s: %v", what, err)
		}
		if _, err := identity.Load(options.Folder); !errors.Is(err, identity.ErrNotEnrolled) {
			t.Errorf("%s: the machine has an identity", what)
		}
	}
	a.change(func() { a.lose = 1 })
	if _, err := enrollment.Enroll(t.Context(), options.Folder, a.server.URL, a.token); err == nil || strings.Contains(err.Error(), "marked-") {
		t.Errorf("a lost answer: %v", err)
	}
	if err := enrollment.Command(t.Context(), options.Folder, []string{a.server.URL + "/", "--token-file", file}, &out); err != nil {
		t.Fatal(err)
	}
	held, err := identity.Load(options.Folder)
	if err != nil {
		t.Fatal(err)
	}
	pin, err := held.Fingerprint()
	if err != nil || !strings.Contains(out.String(), pin.String()) || strings.Contains(out.String(), a.token.Secret) {
		t.Errorf("the output is %q, %v", out.String(), err)
	}
	if err := filepath.Walk(options.Folder, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		raw, err := os.ReadFile(path)
		if bytes.Contains(raw, []byte(a.token.Secret)) || info.Mode().Perm()&0o077 != 0 {
			t.Errorf("%s has the token or can be read by others", path)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	lock, err := disk.Lock(options.Folder)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if _, err := enrollment.Enroll(t.Context(), options.Folder, a.server.URL, a.token); !errors.Is(err, disk.ErrInUse) {
		t.Errorf("enrolling beside a running agent: %v", err)
	}
}

func TestLostAnswersAndRestarts(t *testing.T) {
	t.Parallel()
	a := newArk(t)
	options, said := settings(t, scanning)
	a.enroll(options)
	a.order(5, agentapi.InventoryScan)
	for round := range 3 {
		stop, _ := start(t, options)
		a.until("the agent has started", func() bool { return len(a.reports) > round })
		a.change(func() { a.lose = 4 })
		a.until("four answers are lost", func() bool { return a.lose == 0 })
		if err := stop(); err != nil {
			t.Fatal(err)
		}
	}
	a.order(6, agentapi.InventoryScan)
	stop, _ := start(t, options)
	a.until("the second order has ended", func() bool { return strings.Count(a.told(), agentapi.Done) == 2 })
	a.until("the orders are confirmed", func() bool { return a.confirmed == 6 })
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	a.change(func() {
		if a.copies != 0 || strings.Count(a.told(), agentapi.Started) != 4 {
			t.Errorf("%d requests look like a copy, and the reports are %s", a.copies, a.told())
		}
		for _, report := range a.reports {
			if report.Kind == agentapi.Done && (report.Inventory == nil || len(report.Inventory.FileSystems) == 0) {
				t.Error("a scan has no file system")
			}
		}
		if beat := a.beats[0]; beat.Version != options.Version || beat.Isolation != agentapi.IsolationUnavailable || beat.Policy.Problem != "" {
			t.Errorf("the heartbeat is %+v", beat)
		}
	})
	if strings.Contains(said.String(), a.last) || strings.Contains(said.String(), "marked-") {
		t.Error("the log has a connection value or the token")
	}
}

func TestThreat1(t *testing.T) {
	t.Parallel()
	t.Run("agent-outside-policy", func(t *testing.T) {
		a := newArk(t)
		options, _ := settings(t, `allowed_orders = []`)
		a.enroll(options)
		stop, _ := start(t, options)
		number := int64(4)
		want := agentapi.Started + "; "
		carry := func(kind, result string) {
			t.Helper()
			number++
			a.order(number, kind)
			want += result + "; "
			a.until(want, func() bool { return a.told() == want })
		}
		carry(agentapi.InventoryScan, agentapi.Refused+" outside_policy")
		allow(t, options, scanning+"\nhooks = true")
		carry(agentapi.InventoryScan, agentapi.Refused+" policy_invalid")
		if err := os.Remove(options.Policy); err != nil {
			t.Fatal(err)
		}
		carry(agentapi.InventoryScan, agentapi.Refused+" policy_missing")
		allow(t, options, scanning)
		if err := os.Chmod(options.Policy, 0o666); err != nil {
			t.Fatal(err)
		}
		carry(agentapi.InventoryScan, agentapi.Refused+" policy_open")
		if err := os.Chmod(options.Policy, 0o644); err != nil {
			t.Fatal(err)
		}
		carry("shell.run", agentapi.Refused+" unknown_kind")
		for _, kind := range agentapi.OrderKinds {
			carry(kind, agentapi.Done)
		}
		if err := stop(); err != nil {
			t.Fatal(err)
		}
	})
}

func ends(t *testing.T, options daemon.Options, ended <-chan error, state string) {
	t.Helper()
	select {
	case err := <-ended:
		if !errors.Is(err, daemon.ErrEnded) {
			t.Errorf("the agent ends with %v", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the agent goes on")
	}
	var out strings.Builder
	if err := daemon.Show(options, &out); err != nil || !strings.Contains(out.String(), state) {
		t.Errorf("the status is %s, %v", out.String(), err)
	}
}

func TestAnIdentityThatEnds(t *testing.T) {
	t.Parallel()
	for code, state := range map[string]string{"machine_revoked": daemon.Revoked, "machine_stopped": daemon.Stopped, "unknown_machine": daemon.Replaced} {
		t.Run(code, func(t *testing.T) {
			t.Parallel()
			a := newArk(t)
			options, _ := settings(t, scanning)
			a.enroll(options)
			a.change(func() { a.refusal = "not_confirmed" })
			_, ended := start(t, options)
			a.until("Ark has refused two requests", func() bool { return a.refused > 1 && len(a.beats) > 0 })
			a.shows(options, daemon.Unconfirmed)
			select {
			case err := <-ended:
				t.Fatalf("the agent has not waited: %v", err)
			case <-time.After(100 * time.Millisecond):
			}
			var out strings.Builder
			if err := daemon.Show(options, &out); err != nil || !strings.Contains(out.String(), daemon.Unconfirmed) || !strings.Contains(out.String(), "inventory.scan") {
				t.Errorf("the status is %s, %v", out.String(), err)
			}
			a.change(func() { a.refusal = code })
			ends(t, options, ended, state)
		})
	}
}

func TestAnExpiredCertificate(t *testing.T) {
	t.Parallel()
	t.Run("ends the agent when Ark says so too", func(t *testing.T) {
		t.Parallel()
		a := newArk(t)
		a.lasts = -time.Minute
		options, _ := settings(t, scanning)
		a.enroll(options)
		a.change(func() { a.away = true })
		_, ended := start(t, options)
		a.shows(options, daemon.Expired)
		a.until("it goes on without contact", func() bool { return a.missed > 4 })
		select {
		case err := <-ended:
			t.Fatalf("only the clock of the machine has ended the agent: %v", err)
		default:
		}
		a.change(func() { a.away = false })
		ends(t, options, ended, daemon.Expired)
	})
	t.Run("on an open connection", func(t *testing.T) {
		t.Parallel()
		a := newArk(t)
		a.lasts = 3 * time.Second
		options, _ := settings(t, scanning)
		a.enroll(options)
		a.change(func() { a.refusal = "certificate_expired" })
		_, ended := start(t, options)
		ends(t, options, ended, daemon.Expired)
		held, err := identity.Load(options.Folder)
		if err != nil {
			t.Fatal(err)
		}
		certificate, err := held.TLS()
		if err != nil || time.Now().Before(certificate.Leaf.NotAfter) {
			t.Errorf("only the clock of Ark has ended the agent, %v", err)
		}
	})
	t.Run("only on the clock of Ark", func(t *testing.T) {
		t.Parallel()
		a := newArk(t)
		options, _ := settings(t, scanning)
		a.enroll(options)
		a.change(func() { a.ahead = 60 * 24 * time.Hour })
		stop, _ := start(t, options)
		a.shows(options, daemon.Unreachable)
		a.change(func() { a.ahead = 0 })
		a.shows(options, daemon.Connected)
		if err := stop(); err != nil {
			t.Fatal(err)
		}
	})
}

func TestARefusedReportHoldsUpNoOther(t *testing.T) {
	t.Parallel()
	for _, status := range []int{http.StatusRequestEntityTooLarge, http.StatusUnprocessableEntity} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			t.Parallel()
			a := newArk(t)
			options, _ := settings(t, scanning)
			a.enroll(options)
			a.unfit = func(batch agentapi.Batch) int {
				if slices.ContainsFunc(batch.Reports, func(report agentapi.Report) bool { return report.Inventory != nil }) {
					return status
				}
				return 0
			}
			a.order(5, agentapi.InventoryScan)
			stop, _ := start(t, options)
			want := agentapi.Started + "; " + agentapi.Failed + " report_refused; "
			a.until(want, func() bool { return a.told() == want })
			a.change(func() { a.unfit = nil })
			a.order(6, agentapi.InventoryScan)
			want += agentapi.Done + "; "
			a.until(want, func() bool { return a.told() == want })
			a.change(func() {
				if lost := a.beats[len(a.beats)-1].LostReports; lost != 1 {
					t.Errorf("%d reports are lost, want 1", lost)
				}
			})
			if err := stop(); err != nil {
				t.Fatal(err)
			}
		})
	}
	t.Run("a heartbeat that Ark refuses", func(t *testing.T) {
		t.Parallel()
		a := newArk(t)
		options, _ := settings(t, scanning)
		a.enroll(options)
		a.unfit = func(agentapi.Batch) int { return http.StatusUnprocessableEntity }
		a.order(5, agentapi.InventoryScan)
		stop, _ := start(t, options)
		a.until("some heartbeats are refused", func() bool { return len(a.beats) > 4 })
		a.change(func() { a.unfit = nil })
		want := agentapi.Started + "; " + agentapi.Done + "; "
		a.until(want, func() bool { return a.told() == want })
		if err := stop(); err != nil {
			t.Fatal(err)
		}
	})
}

func TestRenewal(t *testing.T) {
	t.Parallel()
	a := newArk(t)
	a.lasts = 19 * 24 * time.Hour
	options, _ := settings(t, scanning)
	a.enroll(options)
	before, err := identity.Load(options.Folder)
	if err != nil {
		t.Fatal(err)
	}
	stop, _ := start(t, options)
	a.until("a new certificate", func() bool { return a.renewed == 1 })
	a.order(5, agentapi.InventoryScan)
	a.until("an order after it", func() bool { return strings.Contains(a.told(), agentapi.Done) })
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	after, err := identity.Load(options.Folder)
	if err != nil {
		t.Fatal(err)
	}
	certificate, err := after.TLS()
	if err != nil || after.Certificate == before.Certificate || !bytes.Equal(after.Key, before.Key) || identity.NeedsRenewal(certificate, time.Now()) || a.renewed != 1 {
		t.Errorf("the certificate until %v, renewed %d times, %v", certificate.Leaf.NotAfter, a.renewed, err)
	}
}

func TestAFolderThatCannotBeWrittenTakesNoOrder(t *testing.T) {
	t.Parallel()
	if os.Getuid() == 0 {
		t.Skip("root can write everywhere")
	}
	a := newArk(t)
	options, _ := settings(t, scanning)
	a.enroll(options)
	stop, _ := start(t, options)
	a.until("the agent waits for orders", func() bool { return a.confirmed == 4 && len(a.reports) == 1 })
	if err := os.Chmod(options.Folder, 0o500); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(options.Folder, 0o700) }()
	a.order(5, agentapi.InventoryScan)
	time.Sleep(time.Second)
	a.change(func() {
		if a.confirmed != 4 || len(a.reports) != 1 {
			t.Errorf("order %d is confirmed, reports %s", a.confirmed, a.told())
		}
	})
	if err := os.Chmod(options.Folder, 0o700); err != nil {
		t.Fatal(err)
	}
	a.until("the order ends when the folder can be written again", func() bool { return strings.Contains(a.told(), agentapi.Done) && a.copies == 0 })
	if err := stop(); err != nil {
		t.Fatal(err)
	}
}

func fill(t *testing.T, options daemon.Options, reports, size int) {
	t.Helper()
	for i := range reports {
		path := filepath.Join(options.Folder, "reports", fmt.Sprintf("%020d.json", i+3))
		if err := os.WriteFile(path, append([]byte("{}"), bytes.Repeat([]byte(" "), size-2)...), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAFullQueueAsksForNoOrder(t *testing.T) {
	t.Parallel()
	a := newArk(t)
	options, _ := settings(t, scanning)
	a.enroll(options)
	a.unfit = func(agentapi.Batch) int { return http.StatusServiceUnavailable }
	a.order(5, agentapi.InventoryScan)
	fill(t, options, queue.MostReports, 2)
	stop, _ := start(t, options)
	a.until("four heartbeats", func() bool { return len(a.beats) > 3 })
	a.change(func() {
		if beat := a.beats[len(a.beats)-1]; a.polls != 0 || beat.Problem != agentapi.QueueFull || beat.WaitingReports != queue.MostReports {
			t.Errorf("%d requests for orders, and the heartbeat is %+v", a.polls, beat)
		}
	})
	if err := stop(); err != nil {
		t.Fatal(err)
	}
}

func TestTheStatusHasTheLimitsOfTheQueue(t *testing.T) {
	t.Parallel()
	a := newArk(t)
	for what, c := range map[string]struct {
		reports, size int
		full          bool
	}{
		"one report less": {queue.MostReports - 1, 2, false},
		"all reports":     {queue.MostReports, 2, true},
		"one byte less":   {1, queue.MostBytes - 1, false},
		"all bytes":       {1, queue.MostBytes, true},
	} {
		options, _ := settings(t, scanning)
		a.enroll(options)
		fill(t, options, c.reports, c.size)
		room, problem := "yes\n", ""
		if c.full {
			room, problem = "no, the queue is full", agentapi.QueueFull
		}
		var out strings.Builder
		if err := daemon.Show(options, &out); err != nil || !strings.Contains(out.String(), "Room for reports: "+room) {
			t.Errorf("%s: the status is %s, %v", what, out.String(), err)
		}
		q, err := queue.Open(options.Folder)
		if err != nil {
			t.Fatal(err)
		}
		if got := q.Problem(); got != problem {
			t.Errorf("%s: the queue has the problem %q", what, got)
		}
	}
}

func TestIsolationIsWhatTheUnitSays(t *testing.T) {
	t.Parallel()
	for said, want := range map[string]string{
		string(engine.Complete): agentapi.IsolationComplete, string(engine.Closed): agentapi.IsolationClosed, string(engine.NoFilter): agentapi.IsolationFailed, "": agentapi.IsolationFailed,
	} {
		a := newArk(t)
		options, _ := settings(t, scanning)
		a.enroll(options)
		listener, err := new(net.ListenConfig).Listen(t.Context(), "unix", options.Isolation)
		if err != nil {
			t.Fatal(err)
		}
		go func() {
			conn, err := listener.Accept()
			if err == nil {
				_, _ = io.WriteString(conn, said)
				conn.Close()
			}
		}()
		stop, _ := start(t, options)
		a.until("a heartbeat", func() bool { return len(a.beats) > 0 })
		if got := a.beats[0].Isolation; got != want {
			t.Errorf("%q is %s, want %s", said, got, want)
		}
		if err := stop(); err != nil {
			t.Fatal(err)
		}
		listener.Close()
	}
}

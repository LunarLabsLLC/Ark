package runner

import (
	"context"
	"encoding/json"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/egress"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
	"github.com/LunarLabsLLC/Ark/packages/engine"
)

var policy = egress.Rules{Internal: func() []string { return nil }, Private: []string{"storage.test:9000", "other.test:9000", "redirect.test:9443"}}

func otherWays(t *testing.T) {
	job := fixture(t, engine.Check)
	blocked := func(network egress.Network, rules egress.Rules) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
		defer cancel()
		got := Run(ctx, job, network, rules)
		if got.Code != engine.TimedOut && got.Code != engine.Failed && got.Code != engine.MissingRepo {
			t.Fatalf("expected storage refusal or retry limit, got %s", got.Code)
		}
	}
	job.Place.Address = "https://" + recorder + ":9000"
	blocked(egress.Internet(), policy)
	job.Place.Address = "https://redirect.test:9443"
	blocked(egress.Internet(), policy)
	job.Place.Address = "https://storage.test:9000"
	network := egress.Internet()
	lookup := network.Lookup
	var calls atomic.Int32
	network.Lookup = func(ctx context.Context, host string) ([]netip.Addr, error) {
		if host == "storage.test" && calls.Add(1) > 1 {
			return []netip.Addr{netip.MustParseAddr(recorder)}, nil
		}
		return lookup(ctx, host)
	}
	dial := network.Dial
	network.Dial = func(ctx context.Context, to netip.AddrPort) (net.Conn, error) {
		conn, err := dial(ctx, to)
		if err == nil {
			_ = conn.Close()
		}
		return conn, err
	}
	rules := policy
	rules.Internal = func() []string { return []string{recorder + ":9000"} }
	blocked(network, rules)
	if calls.Load() < 2 {
		t.Fatal("storage address never moved")
	}
	for _, address := range []string{"http://storage.test", "https://storage.test/--insecure-tls", "rclone:external", "https://user@storage.test"} {
		job.Place.Address = address
		check(t, t.Context(), job, network, engine.Invalid)
	}
	job.Place.Address = "https://storage.test:9000"
	job.Place.Provider = "versitygw"
	check(t, t.Context(), job, network, engine.Invalid)
	t.Log("direct IP, child TCP, DNS and UDP refused, NO_PROXY ignored, redirect and second lookup blocked")
}

func observed(t *testing.T, jobs ...Job) int {
	t.Helper()
	markers := []string{"content-mark-"}
	for _, job := range jobs {
		if job.Profile == engine.Create {
			markers = append(markers, job.Password.Reveal(), job.Recovery.Reveal())
		} else if value, err := os.ReadFile(job.KeyFile); err == nil {
			markers = append(markers, strings.TrimSpace(string(value)))
		} else {
			t.Error("missing marker")
			return -1
		}
		markers = append(markers, job.Key.AccessKeyID.Reveal(), job.Key.SecretAccessKey.Reveal())
	}
	users := map[string]bool{}
	files, err := filepath.Glob("/proc/[0-9]*/cmdline")
	if err != nil {
		t.Error("cannot enumerate processes")
		return -1
	}
	for _, file := range files {
		line, err := os.ReadFile(file)
		if err != nil || !strings.HasPrefix(string(line), engine.Binary+"\x00") {
			continue
		}
		for _, marker := range markers {
			if strings.Contains(string(line), marker) {
				t.Error("marker in restic command line")
			}
		}
		status, err := os.ReadFile(filepath.Dir(file) + "/status")
		if err != nil {
			continue
		}
		_, uid, ok := strings.Cut(string(status), "\nUid:\t")
		if ok {
			users[strings.Fields(uid)[0]] = true
		}
	}
	return len(users)
}

func otherJob(t *testing.T, pairs ...[2]engine.Profile) {
	for _, pair := range pairs {
		t.Run(string(pair[0])+"-"+string(pair[1]), func(t *testing.T) {
			concurrentJobs(t, fixture(t, pair[0]), fixture(t, pair[1]))
		})
	}
}

func concurrentJobs(t *testing.T, held, active Job) {
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	network := egress.Internet()
	dial := network.Dial
	started := make(chan struct{})
	resume := make(chan struct{})
	var once sync.Once
	network.Dial = func(ctx context.Context, to netip.AddrPort) (net.Conn, error) {
		once.Do(func() { close(started) })
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-resume:
			return dial(ctx, to)
		}
	}
	first := make(chan engine.Result, 1)
	go func() { first <- Run(ctx, held, network, policy) }()
	select {
	case <-started:
	case result := <-first:
		t.Fatalf("first job never connected: %s", result.Code)
	case <-ctx.Done():
		t.Fatal("first job never connected")
	}
	second := egress.Internet()
	open := second.Dial
	var sample sync.Once
	second.Dial = func(ctx context.Context, to netip.AddrPort) (net.Conn, error) {
		sample.Do(func() {
			if observed(t, held, active) != 2 {
				t.Error("expected two live restic processes with different users")
			}
		})
		return open(ctx, to)
	}
	check(t, ctx, active, second, engine.Complete)
	close(resume)
	if result := <-first; result.Code != engine.Complete {
		t.Fatalf("first job did not finish: %s", result.Code)
	}
	t.Log("two distinct users, private PIDs and staging, no host credentials")
}

type measured struct {
	net.Conn
	total  *atomic.Int64
	end    func()
	upload bool
}

func (c measured) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	if !c.upload && c.total.Add(int64(n)) >= 1<<20 {
		c.end()
	}
	return n, err
}

func (c measured) Write(p []byte) (int, error) {
	n, err := c.Conn.Write(p)
	if c.upload && c.total.Add(int64(n)) >= 1<<20 {
		c.end()
	}
	return n, err
}

func proxyEnds(t *testing.T, profile engine.Profile) {
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	var total atomic.Int64
	closeDuringTransfer := func(ctx context.Context, listener net.Listener, host string, network egress.Network, rules egress.Rules) error {
		dial := network.Dial
		network.Dial = func(ctx context.Context, to netip.AddrPort) (net.Conn, error) {
			c, err := dial(ctx, to)
			if err != nil {
				return nil, err
			}
			return measured{c, &total, func() { _ = listener.Close() }, profile == engine.Backup}, nil
		}
		return egress.ServeProxy(ctx, listener, host, network, rules)
	}
	result := run(ctx, fixture(t, profile), egress.Internet(), policy, closeDuringTransfer)
	if result.Code != engine.NoProxy || total.Load() < 1<<20 || total.Load() >= 8<<20 {
		t.Fatalf("proxy stopped at %d bytes, result %s", total.Load(), result.Code)
	}
	waitForExit(t)
	t.Logf("proxy stopped after %d bytes, restic gone", total.Load())
}

func createInterrupted(t *testing.T) {
	job := fixture(t, engine.Create)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	network := egress.Internet()
	dial := network.Dial
	var connections atomic.Int32
	network.Dial = func(ctx context.Context, to netip.AddrPort) (net.Conn, error) {
		if connections.Add(1) == 2 {
			cancel()
		}
		return dial(ctx, to)
	}
	check(t, ctx, job, network, engine.Canceled)
	waitForExit(t)
	t.Log("canceled at the second connection to the storage, restic gone")
}

func waitForExit(t *testing.T) {
	t.Helper()
	for range 50 {
		if observed(t) == 0 {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("restic stayed alive after the end of the job")
}

func output(t *testing.T, profile engine.Profile) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	job := fixture(t, profile)
	job.KeyFile = "/fixtures/absent"
	check(t, ctx, job, egress.Internet(), engine.MissingKey)
	job.KeyFile = "/fixtures/wrong"
	wrong, err := os.ReadFile(job.KeyFile)
	if err != nil {
		t.Fatal("missing wrong-password fixture")
	}
	got := check(t, ctx, job, egress.Internet(), engine.WrongPassword)
	body, err := json.Marshal(got)
	if err != nil || strings.Contains(string(body), strings.TrimSpace(string(wrong))) {
		t.Fatal("password returned")
	}
	job.KeyFile = "/fixtures/password"
	job.Key.SecretAccessKey = secret.New("unusable")
	short, stop := context.WithTimeout(ctx, 1800*time.Millisecond)
	defer stop()
	check(t, short, job, egress.Internet(), engine.TimedOut)
	t.Log("missing local password file, wrong password and retry timeout distinguished")
}

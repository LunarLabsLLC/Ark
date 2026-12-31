package app_test

import (
	"bytes"
	"cmp"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LunarLabsLLC/Ark/backend/internal/app"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/router"
	"github.com/LunarLabsLLC/Ark/backend/internal/jobs/queue"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/config"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database/databasetest"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/egress"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
)

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type server struct {
	t                    *testing.T
	api, metrics, agents string
	logs                 *syncBuffer
	stop                 func()
}

type instance struct {
	server
	app   *app.App
	pool  *pgxpool.Pool
	owner *pgxpool.Pool
	db    databases
}

type answer struct {
	*http.Response
	body string
}

const (
	publicURL   = "https://ark.test"
	setupSecret = "marked-setup-secret-of-the-operator"
	sealingKey  = "marked-sealing-key-of-the-operator!"
)

func secretFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func environment(t *testing.T, databaseURL string) map[string]string {
	t.Helper()
	return map[string]string{
		"ARK_HTTP_ADDR": "127.0.0.1:0", "ARK_METRICS_ADDR": "127.0.0.1:0", "ARK_TRUSTED_PROXIES": "127.0.0.0/8", "ARK_PUBLIC_URL": publicURL,
		"ARK_DATABASE_URL_FILE": secretFile(t, databaseURL), "ARK_DATA_DIR": filepath.Join(t.TempDir(), "new", "data"),
		"ARK_SECRET_KEY_FILE": secretFile(t, sealingKey), "ARK_SETUP_SECRET_FILE": secretFile(t, setupSecret),
		"ARK_AGENT_ADDR": "127.0.0.1:0", "ARK_AGENT_URL": agentURL, "ARK_AGENT_CA_KEY_FILE": secretFile(t, agentCAKey),
	}
}

func configure(t *testing.T, databaseURL string) config.Config {
	t.Helper()
	env := environment(t, databaseURL)
	cfg, err := config.Load(func(name string) (string, bool) { v, ok := env[name]; return v, ok })
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

type databases struct{ owner, application *url.URL }

func migrate(t *testing.T, db databases) error {
	t.Helper()
	return app.Migrate(t.Context(), config.Migration{
		DatabaseURL: secret.New(db.owner.String()), ApplicationURL: secret.New(db.application.String()),
	}, slog.New(slog.DiscardHandler))
}

func migrated(t *testing.T) databases {
	t.Helper()
	var db databases
	db.owner, db.application = databasetest.URLs(t)
	if err := migrate(t, db); err != nil {
		t.Fatal(err)
	}
	return db
}

func connect(t *testing.T, databaseURL string) *pgxpool.Pool {
	t.Helper()
	pool, err := database.Connect(t.Context(), secret.New(databaseURL))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func jsonLog(logs *syncBuffer) *slog.Logger { return slog.New(slog.NewJSONHandler(logs, nil)) }

func nowhere() egress.Network {
	return egress.Network{
		Lookup: func(context.Context, string) ([]netip.Addr, error) { return nil, errors.New("tests have no network") },
		Own:    func() ([]net.Addr, error) { return nil, nil },
	}
}

func start(t *testing.T) *instance {
	t.Helper()
	db := migrated(t)
	return launch(t, db, configure(t, db.application.String()), nowhere())
}

func launch(t *testing.T, db databases, cfg config.Config, network egress.Network) *instance {
	t.Helper()
	return launchOn(t, db, cfg, network, connect(t, db.application.String()))
}

func launchOn(t *testing.T, db databases, cfg config.Config, network egress.Network, pool *pgxpool.Pool) *instance {
	t.Helper()
	return launchWith(t, db, cfg, network, pool, starting(withStandIn()))
}

type builder func(context.Context, config.Config, *pgxpool.Pool, egress.Network, *slog.Logger, string) (*app.App, error)

func starting(programs app.Restic) builder {
	return func(ctx context.Context, cfg config.Config, pool *pgxpool.Pool, network egress.Network, log *slog.Logger, version string) (*app.App, error) {
		return app.BuildWith(ctx, cfg, pool, network, programs, log, version)
	}
}

func launchWith(t *testing.T, db databases, cfg config.Config, network egress.Network, pool *pgxpool.Pool, build builder) *instance {
	t.Helper()
	logs := &syncBuffer{}
	a, err := build(t.Context(), cfg, pool, network, jsonLog(logs), "1.2.3-test")
	if err != nil {
		t.Fatal(err)
	}
	a.SweepEvery(time.Hour)
	return &instance{server: serve(t, logs, a.Serve), app: a, pool: pool, owner: connect(t, db.owner.String()), db: db}
}

func serve(t *testing.T, logs *syncBuffer, run func(context.Context) error) server {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	stopped := make(chan error, 1)
	go func() {
		err := run(ctx)
		if errors.Is(err, queue.ErrGone) {
			panic(t.Name() + ": " + err.Error())
		}
		stopped <- err
	}()
	s := server{t: t, logs: logs, stop: sync.OnceFunc(func() {
		cancel()
		select {
		case err := <-stopped:
			if err != nil {
				t.Errorf("shutdown: %v", err)
			}
		case <-time.After(10 * time.Second):
			t.Error("the server did not stop")
		}
	})}
	t.Cleanup(s.stop)
	s.api, s.metrics, s.agents = listening(t, logs, stopped)
	return s
}

func listening(t *testing.T, logs *syncBuffer, stopped <-chan error) (api, metrics, agents string) {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		addresses := map[string]string{}
		for line := range strings.Lines(logs.String()) {
			var entry struct{ Msg, Server, Addr string }
			if err := json.Unmarshal([]byte(line), &entry); err != nil {
				t.Fatalf("log line is not JSON: %s", line)
			}
			if entry.Msg == "listening" {
				addresses[entry.Server] = "http://" + entry.Addr
			}
		}
		if len(addresses) == 3 {
			return addresses["api"], addresses["metrics"], strings.Replace(addresses["agents"], "http:", "https:", 1)
		}
		if len(stopped) > 0 {
			break
		}
	}
	t.Fatalf("the server did not start:\n%s", logs)
	return "", "", ""
}

var client = &http.Client{
	Transport:     &http.Transport{TLSClientConfig: &tls.Config{RootCAs: agentCA}},
	Timeout:       10 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func send(t *testing.T, method, address string, body io.Reader, headers ...string) answer {
	t.Helper()
	r, err := http.NewRequestWithContext(t.Context(), method, address, body)
	if err != nil {
		t.Fatal(err)
	}
	for _, header := range headers {
		name, value, _ := strings.Cut(header, ": ")
		r.Header.Add(name, value)
	}
	r.Host = cmp.Or(r.Header.Get("Host"), r.Host)
	res, err := client.Do(r)
	if err != nil {
		t.Fatalf("%s %s: %v", method, address, err)
	}
	defer res.Body.Close()
	content, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("%s %s: %v", method, address, err)
	}
	return answer{Response: res, body: string(content)}
}

func get(t *testing.T, address string, headers ...string) answer {
	t.Helper()
	return send(t, http.MethodGet, address, nil, headers...)
}

type call struct{ name, method, url, pattern string }

const unknownID = "00000000-0000-4000-8000-000000000000"

var pathParameter = regexp.MustCompile(`\{[a-z_.]+\}`)

func anyPath(route router.Route) string {
	return pathParameter.ReplaceAllString(strings.TrimSuffix(route.Path, "{path...}"), unknownID)
}

func (in *instance) everyRoute() []call {
	in.t.Helper()
	var calls []call
	for _, listener := range []struct {
		name, base string
		routes     []router.Route
	}{{"api", in.api, in.app.API.Routes()}, {"metrics", in.metrics, in.app.Metrics.Routes()}, {"agents", in.agents, in.app.Agents.Routes()}} {
		for _, route := range listener.routes {
			calls = append(calls, call{listener.name + " " + route.Pattern(), route.Method, listener.base + anyPath(route), route.Pattern()})
		}
	}
	return calls
}

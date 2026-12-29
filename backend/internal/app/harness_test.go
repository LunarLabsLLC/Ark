package app_test

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LunarLabsLLC/Ark/backend/internal/app"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/router"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/config"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database/databasetest"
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
	t            *testing.T
	api, metrics string
	logs         *syncBuffer
	stop         func()
}

type instance struct {
	server
	app  *app.App
	pool *pgxpool.Pool
}

type answer struct {
	*http.Response
	body string
}

func configure(t *testing.T, databaseURL string) config.Config {
	t.Helper()
	path := filepath.Join(t.TempDir(), "database-url")
	if err := os.WriteFile(path, []byte(databaseURL), 0o600); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{
		"ARK_HTTP_ADDR": "127.0.0.1:0", "ARK_METRICS_ADDR": "127.0.0.1:0", "ARK_TRUSTED_PROXIES": "127.0.0.0/8",
		"ARK_DATABASE_URL_FILE": path, "ARK_DATA_DIR": filepath.Join(t.TempDir(), "new", "data"),
	}
	cfg, err := config.Load(func(name string) (string, bool) { v, ok := env[name]; return v, ok })
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func jsonLog(logs *syncBuffer) *slog.Logger { return slog.New(slog.NewJSONHandler(logs, nil)) }

func start(t *testing.T) *instance {
	t.Helper()
	cfg := configure(t, databasetest.URL(t).String())
	pool, err := database.Connect(t.Context(), cfg.DatabaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	logs := &syncBuffer{}
	a, err := app.Build(t.Context(), cfg, pool, jsonLog(logs), "1.2.3-test")
	if err != nil {
		t.Fatal(err)
	}
	return &instance{server: serve(t, logs, a.Serve), app: a, pool: pool}
}

func serve(t *testing.T, logs *syncBuffer, run func(context.Context) error) server {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	stopped := make(chan error, 1)
	go func() { stopped <- run(ctx) }()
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
	s.api, s.metrics = listening(t, logs, stopped)
	return s
}

func listening(t *testing.T, logs *syncBuffer, stopped <-chan error) (api, metrics string) {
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
		if len(addresses) == 2 {
			return addresses["api"], addresses["metrics"]
		}
		if len(stopped) > 0 {
			break
		}
	}
	t.Fatalf("the server did not start:\n%s", logs)
	return "", ""
}

var client = &http.Client{
	Timeout:       10 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func send(t *testing.T, method, url string, body io.Reader, headers ...string) answer {
	t.Helper()
	r, err := http.NewRequestWithContext(t.Context(), method, url, body)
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
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer res.Body.Close()
	content, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	return answer{Response: res, body: string(content)}
}

func get(t *testing.T, url string, headers ...string) answer {
	t.Helper()
	return send(t, http.MethodGet, url, nil, headers...)
}

type call struct{ name, method, url, pattern string }

var validPathValues = strings.NewReplacer("{path...}", "")

func (in *instance) everyRoute() []call {
	in.t.Helper()
	var calls []call
	for _, listener := range []struct {
		name, base string
		routes     []router.Route
	}{{"api", in.api, in.app.API.Routes()}, {"metrics", in.metrics, in.app.Metrics.Routes()}} {
		for _, route := range listener.routes {
			path := validPathValues.Replace(route.Path)
			if strings.Contains(path, "{") || route.MaxBody > 0 {
				in.t.Fatalf("this test needs a valid path and body for %s", route.Pattern())
			}
			calls = append(calls, call{listener.name + " " + route.Pattern(), route.Method, listener.base + path, route.Pattern()})
		}
	}
	return calls
}

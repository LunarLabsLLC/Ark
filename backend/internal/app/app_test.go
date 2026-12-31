package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/LunarLabsLLC/Ark/backend/internal/app"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/router"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/transport"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database/databasetest"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/telemetry"
)

func TestRunServesObservesAndStops(t *testing.T) {
	t.Parallel()
	cfg, logs := configure(t, migrated(t).application.String()), &syncBuffer{}
	s := serve(t, logs, func(ctx context.Context) error { return app.Run(ctx, cfg, jsonLog(logs), "1.2.3-test") })
	if info, err := os.Stat(cfg.DataDir); err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("data directory: %v %v", info, err)
	}
	for path, want := range map[string]string{
		"/healthz": `{"status":"ok"}`, "/readyz": `{"status":"ok"}`, "/api/v1/openapi.yaml": "openapi: 3.1.0", "/": "<title>Ark</title>",
	} {
		if r := get(t, s.api+path); r.StatusCode != http.StatusOK || !strings.Contains(r.body, want) {
			t.Errorf("%s = %d %s", path, r.StatusCode, r.body)
		}
	}
	if r := get(t, s.api+"/metrics"); r.StatusCode != http.StatusNotFound {
		t.Errorf("the public listener serves metrics: %d", r.StatusCode)
	}
	metrics := get(t, s.metrics+"/metrics").body
	for _, want := range []string{
		`ark_build_info{version="1.2.3-test"} 1`,
		`ark_http_request_duration_seconds_count{method="GET",route="GET /api/v1/openapi.yaml",status="200"} 1`,
		`ark_database_connections{state="max"}`,
		"go_goroutines",
	} {
		if !strings.Contains(metrics, want) {
			t.Errorf("metrics do not contain %s", want)
		}
	}
	s.stop()
	logged := map[string]bool{}
	for line := range strings.Lines(logs.String()) {
		var entry struct{ Msg, Route, RequestID string }
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Errorf("log line is not JSON: %s", line)
		}
		logged[strings.TrimSpace(entry.Msg+" "+entry.Route)] = true
	}
	for _, want := range []string{"listening", "request GET /api/v1/openapi.yaml"} {
		if !logged[want] {
			t.Errorf("the log has no %q:\n%s", want, logs)
		}
	}
	if logged["request GET /healthz"] || logged["request GET /readyz"] {
		t.Error("every successful probe is logged")
	}
}

func TestReadinessFollowsTheDatabase(t *testing.T) {
	t.Parallel()
	in := start(t)
	if r := get(t, in.api+"/readyz"); r.StatusCode != http.StatusOK {
		t.Errorf("readyz = %d", r.StatusCode)
	}
	in.pool.Close()
	if r := get(t, in.api+"/readyz"); r.StatusCode != http.StatusServiceUnavailable || !strings.Contains(r.body, `"code":"not_ready"`) {
		t.Errorf("readyz without a database = %d %s", r.StatusCode, r.body)
	}
	if r := get(t, in.api+"/healthz"); r.StatusCode != http.StatusOK {
		t.Errorf("healthz without a database = %d", r.StatusCode)
	}
	if !strings.Contains(in.logs.String(), `"msg":"not ready"`) {
		t.Error("the reason is not in the log")
	}
}

func TestRunRefusesWhatItCannotUse(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	occupied := configure(t, "postgres://ark:hunter2@127.0.0.1:1/ark")
	occupied.DataDir = file
	unreachable := configure(t, "postgres://ark:hunter2@127.0.0.1:1/ark")
	malformed := configure(t, "unused")
	malformed.DatabaseURL = secret.New("postgres://ark:hunter2@%zz")
	for want, err := range map[string]error{
		"make the data directory": app.Run(t.Context(), occupied, jsonLog(&syncBuffer{}), ""),
		"reach database":          app.Run(t.Context(), unreachable, jsonLog(&syncBuffer{}), ""),
		"not a valid Postgres":    app.Run(t.Context(), malformed, jsonLog(&syncBuffer{}), ""),
	} {
		if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "hunter2") {
			t.Errorf("error = %v, want %q", err, want)
		}
	}
}

func TestTheRunEndsWhenOneListenerCannotStart(t *testing.T) {
	t.Parallel()
	taken, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	free, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.2:0")
	if err != nil {
		t.Fatal(err)
	}
	cfg := configure(t, migrated(t).application.String())
	cfg.HTTPAddr, cfg.MetricsAddr = free.Addr().String(), taken.Addr().String()
	free.Close()
	ended := make(chan error, 1)
	go func() { ended <- app.Run(t.Context(), cfg, jsonLog(&syncBuffer{}), "") }()
	select {
	case err := <-ended:
		if err == nil || !strings.Contains(err.Error(), "listen for metrics: address already in use") {
			t.Errorf("error = %v", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the server runs on with one listener")
	}
	again, err := new(net.ListenConfig).Listen(t.Context(), "tcp", cfg.HTTPAddr)
	if err != nil {
		t.Fatalf("the other listener is still open: %v", err)
	}
	again.Close()
}

func TestShutdownEndsARequestThatDoesNotFinish(t *testing.T) {
	t.Parallel()
	entered, left := make(chan struct{}), make(chan struct{})
	blocked, err := routerWith(router.Route{Method: "GET", Path: "/", Access: router.Everyone, Handler: func(rq *transport.Request) error {
		close(entered)
		<-rq.Context().Done()
		close(left)
		return rq.Context().Err()
	}})
	if err != nil {
		t.Fatal(err)
	}
	cfg, logs := configure(t, migrated(t).application.String()), &syncBuffer{}
	a, err := app.Build(t.Context(), cfg, connect(t, cfg.DatabaseURL.Reveal()), nowhere(), jsonLog(logs), "")
	if err != nil {
		t.Fatal(err)
	}
	a.API = blocked
	a.DrainWithin(200 * time.Millisecond)
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	stopped := make(chan error, 1)
	go func() { stopped <- a.Serve(ctx) }()
	api, _, _ := listening(t, logs, stopped)
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, api, nil)
	if err != nil {
		t.Fatal(err)
	}
	answered := make(chan error, 1)
	go func() {
		res, err := client.Do(request)
		if err == nil {
			res.Body.Close()
		}
		answered <- err
	}()
	<-entered
	stop()
	if err := <-stopped; err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Errorf("shutdown = %v, want a timeout", err)
	}
	select {
	case <-left:
	case <-time.After(5 * time.Second):
		t.Error("the request goes on after the shutdown")
	}
	select {
	case err := <-answered:
		if err == nil {
			t.Error("the blocked request was answered")
		}
	case <-time.After(5 * time.Second):
		t.Error("the connection stays open after the shutdown")
	}
}

type marks map[string]string

type excerpt struct{ place, text string }

func (m marks) search(t *testing.T, place, text string) {
	t.Helper()
	m.searchAll(t, []excerpt{{place, text}})
}

func (m marks) searchAll(t *testing.T, excerpts []excerpt) {
	t.Helper()
	for _, found := range m.find(excerpts) {
		t.Error(found)
	}
}

func (m marks) find(excerpts []excerpt) (found []string) {
	var all strings.Builder
	starts := make([]int, len(excerpts))
	for i, one := range excerpts {
		starts[i] = all.Len()
		all.WriteString(strings.ToLower(one.text) + "\n")
	}
	text := all.String()
	for name, value := range m {
		if at := strings.Index(text, strings.ToLower(value)); at >= 0 {
			after, _ := slices.BinarySearch(starts, at+1)
			found = append(found, excerpts[after-1].place+" contains the "+name)
		}
	}
	return found
}

func (m marks) searchAnswer(t *testing.T, place string, r answer) {
	t.Helper()
	m.search(t, place+": body", r.body)
	for name, values := range r.Header {
		m.search(t, place+": a header name", name)
		m.search(t, place+": header "+name, strings.Join(values, "\n"))
	}
}

func (m marks) searchLog(t *testing.T, logs *syncBuffer) {
	t.Helper()
	number := 0
	var values []excerpt
	for line := range strings.Lines(logs.String()) {
		number++
		var fields map[string]json.RawMessage
		if err := json.Unmarshal([]byte(line), &fields); err != nil {
			t.Errorf("log line %d is not JSON", number)
		}
		for name, value := range fields {
			values = append(values, excerpt{fmt.Sprintf("log line %d: field %.20s", number, name), string(value)})
		}
	}
	m.searchAll(t, values)
}

func TestLogsHoldNoSecrets(t *testing.T) {
	t.Parallel()
	const marked = "marked-secret"
	own := migrated(t).application
	password, _ := own.User.Password()
	secrets := marks{"marked text": marked, "database password": password, "setup secret": setupSecret, "sealing key": sealingKey}
	cfg, logs := configure(t, own.String()), &syncBuffer{}
	s := serve(t, logs, func(ctx context.Context) error {
		jsonLog(logs).InfoContext(ctx, "configuration", "config", cfg)
		return app.Run(ctx, cfg, jsonLog(logs), "1.2.3-test")
	})
	headers := []string{"Authorization: Bearer " + marked, "Cookie: session=" + marked, "User-Agent: " + marked, "Referer: https://" + marked, "X-Forwarded-For: fe80::1%" + marked, "X-Forwarded-Proto: https"}
	for listener, base := range map[string]string{"api": s.api, "metrics": s.metrics} {
		for path, want := range map[string]map[string]int{
			"/healthz":                       {"api": 200, "metrics": 404},
			"/readyz":                        {"api": 200, "metrics": 404},
			"/api/v1/openapi.yaml":           {"api": 200, "metrics": 404},
			"/":                              {"api": 200, "metrics": 404},
			"/metrics":                       {"api": 404, "metrics": 200},
			"/index.html":                    {"api": 404, "metrics": 404},
			"//" + marked:                    {"api": 404, "metrics": 404},
			"/healthz/../" + marked:          {"api": 404, "metrics": 404},
			"/" + marked:                     {"api": 404, "metrics": 404},
			"/api/v1/" + marked:              {"api": 404, "metrics": 404},
			"/" + marked + "/index.html":     {"api": 404, "metrics": 404},
			"/api/v1/%2e%2e/" + marked + "/": {"api": 404, "metrics": 404},
		} {
			place := strings.ReplaceAll(listener+" "+path, marked, "MARK")
			target := base + path + "?token=" + marked + "&limit=" + marked
			r := get(t, target, headers...)
			secrets.searchAnswer(t, place, r)
			if r.StatusCode != want[listener] {
				t.Errorf("%s = %d, want %d", place, r.StatusCode, want[listener])
			}
			for _, method := range []string{http.MethodGet, http.MethodPost, "MARKED-SECRET"} {
				secrets.searchAnswer(t, place+" with a body as "+strings.ToLower(method[:3]), send(t, method, target, strings.NewReader(marked), headers...))
			}
		}
	}
	secrets.search(t, "metrics", get(t, s.metrics+"/metrics").body)
	s.stop()
	secrets.searchLog(t, logs)
	if !strings.Contains(logs.String(), `"DatabaseURL":"[redacted]"`) {
		t.Error("the test did not log the configuration")
	}
	if !strings.Contains(logs.String(), `"client_ip":"127.0.0.1"`) {
		t.Error("the log does not fall back to the address of the proxy")
	}
}

type markedValue struct{ text string }

func TestFailuresAreLoggedWithoutTheirText(t *testing.T) {
	t.Parallel()
	const marked = "marked-secret"
	logs := &syncBuffer{}
	failures := map[string]struct {
		want string
		fail func() error
	}{
		"panic-text":  {`"panic":"string"`, func() error { panic(marked) }},
		"panic-value": {`"panic":"app_test.markedValue"`, func() error { panic(markedValue{marked}) }},
		"panic-error": {`"panic":"*errors.errorString"`, func() error { panic(errors.New(marked)) }},
		"error":       {`"cause":"unexpected *errors.errorString"`, func() error { return fmt.Errorf("%s: %w", marked, errors.New(marked)) }},
		"database": {`"cause":"the database answered with SQLSTATE 22P02"`, func() error {
			return fmt.Errorf("%s: %w", marked, &pgconn.PgError{Code: "22P02", Message: marked, Detail: marked})
		}},
		"database-code": {`"cause":"the database answered with an unknown code"`, func() error { return &pgconn.PgError{Code: marked} }},
		"file":          {`"cause":"no such file or directory"`, func() error { _, err := os.Open("/nothing/" + marked); return err }},
	}
	var routes []router.Route
	for name, failure := range failures {
		routes = append(routes, router.Route{Method: "GET", Path: "/" + name, Access: router.Everyone, Handler: func(*transport.Request) error { return failure.fail() }})
	}
	rt, err := router.New(routes, router.Options{Log: jsonLog(logs), Durations: telemetry.NewRequestDurations(prometheus.NewRegistry())})
	if err != nil {
		t.Fatal(err)
	}
	secrets := marks{"marked text": marked}
	for name, failure := range failures {
		before := len(logs.String())
		r := visit(t, rt, http.MethodGet, "/"+name, "198.51.100.7")
		refused(t, name, r, http.StatusInternalServerError, "internal_error")
		secrets.searchAnswer(t, name, r)
		added := logs.String()[before:]
		if !strings.Contains(added, failure.want) || !strings.Contains(added, `"request_id":"`+r.Header.Get("X-Request-Id")+`"`) {
			t.Errorf("%s: the log lacks %s or the request ID", name, failure.want)
		}
	}
	if !strings.Contains(logs.String(), "app_test.TestFailuresAreLoggedWithoutTheirText.func1:") {
		t.Error("the log does not say where the panic came from")
	}
	secrets.searchLog(t, logs)
}

func TestTextOfTheDatabaseStaysOutOfLogs(t *testing.T) {
	t.Parallel()
	const marked = "marked-secret"
	logs := &syncBuffer{}
	err := app.Run(t.Context(), configure(t, databasetest.Refusing(t, marked)), jsonLog(logs), "")
	if err == nil {
		t.Fatal("the server runs without a database")
	}
	marks{"marked text": marked}.search(t, "the error of the start", err.Error())
	if !strings.Contains(err.Error(), "SQLSTATE 28000") {
		t.Error("the error of the start lacks the SQLSTATE")
	}
	marks{"marked text": marked}.searchLog(t, logs)

	in := start(t)
	name := in.pool.Config().ConnConfig.Database
	if _, err := in.owner.Exec(t.Context(), "ALTER DATABASE "+name+" CONNECTION LIMIT 0"); err != nil {
		t.Fatal(err)
	}
	in.pool.Reset()
	r := get(t, in.api+"/readyz")
	refused(t, "readyz", r, http.StatusServiceUnavailable, "not_ready")
	in.stop()
	marks{"name of the database": name}.searchAnswer(t, "readyz", r)
	marks{"name of the database": name}.searchLog(t, in.logs)
	if !strings.Contains(in.logs.String(), "SQLSTATE 53300") {
		t.Error("the log lacks the SQLSTATE")
	}
}

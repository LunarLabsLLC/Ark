package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/jackc/pgx/v5"

	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/router"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/transport"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/config"
	"github.com/LunarLabsLLC/Ark/packages/contracts"
)

const threatModel = "../../../docs/security/threat-model.md"

func TestA10Surface(t *testing.T) {
	t.Run("phase-1-surface", func(t *testing.T) {
		t.Parallel()
		page, err := os.ReadFile(threatModel)
		if err != nil {
			t.Fatal(err)
		}
		_, block, _ := strings.Cut(string(page), "\n```surface\n")
		block, _, _ = strings.Cut(block, "\n```\n")
		named := strings.Split(block, "\n")

		s := populate(t)
		in := s.instance
		existing := slices.Concat(commands(t), settings(t), in.stored(), modes(t), s.reached())
		for _, entry := range existing {
			if !slices.Contains(named, entry) {
				t.Errorf("%q exists, but the threat model does not name it", entry)
			}
		}
		for _, entry := range named {
			if !slices.Contains(existing, entry) {
				t.Errorf("the threat model names %q, which does not exist", entry)
			}
		}
		for _, difference := range hiddenWork.differences(t) {
			t.Errorf("%s: the reviewed list does not have this number of uses, so one can hide a setting or a task", difference)
		}
		for statement, want := range map[string]string{
			"CREATE SCHEMA hidden":                                     "schema hidden",
			"CREATE TABLE hidden.tasks (id int)":                       "table hidden.tasks",
			"CREATE TYPE hidden.mode AS ENUM ('shown', 'debug')":       "value hidden.mode debug",
			"CREATE DOMAIN hidden.speed AS text CHECK (VALUE = 'x')":   "value hidden.speed CHECK ((VALUE = 'x'::text))",
			"CREATE VIEW debug AS SELECT 1 AS one":                     "table debug",
			"CREATE FUNCTION hidden.run() RETURNS int RETURN 1":        "function hidden.run",
			"CREATE TABLE hidden.kinds (kind text CHECK (kind <> ''))": "value hidden.kinds CHECK ((kind <> ''::text))",
		} {
			tx, err := in.owner.Begin(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(statement, "hidden.") {
				statement = "CREATE SCHEMA hidden; " + statement
			}
			if _, err := tx.Exec(t.Context(), statement); err != nil {
				t.Fatal(err)
			}
			if entries := objects(t, tx); !slices.Contains(entries, want) {
				t.Errorf("%s: %v does not contain %q", statement, entries, want)
			}
			if err := tx.Rollback(t.Context()); err != nil {
				t.Fatal(err)
			}
		}
	})

	t.Run("undeclared-switch", func(t *testing.T) {
		t.Parallel()
		rt, err := routerWith(router.Route{Method: "GET", Path: "/", Access: router.Everyone, Query: []string{"name"}, Handler: func(rq *transport.Request) error {
			hidden := rq.URL.Query().Has("debug") || rq.FormValue("debug") != "" || strings.Contains(rq.RequestURI, "debug") ||
				rq.Header.Get("X-Ark-Debug") != "" || len(rq.Cookies()) > 0 || rq.UserAgent() != "" || rq.Close
			return rq.JSON(http.StatusOK, []any{hidden, rq.Host, rq.URL.Query().Get("name"), rq.Header.Get("Accept")})
		}})
		if err != nil {
			t.Fatal(err)
		}
		probe := httptest.NewServer(rt)
		defer probe.Close()
		r := get(t, probe.URL+"/?debug=1&name=ark&%64ebug=2", "Host: debug", "X-Ark-Debug: 1", "Cookie: debug=1", "User-Agent: debug", "Connection: close", "Accept: text/plain", "X-Forwarded-Proto: https")
		if want := `[false,"","ark","text/plain"]`; strings.TrimSpace(r.body) != want {
			t.Errorf("a handler sees %s, want %s", r.body, want)
		}
	})

	t.Run("undeclared-stream", func(t *testing.T) {
		t.Parallel()
		rt, err := routerWith(router.Route{Method: "GET", Path: "/", Access: router.Everyone, Handler: func(rq *transport.Request) error {
			rq.W.Header().Set("Content-Type", "Text/Event-Stream; charset=utf-8")
			if err := http.NewResponseController(rq.W).Flush(); !errors.Is(err, http.ErrNotSupported) {
				t.Errorf("a handler can send its answer in pieces: %v", err)
			}
			return nil
		}})
		if err != nil {
			t.Fatal(err)
		}
		if !eventStream(visit(t, rt, http.MethodGet, "/", "198.51.100.7").Header) {
			t.Error("a stream with another spelling is not found")
		}
	})

	t.Run("undeclared-code", func(t *testing.T) {
		t.Parallel()
		for body, want := range map[string]string{
			`import "os"; func f() { os.Getenv("ARK_DEBUG") }`:                              "code x.go f os.Getenv",
			`import sys "os"; func f() { read := sys.LookupEnv; read("ARK_DEBUG") }`:        "code x.go f os.LookupEnv",
			`import "os"; var debug = os.Getenv("ARK_DEBUG")`:                               "code x.go os.Getenv",
			`import . "os"; func f() { Getenv("ARK_DEBUG") }`:                               "code x.go imports os as .",
			`import "flag"; var debug = flag.Bool("debug", false, "")`:                      "code x.go flag.Bool",
			`import "os/exec"; func (r *runner) f() { exec.Command("restic") }`:             "code x.go f os/exec.Command",
			`func f() { go work() }`:                                                        "code x.go f go",
			`func f(group sync.WaitGroup) { group.Go(work) }`:                               "code x.go f Go",
			`import "time"; func f() { for range time.Tick(time.Hour) { work() } }`:         "code x.go f time.Tick",
			`import "time"; func f() { time.AfterFunc(time.Hour, work) }`:                   "code x.go f time.AfterFunc",
			`import "net/http"; func f() { http.Get("http://203.0.113.1") }`:                "code x.go f net/http.Get",
			`import "strings"; import "time"; func f() { strings.Cut("", ""); time.Now() }`: "",
		} {
			if found := strings.Join(hiddenWork.uses(t, "x.go", []byte("package x; "+body)), "; "); found != want {
				t.Errorf("%s: found %q, want %q", body, found, want)
			}
		}
		for want, edit := range map[string][]string{
			"+1 code backend/internal/app/app.go Serve Go":             {"a.keepSweeping(ctx)", "a.keepSweeping(ctx); group.Go(work)"},
			"+1 code backend/cmd/ark-server/main.go load os.LookupEnv": {"read(os.LookupEnv)", `read(os.LookupEnv); os.LookupEnv("ARK_DEBUG")`},
		} {
			if found := strings.Join(hiddenWork.differences(t, edit...), "; "); found != want {
				t.Errorf("%s: found %q, want %q", edit[1], found, want)
			}
		}
	})
}

func commands(t *testing.T) []string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "go", "run", "../../cmd/ark-server", "?").CombinedOutput()
	_, list, found := strings.Cut(string(out), "use one of: ")
	if err == nil || !found {
		t.Fatalf("ark-server accepts an unknown command: %v %s", err, out)
	}
	list, _, _ = strings.Cut(list, "\n")
	return prefixed("command ", strings.Fields(list))
}

func settings(t *testing.T) []string {
	t.Helper()
	var asked, asService []string
	lookup := func(name string) (string, bool) {
		asked = append(asked, name)
		return "", false
	}
	_, _ = config.Load(lookup)
	asService = slices.Clone(asked)
	_, _ = config.LoadAuthority(lookup)
	_, _ = config.LoadMigration(lookup)
	if slices.Contains(asService, "ARK_MIGRATION_DATABASE_URL_FILE") {
		t.Error("the serving process reads the database user that owns the tables")
	}
	asked = slices.Compact(slices.Sorted(slices.Values(asked)))
	if declared := slices.Sorted(slices.Values(config.Settings)); !slices.Equal(asked, declared) {
		t.Errorf("the server reads the settings %v but declares %v", asked, declared)
	}
	return prefixed("setting ", config.Settings)
}

func (s *scene) reached() []string {
	s.t.Helper()
	entries := prefixed("header ", router.Headers)
	for listener, handler := range map[string]*router.Router{"api": s.app.API, "metrics": s.app.Metrics, "agents": s.app.Agents} {
		for _, route := range handler.Routes() {
			entries = append(entries, "route "+listener+" "+route.Pattern())
			entries = append(entries, prefixed("query "+route.Pattern()+" ", route.QueryNames())...)
			var r answer
			if listener == "agents" {
				_, r = s.agentAt(route.Pattern())
			} else {
				v := s.visitor(route, authz.RoleOwner)
				body := v.body(route)
				r = v.send(handler, route.Method, v.path(route), asJSON(s.t, body), "Accept: text/event-stream")
			}
			if r.StatusCode < 200 || r.StatusCode >= 400 || eventStream(r.Header) {
				s.t.Errorf("%s = %d %s %s", route.Pattern(), r.StatusCode, r.Header.Get("Content-Type"), r.body)
			}
			if counted := fmt.Sprintf("ark_http_request_duration_seconds_count{method=%q,route=%q,status=\"%d\"}", route.Method, route.Pattern(), r.StatusCode); !strings.Contains(get(s.t, s.metrics+"/metrics").body, counted) {
				s.t.Errorf("%s was answered by another handler", route.Pattern())
			}
		}
	}
	return entries
}

func (in *instance) stored() []string {
	in.t.Helper()
	return objects(in.t, in.owner)
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func objects(t *testing.T, db querier) []string {
	t.Helper()
	rows, err := db.Query(t.Context(), `
		WITH own AS (
			SELECT oid, nspname, CASE nspname WHEN 'public' THEN '' ELSE nspname || '.' END AS prefix
			FROM pg_namespace WHERE nspname <> 'information_schema' AND nspname !~ '^pg_'
		)
		SELECT 'schema ' || nspname FROM own WHERE nspname <> 'public'
		UNION ALL SELECT 'table ' || prefix || relname FROM pg_class JOIN own ON own.oid = relnamespace WHERE relkind IN ('r', 'p', 'v', 'm', 'f')
		UNION ALL SELECT 'function ' || prefix || proname FROM pg_proc JOIN own ON own.oid = pronamespace
			WHERE NOT EXISTS (SELECT 1 FROM pg_depend WHERE classid = 'pg_proc'::regclass AND objid = pg_proc.oid AND deptype = 'e')
		UNION ALL SELECT 'value ' || prefix || coalesce(relname, typname) || ' ' || pg_get_constraintdef(pg_constraint.oid)
			FROM pg_constraint JOIN own ON own.oid = connamespace LEFT JOIN pg_class ON pg_class.oid = conrelid LEFT JOIN pg_type ON pg_type.oid = contypid
			WHERE contype = 'c'
		UNION ALL SELECT 'value ' || prefix || typname || ' ' || enumlabel FROM pg_enum JOIN pg_type ON pg_type.oid = enumtypid JOIN own ON own.oid = typnamespace
		UNION ALL SELECT 'extension ' || extname FROM pg_extension WHERE extname <> 'plpgsql'`)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return entries
}

func modes(t *testing.T) []string {
	t.Helper()
	return append(modesOf(t, "contract", contracts.OpenAPI), modesOf(t, "agents", contracts.Agents)...)
}

func modesOf(t *testing.T, name string, contract []byte) []string {
	t.Helper()
	doc, err := openapi3.NewLoader().LoadFromData(contract)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ToLower(string(raw)), "event-stream") {
		t.Error("the contract has an event stream")
	}
	var tree any
	if err := json.Unmarshal(raw, &tree); err != nil {
		t.Fatal(err)
	}
	return choices(name, tree)
}

func choices(path string, node any) []string {
	var out []string
	switch node := node.(type) {
	case map[string]any:
		for name, child := range node {
			if name == "enum" || name == "const" || name == "type" && child == "boolean" {
				out = append(out, fmt.Sprintf("value %s %v", path, child))
			}
			out = append(out, choices(path+"/"+name, child)...)
		}
	case []any:
		for i, child := range node {
			out = append(out, choices(fmt.Sprintf("%s/%d", path, i), child)...)
		}
	}
	return out
}

func prefixed(prefix string, names []string) []string {
	out := make([]string, len(names))
	for i, name := range names {
		out[i] = prefix + name
	}
	return out
}

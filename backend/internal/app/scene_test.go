package app_test

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/jackc/pgx/v5"

	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/contracttest"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/router"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/transport"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/openid/openidtest"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/password"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/egress"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/token"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/s3/s3test"
)

const (
	rightPassword = "marked-password-of-a-person"
	instanceAdmin = "instance-admin"
	stranger      = ""
)

var passwordHash = sync.OnceValues(func() (string, error) {
	return password.NewHasher().Hash(background(), rightPassword)
})

var serial atomic.Int64

func unique(prefix string) string { return fmt.Sprintf("%s-%d", prefix, serial.Add(1)) }

type scene struct {
	*instance
	outside
	operations  map[string]*openapi3.Operation
	patterns    map[*router.Router]*http.ServeMux
	home, other organization
	operator    *browser
	watch       func(b *browser, pattern string, sent []byte, got answer)
	unattended  bool
}

type outside struct {
	idp   *openidtest.Provider
	store *s3test.Server
}

func online(t *testing.T) outside {
	t.Helper()
	return outside{openidtest.Start(t), s3test.Start(t)}
}

func (o outside) Network() egress.Network { return o.store.Join(o.idp.Network()) }

type organization struct{ id, slug string }

func populate(t *testing.T) *scene {
	t.Helper()
	db, world := migrated(t), online(t)
	return populated(t, launch(t, db, configure(t, db.application.String()), world.Network()), world)
}

func populated(t *testing.T, in *instance, world outside) *scene {
	t.Helper()
	s := bare(t, in)
	s.outside = world
	s.home, s.other = s.organization(), s.organization()
	s.operator = s.person(organization{}, instanceAdmin)
	s.operate("record-address", s3test.Address, s3test.Provider)
	s.operate("record-address", s3test.Second, s3test.Provider)
	s.operate("record-no-pbs-buckets")
	return s
}

func bare(t *testing.T, in *instance) *scene {
	t.Helper()
	s := &scene{instance: in, operations: contracttest.Documented(t), patterns: map[*router.Router]*http.ServeMux{}}
	for _, handler := range []*router.Router{in.app.API, in.app.Metrics} {
		s.patterns[handler] = http.NewServeMux()
		for _, route := range handler.Routes() {
			s.patterns[handler].HandleFunc(route.Pattern(), func(http.ResponseWriter, *http.Request) {})
		}
	}
	return s
}

func (in *instance) value(statement string, args ...any) string {
	in.t.Helper()
	var value string
	if err := in.pool.QueryRow(in.t.Context(), statement, args...).Scan(&value); err != nil {
		in.t.Fatalf("%s: %v", statement, err)
	}
	return value
}

func (in *instance) run(statement string, args ...any) {
	in.t.Helper()
	if _, err := in.pool.Exec(in.t.Context(), statement, args...); err != nil {
		in.t.Fatalf("%s: %v", statement, err)
	}
}

func (s *scene) organization() organization {
	s.t.Helper()
	o := organization{slug: unique("org")}
	o.id = s.value(`INSERT INTO organizations (slug, name) VALUES ($1, $1) RETURNING id::text`, o.slug)
	s.person(o, authz.RoleOwner)
	return o
}

func (s *scene) roleID(key string) string {
	s.t.Helper()
	return s.value(`SELECT id::text FROM roles WHERE organization_id IS NULL AND key = $1`, key)
}

func (s *scene) person(o organization, role string) *browser {
	s.t.Helper()
	hash, err := passwordHash()
	if err != nil {
		s.t.Fatal(err)
	}
	b := s.browser()
	b.name = unique("Person")
	b.email = strings.ToLower(b.name) + "@example.com"
	b.userID = s.value(`INSERT INTO users (email, name, password_hash, password_changed_at, instance_admin) VALUES ($1, $2, $3, now(), $4) RETURNING id::text`,
		b.email, b.name, hash, role == instanceAdmin)
	if role != instanceAdmin && role != stranger {
		s.run(`INSERT INTO memberships (organization_id, user_id, role_id) VALUES ($1, $2, $3)`, o.id, b.userID, s.roleID(role))
	}
	b.signedIn()
	return b
}

type browser struct {
	*scene
	peer, address, userID, name, email string
	session, attempt, key              string
}

func (s *scene) browser() *browser {
	n := serial.Add(1)
	return &browser{scene: s, peer: "127.0.0.1", address: fmt.Sprintf("203.%d.%d.%d", n>>16&0xff, n>>8&0xff, n&0xff)}
}

func (b *browser) signedIn() {
	b.t.Helper()
	b.session = token.New()
	b.run(`INSERT INTO sessions (token_hash, user_id, authenticated_at, expires_at) VALUES ($1, $2, now() - interval '1 minute', now() + interval '30 days')`,
		token.Hash(b.session), b.userID)
}

func (b *browser) sessionID() string {
	b.t.Helper()
	return b.value(`SELECT id::text FROM sessions WHERE token_hash = $1`, token.Hash(b.session))
}

func asJSON(t *testing.T, body any) io.Reader {
	t.Helper()
	if body == nil {
		return http.NoBody
	}
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return strings.NewReader(string(raw))
}

func (b *browser) call(method, path string, body any, headers ...string) answer {
	b.t.Helper()
	return b.send(b.app.API, method, path, asJSON(b.t, body), headers...)
}

func (b *browser) send(handler *router.Router, method, path string, body io.Reader, headers ...string) answer {
	b.t.Helper()
	var sent []byte
	if b.watch != nil {
		var err error
		if sent, err = io.ReadAll(body); err != nil {
			b.t.Fatal(err)
		}
		body = bytes.NewReader(sent)
	}
	r := httptest.NewRequestWithContext(b.t.Context(), method, path, body)
	r.RemoteAddr = b.peer + ":1"
	r.Header = http.Header{"X-Forwarded-Proto": {"https"}, "X-Forwarded-For": {b.address}, "Origin": {publicURL}, "Content-Type": {"application/json"}}
	held := b.session
	if held == "" || strings.HasPrefix(path, "/api/v1/auth/attempt") {
		held = b.attempt
	}
	r.Header.Set("X-Csrf-Token", transport.CSRFToken(secret.New(held)))
	if b.key != "" {
		r.Header.Set("Authorization", "Bearer "+b.key)
	}
	for name, value := range map[string]string{transport.SessionCookie: b.session, transport.AttemptCookie: b.attempt} {
		if value != "" {
			r.AddCookie(&http.Cookie{Name: name, Value: value})
		}
	}
	for _, header := range headers {
		name, value, _ := strings.Cut(header, ": ")
		r.Header.Del(name)
		if value != "" {
			r.Header.Set(name, value)
		}
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	got := answer{Response: w.Result(), body: w.Body.String()}
	strict(b.t, method+" "+path, got.Header)
	for _, cookie := range got.Cookies() {
		if !cookie.HttpOnly || !cookie.Secure || cookie.Path != "/" || cookie.Domain != "" || cookie.SameSite < http.SameSiteLaxMode {
			b.t.Errorf("%s %s sets a weak cookie: %s", method, path, cookie.Name)
		}
		switch cookie.Name {
		case transport.SessionCookie:
			b.session = cookie.Value
		case transport.AttemptCookie:
			b.attempt = cookie.Value
		}
	}
	if got.StatusCode == http.StatusAccepted && !b.unattended {
		b.tested()
	}
	_, pattern := b.patterns[handler].Handler(r)
	if b.watch != nil {
		b.watch(b, pattern, sent, got)
	}
	if operation := b.operations[pattern]; operation != nil {
		contracttest.Matches(b.t, pattern, operation, got.StatusCode, got.Header, got.body)
	} else if strings.HasPrefix(pattern, method+" /api/") {
		b.t.Errorf("%s is not in the contract", pattern)
	}
	return got
}

func (b *browser) must(method, path string, body any) answer {
	b.t.Helper()
	r := b.call(method, path, body)
	if r.StatusCode >= http.StatusBadRequest {
		b.t.Fatalf("%s %s = %d %s", method, path, r.StatusCode, r.body)
	}
	return r
}

func read[T any](t *testing.T, r answer) T {
	t.Helper()
	var into T
	if err := json.Unmarshal([]byte(r.body), &into); err != nil {
		t.Fatalf("%s: %v", r.body, err)
	}
	return into
}

func (in *instance) state(db database.Querier, tables ...string) string {
	in.t.Helper()
	rows, err := db.Query(in.t.Context(), `SELECT tablename::text FROM pg_tables WHERE schemaname = 'public' ORDER BY 1`)
	if err != nil {
		in.t.Fatal(err)
	}
	all, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		in.t.Fatal(err)
	}
	var parts []string
	for _, table := range all {
		if len(tables) == 0 && table != "audit_events" && table != "sign_in_guesses" || slices.Contains(tables, table) {
			parts = append(parts, `SELECT '`+table+`' AS name, to_jsonb(t) - 'last_seen_at' - 'last_used_at' AS stored FROM `+table+` t`)
		}
	}
	var state string
	if err := db.QueryRow(in.t.Context(), `SELECT coalesce(string_agg(name || ' ' || stored, E'\n' ORDER BY name, stored::text), '') FROM (`+strings.Join(parts, " UNION ALL ")+`) every`).Scan(&state); err != nil {
		in.t.Fatal(err)
	}
	return state
}

func (in *instance) unchanged(name string, act func()) {
	in.t.Helper()
	before := in.state(in.owner)
	act()
	in.stillIs(name, before)
}

func (in *instance) stillIs(name, before string) {
	in.t.Helper()
	if after := in.state(in.owner); after != before {
		in.t.Errorf("%s changed the database:\n%s", name, difference(before, after))
	}
}

func difference(before, after string) string {
	was, is := strings.Split(before, "\n"), strings.Split(after, "\n")
	var out []string
	for _, line := range was {
		if !slices.Contains(is, line) {
			out = append(out, "- "+line)
		}
	}
	for _, line := range is {
		if !slices.Contains(was, line) {
			out = append(out, "+ "+line)
		}
	}
	return strings.Join(out, "\n")
}

func (in *instance) atOnce(number int, act func(i int)) {
	var ready, done sync.WaitGroup
	ready.Add(number)
	for i := range number {
		done.Go(func() {
			ready.Done()
			ready.Wait()
			act(i)
		})
	}
	done.Wait()
}

type event struct {
	Action, Result, Reason, OrganizationID, ActorID, TargetType, TargetID string
}

func (in *instance) events(requestID string) []event {
	in.t.Helper()
	rows, err := in.pool.Query(in.t.Context(), `
		SELECT action, result, coalesce(reason, ''), coalesce(organization_id::text, ''), coalesce(actor_id::text, ''), target_type, coalesce(target_id::text, '')
		FROM audit_events WHERE request_id = $1 ORDER BY created_at, action`, requestID)
	if err != nil {
		in.t.Fatal(err)
	}
	events, err := pgx.CollectRows(rows, pgx.RowToStructByPos[event])
	if err != nil {
		in.t.Fatal(err)
	}
	return events
}

type visitor struct {
	*browser
	org    organization
	values map[string]string
	link   string

	fingerprint string
}

func (s *scene) visitor(route router.Route, role string) *visitor {
	s.t.Helper()
	switch {
	case route.Access < router.SignedIn:
		return s.visitorIn(s.home, route, s.browser())
	case route.Access == router.InstanceAdministrator:
		role = instanceAdmin
	}
	return s.visitorIn(s.home, route, s.person(s.home, role))
}

func (s *scene) visitorIn(o organization, route router.Route, b *browser) *visitor {
	s.t.Helper()
	v := &visitor{browser: b, org: o, values: map[string]string{}}
	v.prepare(route)
	return v
}

type prepared struct {
	*visitor
	route router.Route
	at    string
	sent  any
}

func (v *visitor) ready(route router.Route) prepared {
	v.t.Helper()
	body := v.body(route)
	if operation := v.operations[route.Pattern()]; operation != nil && body != nil {
		contracttest.Accepts(v.t, route.Pattern(), operation, body)
	}
	return prepared{route: route, visitor: v, at: v.path(route), sent: body}
}

func (p prepared) perform(headers ...string) answer {
	p.t.Helper()
	return p.call(p.route.Method, p.at, p.sent, headers...)
}

func (v *visitor) prepare(route router.Route) {
	v.t.Helper()
	if strings.HasPrefix(route.Action, "recovery_kit.") {
		v.moves()
	}
	o := v.org.id
	set := func(name, statement string, args ...any) { v.values[name] = v.value(statement, args...) }
	v.values["org"] = v.org.slug
	if route.Action == "recovery_kit.void" {
		v.sealedKit(v.org, v.userID)
	}
	if route.Pattern() == "GET /api/v1/orgs/{org}/recovery-kit" {
		v.acceptedKit(v.org)
	}
	needs := func(name string) bool { return strings.Contains(route.Path, "{"+name+"}") }
	name := unique("Thing")
	if needs("role") {
		set("role", `INSERT INTO roles (organization_id, key, name, permissions) VALUES ($1, $2, $3, '{org:read,backup:read}') RETURNING id::text`,
			o, "custom-"+strings.ToLower(name), name)
	}
	if needs("member") {
		member := v.person(v.org, "viewer")
		v.values["member"] = member.userID
	}
	if needs("invitation") {
		v.invitation(unique("invited") + "@example.com")
	}
	if needs("team") {
		set("team", `INSERT INTO teams (organization_id, name) VALUES ($1, $2) RETURNING id::text`, o, name)
		if needs("member") {
			v.run(`INSERT INTO team_members (team_id, organization_id, user_id) VALUES ($1, $2, $3)`, v.values["team"], o, v.values["member"])
		}
	}
	if needs("project") {
		set("project", `INSERT INTO projects (organization_id, slug, name) VALUES ($1, $2, $3) RETURNING id::text`, o, strings.ToLower(name), name)
	}
	if needs("agent") {
		v.agent(route)
	}
	if needs("access") {
		holder := v.person(v.org, "project-member")
		set("access", `INSERT INTO project_access (organization_id, project_id, role_id, user_id) VALUES ($1, $2, $3, $4) RETURNING id::text`,
			o, v.values["project"], v.roleID("viewer"), holder.userID)
	}
	if needs("service_account") {
		set("service_account", `INSERT INTO service_accounts (organization_id, role_id, name) VALUES ($1, $2, $3) RETURNING id::text`, o, v.roleID("viewer"), name)
	}
	if needs("api_key") {
		v.values["api_key"], _ = v.apiKey(cmp.Or(v.userID, v.value(`SELECT user_id::text FROM memberships WHERE organization_id = $1 LIMIT 1`, o)), v.org, authz.Scopes)
	}
	if needs("provider") {
		v.values["provider"] = v.provider()
	}
	if needs("storage") {
		v.values["storage"] = v.register(v.org).id
	}
	if needs("repository") {
		v.values["repository"] = v.repositoryAt(v.org).id
	}
	if needs("job") {
		v.values["job"] = v.oldJob(v.register(v.org))
	}
	if route.Pattern() == bucketCheck {
		v.link = "/api/v1/orgs/" + v.org.slug + "/bucket-check?" + url.Values{"provider": {s3test.Provider}, "address": {s3test.Address}, "bucket": {v.bucket(v.org)}}.Encode()
	}
	if needs("session") {
		here := v.session
		v.signedIn()
		v.values["session"], v.session = v.sessionID(), here
	}
}

func (s *scene) apiKey(userID string, o organization, scopes authz.Set) (id, full string) {
	s.t.Helper()
	prefix := "ark_" + strings.ReplaceAll(unique("key"), "-", "")
	full = prefix + "_" + token.New()
	return s.value(`INSERT INTO api_keys (organization_id, user_id, created_by, name, prefix, secret_hash, scopes, expires_at) VALUES ($1, $2, $2, $3, $3, $4, $5, now() + interval '30 days') RETURNING id::text`,
		o.id, userID, prefix, token.Hash(full), scopes), full
}

func (v *visitor) invitation(email string) (held string) {
	v.t.Helper()
	held = token.New()
	v.values["invitation"] = v.value(`
		INSERT INTO invitations (organization_id, email, role_id, token_hash, invited_by, expires_at)
		SELECT $1, $2, $3, $4, m.user_id, now() + interval '7 days' FROM memberships m JOIN roles r ON r.id = m.role_id WHERE m.organization_id = $1 AND r.key = 'owner' LIMIT 1
		RETURNING id::text`, v.org.id, email, v.roleID("viewer"), token.Hash(held))
	return held
}

func (s *scene) provider() string {
	s.t.Helper()
	made := read[struct{ ID string }](s.t, s.operator.must(http.MethodPost, "/api/v1/admin/sign-in-providers", map[string]any{
		"name": "Provider", "issuer": openidtest.IssuerNamed(unique("p")), "client_id": openidtest.ClientID, "client_secret": openidtest.ClientSecret,
	}))
	s.operator.must(http.MethodPatch, "/api/v1/admin/sign-in-providers/"+made.ID, map[string]any{"enabled": true})
	return made.ID
}

func (v *visitor) path(route router.Route) string {
	v.t.Helper()
	if v.link != "" {
		return v.link
	}
	return pathParameter.ReplaceAllStringFunc(route.Path, func(parameter string) string {
		name := strings.Trim(parameter, "{}")
		if name == "path..." {
			return ""
		}
		value, known := v.values[name]
		if !known {
			v.t.Fatalf("the scene has no %s for %s", name, route.Pattern())
		}
		return value
	})
}

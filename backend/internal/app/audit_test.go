package app_test

import (
	"cmp"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LunarLabsLLC/Ark/backend/internal/app"
	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/router"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/openid/openidtest"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/passkeys/passkeytest"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/token"
)

const callback = "GET /api/v1/auth/providers/{provider}/callback"

var withoutEvent = map[string]string{
	"POST /api/v1/auth/invitations/preview":        "",
	"POST /api/v1/auth/passkey/challenge":          "+",
	"POST /api/v1/auth/providers/{provider}/start": "+",
	"POST /api/v1/auth/attempt/passkey/challenge":  "-+",
}

var usedWithoutEvent = map[string]string{
	"POST /api/v1/auth/attempt/passkey": `
		SELECT '- sign_in_attempts ' || to_jsonb(t)::text || E'\n+ sign_in_attempts ' || (to_jsonb(t) || '{"ceremony": null}')::text FROM sign_in_attempts t WHERE token_hash = $1`,
	callback: `
		SELECT '- sign_in_attempts ' || to_jsonb(t)::text || E'\n+ sign_in_attempts ' || (to_jsonb(t) || '{"stage": "returned"}')::text FROM sign_in_attempts t WHERE token_hash = $1`,
	"POST /api/v1/me/passkeys": `
		SELECT '- sign_in_method_setups ' || to_jsonb(t)::text FROM sign_in_method_setups t JOIN sessions s ON s.id = t.session_id WHERE s.token_hash = $1 AND t.method = 'passkey'`,
}

func (p prepared) usesWithoutEvent() string {
	p.t.Helper()
	statement, known := usedWithoutEvent[p.route.Pattern()]
	if !known {
		return ""
	}
	return p.value(statement, token.Hash(cmp.Or(p.session, p.attempt)))
}

func (s *scene) changing() []router.Route {
	routes := []router.Route{s.route(callback)}
	routes[0].Action = "session.start"
	for _, route := range s.app.API.Routes() {
		if route.Changes() {
			routes = append(routes, route)
		}
	}
	return routes
}

func (s *scene) records(name string, r answer, want event) {
	s.t.Helper()
	var found []event
	for _, one := range s.events(r.Header.Get("X-Request-Id")) {
		if one.Action == want.Action {
			found = append(found, one)
		}
	}
	if len(found) != 1 {
		s.t.Errorf("%s = %d and has %d events %s", name, r.StatusCode, len(found), want.Action)
		return
	}
	got := found[0]
	if got.Result != want.Result || got.Reason != want.Reason || got.OrganizationID != want.OrganizationID || want.ActorID != "" && got.ActorID != want.ActorID || got.TargetType == "" {
		s.t.Errorf("%s writes the event %+v, want %+v", name, got, want)
	}
}

var refusedSignIns = map[string]func(p *prepared) (reason string){
	"POST /api/v1/setup": func(p *prepared) string {
		p.sent = object{"secret": "wrong", "email": "first@example.com", "name": "First", "password": rightPassword}
		return "setup_refused"
	},
	signInRoute: func(p *prepared) string {
		p.sent = object{"email": "nobody@example.com", "password": rightPassword}
		return "invalid_credentials"
	},
	"POST /api/v1/auth/invitations/register": func(p *prepared) string {
		p.sent = object{"token": "wrong", "name": "Nobody", "password": rightPassword}
		return "invitation_invalid"
	},
	"POST /api/v1/auth/attempt/register": func(p *prepared) string {
		p.run(`DELETE FROM invitations`)
		return "invitation_invalid"
	},
	"POST /api/v1/auth/attempt/code": func(p *prepared) string {
		p.sent = object{"method": "recovery_code", "code": "wrong"}
		return "invalid_code"
	},
	"POST /api/v1/auth/attempt/passkey": func(p *prepared) string {
		stranger := passkeytest.New(p.t, publicURL)
		stranger.Create(p.challenge("/api/v1/auth/attempt/passkey/challenge"))
		p.sent = object{"credential": stranger.Sign(p.challenge("/api/v1/auth/attempt/passkey/challenge"))}
		return "passkey_refused"
	},
	cancels: func(*prepared) string { return "cancelled" },
	callback: func(p *prepared) string {
		p.idp.SignInAs(openidtest.Claims{"sub": unique("subject"), "email": "nobody@example.com", "email_verified": true, "name": "Nobody"})
		return "not_connected"
	},
}

const signInRoute = "POST " + signInPath

func (s *scene) auditFails(act func()) {
	s.t.Helper()
	s.cannotAdd("audit_events", act)
}

func (s *scene) cannotAdd(table string, act func()) {
	s.t.Helper()
	application := pgx.Identifier{s.db.application.User.Username()}.Sanitize()
	change := func(statement string) {
		if _, err := s.owner.Exec(s.t.Context(), statement); err != nil {
			s.t.Fatal(err)
		}
	}
	change("REVOKE INSERT ON " + table + " FROM " + application)
	defer change("GRANT INSERT ON " + table + " TO " + application)
	act()
}

func without(state string, tables ...string) string {
	return strings.Join(slices.DeleteFunc(strings.Split(state, "\n"), func(line string) bool {
		return slices.ContainsFunc(tables, func(table string) bool { return strings.HasPrefix(line, table+" ") })
	}), "\n")
}

func (s *scene) readyToChange() []prepared {
	s.t.Helper()
	var ready []prepared
	for _, route := range s.changing() {
		if _, silent := withoutEvent[route.Pattern()]; !silent {
			ready = append(ready, s.visitor(route, authz.RoleOwner).ready(route))
		}
	}
	return ready
}

func TestA4(t *testing.T) {
	t.Run("audit-every-changing-route", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		organizationOf := func(route router.Route, status int) string {
			if route.Access == router.Member && status != http.StatusNotFound {
				return s.home.id
			}
			return ""
		}
		for _, route := range s.changing() {
			spoil, known := refusedSignIns[route.Pattern()]
			if known != (route.Access < router.SignedIn && route.Action != "") {
				t.Errorf("%s: a refused sign-in is tried: %v", route.Pattern(), known)
			}
			if known {
				ready := s.visitor(route, "").ready(route)
				reason := spoil(&ready)
				if r := ready.perform(); r.StatusCode >= http.StatusBadRequest || route.Pattern() == callback || route.Pattern() == cancels {
					s.records(route.Pattern()+" when it is refused", r, event{Action: route.Action, Result: "refused", Reason: reason})
				} else {
					t.Errorf("%s = %d %s, want a refusal", route.Pattern(), r.StatusCode, r.body)
				}
			}
		}
		for _, route := range s.changing() {
			name := route.Pattern()
			ready := s.visitor(route, authz.RoleOwner).ready(route)
			if route.Access >= router.SignedIn {
				r := ready.perform("Origin: https://evil.example")
				s.records(name+" from another origin", r, event{Action: route.Action, Result: "refused", Reason: "foreign_origin", ActorID: ready.userID})
			}
			before := s.state(s.owner)
			r := ready.perform()
			if r.StatusCode >= http.StatusBadRequest {
				t.Fatalf("%s = %d %s", name, r.StatusCode, r.body)
			}
			if name == cancels {
				continue
			}
			if want, silent := withoutEvent[name]; silent {
				changes, signs := difference(before, s.state(s.owner)), ""
				for line := range strings.Lines(changes) {
					signs += line[:1]
				}
				if without(changes, "+ sign_in_attempts", "- sign_in_attempts") != "" || signs != want {
					t.Errorf("%s changes more than a sign-in that has begun and has no event:\n%s", name, changes)
				}
				if events := s.events(r.Header.Get("X-Request-Id")); len(events) != 0 || route.Action != "" {
					t.Errorf("%s is on the list of routes without an event, but has the action %q and writes %+v", name, route.Action, events)
				}
				continue
			}
			organization := organizationOf(route, r.StatusCode)
			switch route.Action {
			case "member.join":
				organization = s.other.id
			case "organization.create":
				organization = read[struct{ ID string }](t, r).ID
			}
			result := "done"
			if route.Action == "storage.test" {
				result = "intent"
			}
			s.records(name, r, event{Action: route.Action, Result: result, OrganizationID: organization, ActorID: ready.userID})
			s.run(`DELETE FROM identity_providers`)

			for _, role := range []string{"viewer", stranger} {
				if route.Access < router.InstanceAdministrator {
					continue
				}
				refused := s.visitorIn(s.home, route, s.person(s.home, role)).ready(route)
				if r := refused.perform(); r.StatusCode >= http.StatusBadRequest {
					reason := read[struct{ Code string }](t, r).Code
					s.records(name+" as "+role, r, event{Action: route.Action, Result: "refused", Reason: reason, OrganizationID: organizationOf(route, r.StatusCode), ActorID: refused.userID})
				} else if route.Needs != authz.OrgRead || role == stranger {
					t.Errorf("%s as %q = %d", name, role, r.StatusCode)
				}
				s.run(`DELETE FROM identity_providers`)
			}
		}
	})

	t.Run("audit-write-fails", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		ready := s.readyToChange()
		for _, p := range ready {
			if p.route.Pattern() == callback {
				s.browser().must(http.MethodPost, "/api/v1/auth/providers/"+p.values["provider"]+"/start", object{})
			}
		}
		s.auditFails(func() {
			for _, p := range ready {
				used, before := p.usesWithoutEvent(), s.state(s.owner)
				r := p.perform()
				refused(t, p.route.Pattern()+" without an event", r, http.StatusInternalServerError, "internal_error")
				if changes := difference(before, s.state(s.owner)); changes != used {
					t.Errorf("%s without an event changed the database:\n%s\nwant\n%s", p.route.Pattern(), changes, used)
				}
				if len(r.Cookies()) > 0 {
					t.Errorf("%s without an event sets a cookie", p.route.Pattern())
				}
				if p.route.Access >= router.SignedIn {
					refused(t, p.route.Pattern()+" refused without an event", p.perform("Origin: null"), http.StatusInternalServerError, "internal_error")
				}
			}
		})
		if r := ready[len(ready)-1].perform(); r.StatusCode >= http.StatusBadRequest {
			t.Errorf("after the repair = %d %s", r.StatusCode, r.body)
		}
	})

	t.Run("audit-change-as-application", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		s.operator.must(http.MethodPost, "/api/v1/admin/organizations", object{"name": "Audited"})
		before := s.state(s.owner, "audit_events")
		if !strings.Contains(before, "organization.create") {
			t.Fatal("there is no event to change")
		}
		for _, statement := range []string{
			`UPDATE audit_events SET actor_name = 'Nobody'`, `DELETE FROM audit_events`, `TRUNCATE audit_events`, `DROP TABLE audit_events`,
			`ALTER TABLE audit_events DISABLE TRIGGER ALL`, `CREATE TABLE audit_events_copy (id int)`, `DELETE FROM schema_migrations`, `SET ROLE ` + pgx.Identifier{s.db.owner.User.Username()}.Sanitize(),
		} {
			_, err := s.pool.Exec(t.Context(), statement)
			if answer, ok := errors.AsType[*pgconn.PgError](err); !ok || answer.Code != "42501" {
				t.Errorf("%s: %v, want permission denied", statement, err)
			}
		}
		for _, statement := range []string{`UPDATE audit_events SET actor_name = 'Nobody'`, `DELETE FROM audit_events`, `TRUNCATE audit_events`} {
			if _, err := s.owner.Exec(t.Context(), statement); err == nil {
				t.Errorf("%s works for the owner of the tables", statement)
			}
		}
		if after := s.state(s.owner, "audit_events"); after != before {
			t.Error("the events have changed")
		}
		cfg := configure(t, s.db.owner.String())
		if _, err := app.Build(t.Context(), cfg, s.owner, nowhere(), jsonLog(&syncBuffer{}), ""); err == nil || !strings.Contains(err.Error(), "can change the audit log") {
			t.Errorf("the server starts with the owner of the tables: %v", err)
		}
	})
}

package app_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/openid/openidtest"
)

func TestDeadlinesPassWhileWaiting(t *testing.T) {
	const (
		shortly        = 4 * time.Second
		sessionEnds    = `UPDATE sessions SET expires_at = now() + $1::interval`
		hourPasses     = `UPDATE sessions SET authenticated_at = now() - interval '1 hour' + $1::interval`
		minutesPass    = `UPDATE sessions SET authenticated_at = now() - interval '5 minutes' + $1::interval`
		invitationEnds = `UPDATE invitations SET expires_at = now() + $1::interval`
		attemptEnds    = `UPDATE sign_in_attempts SET expires_at = now() + $1::interval`
		setupEnds      = `UPDATE sign_in_method_setups SET expires_at = now() + $1::interval`
	)
	organization := func(p prepared) string { return p.org.id }
	account := func(p prepared) string { return p.userID }
	provider := func(p prepared) string { return p.values["provider"] }
	only := func(p prepared) string { return p.value(`SELECT id::text FROM instance`) }
	for name, c := range map[string]struct {
		pattern, deadline, table string
		locked                   func(p prepared) string
		status                   int
		code                     string
	}{
		"session in an organization":              {"PATCH /api/v1/orgs/{org}", sessionEnds, "organizations", organization, http.StatusUnauthorized, "unauthenticated"},
		"recent sign-in in an organization":       {"PATCH /api/v1/orgs/{org}/members/{member}", hourPasses, "organizations", organization, http.StatusForbidden, "recent_sign_in_required"},
		"recent sign-in while a storage is added": {"POST /api/v1/orgs/{org}/storages", hourPasses, "organizations", organization, http.StatusForbidden, "recent_sign_in_required"},
		"session while a storage test is ordered": {"POST /api/v1/orgs/{org}/storages/{storage}/tests", sessionEnds, "organizations", organization, http.StatusUnauthorized, "unauthenticated"},
		"new sign-in while a kit is delivered":    {"POST /api/v1/orgs/{org}/recovery-kit", minutesPass, "organizations", organization, http.StatusForbidden, "recent_sign_in_required"},
		"recent sign-in while a kit is accepted":  {"POST /api/v1/orgs/{org}/recovery-kit/acceptance", hourPasses, "organizations", organization, http.StatusForbidden, "recent_sign_in_required"},
		"recent sign-in for a repository":         {"POST /api/v1/orgs/{org}/repositories", hourPasses, "organizations", organization, http.StatusForbidden, "recent_sign_in_required"},
		"session in an account":                   {"PATCH /api/v1/me", sessionEnds, "users", account, http.StatusUnauthorized, "unauthenticated"},
		"recent sign-in in an account":            {"PUT /api/v1/me/password", hourPasses, "users", account, http.StatusForbidden, "recent_sign_in_required"},
		"recent sign-in of an operator":           {"POST /api/v1/admin/sign-in-providers", hourPasses, "users", account, http.StatusForbidden, "recent_sign_in_required"},
		"invitation of an account":                {"POST /api/v1/invitations/accept", invitationEnds, "organizations", organization, http.StatusNotFound, "invitation_invalid"},
		"invitation of a new account":             {"POST /api/v1/auth/invitations/register", invitationEnds, "organizations", organization, http.StatusNotFound, "invitation_invalid"},
		"second step": {"POST /api/v1/auth/attempt/code", attemptEnds, "users", func(p prepared) string {
			return p.value(`SELECT user_id::text FROM sign_in_attempts`)
		}, http.StatusConflict, "sign_in_stopped"},
		"new account of a provider":               {"POST /api/v1/auth/attempt/register", attemptEnds, "identity_providers", provider, http.StatusConflict, "sign_in_stopped"},
		"session while places are counted":        {"POST /api/v1/admin/organizations", sessionEnds, "instance", only, http.StatusUnauthorized, "unauthenticated"},
		"recent sign-in while places are counted": {"POST /api/v1/admin/sign-in-providers", hourPasses, "instance", only, http.StatusForbidden, "recent_sign_in_required"},
		"recent sign-in while a provider changes": {"PATCH /api/v1/admin/sign-in-providers/{provider}", hourPasses, "identity_providers", provider, http.StatusForbidden, "recent_sign_in_required"},
		"session while a provider ends":           {"DELETE /api/v1/admin/sign-in-providers/{provider}", sessionEnds, "identity_providers", provider, http.StatusUnauthorized, "unauthenticated"},
		"recent sign-in while a role changes": {"PUT /api/v1/orgs/{org}/roles/{role}", hourPasses, "roles", func(p prepared) string {
			return p.values["role"]
		}, http.StatusForbidden, "recent_sign_in_required"},
		"session while the account changes":     {"POST /api/v1/invitations/accept", sessionEnds, "users", account, http.StatusUnauthorized, "unauthenticated"},
		"invitation while the account changes":  {"POST /api/v1/invitations/accept", invitationEnds, "users", account, http.StatusNotFound, "invitation_invalid"},
		"sign-in while an organization changes": {"POST /api/v1/auth/attempt/register", attemptEnds, "organizations", organization, http.StatusConflict, "sign_in_stopped"},
		"set-up of an authenticator app":        {"POST /api/v1/me/authenticator-app/confirm", setupEnds, "users", account, http.StatusConflict, "setup_stopped"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := populate(t)
			ready := s.visitor(s.route(c.pattern), authz.RoleOwner).ready(s.route(c.pattern))
			locked := c.locked(ready)
			s.run(c.deadline, shortly)
			got, before := s.duringALock(c.table, locked, func() answer { return ready.perform() }, func(tx pgx.Tx) {
				if _, err := tx.Exec(t.Context(), `SELECT pg_sleep($1)`, shortly.Seconds()); err != nil {
					t.Fatal(err)
				}
			})
			refused(t, "after the end of the "+name, got, c.status, c.code)
			s.stillIs(name, before)
		})
	}
}

func TestDeadlinesPassWhileTheProviderIsChanged(t *testing.T) {
	const shortly = 4 * time.Second
	for name, c := range map[string]struct{ deadline, end string }{
		"nothing":            {"", "done"},
		"the recent sign-in": {`UPDATE sessions SET authenticated_at = now() - interval '1 hour' + $1::interval`, "signed_out"},
		"the session":        {`UPDATE sessions SET expires_at = now() + $1::interval`, "expired"},
		"the attempt":        {`UPDATE sign_in_attempts SET expires_at = now() + $1::interval`, "expired"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := populate(t)
			route := s.route("POST /api/v1/me/providers/{provider}/connect")
			v := s.visitor(route, "viewer")
			v.alsoSignedIn()
			s.idp.SignInAs(openidtest.Claims{"sub": unique("subject"), "email": v.email, "email_verified": true, "name": v.name})
			started := read[struct{ Address string }](t, v.must(route.Method, v.path(route), nil))
			back := s.idp.Authorize(t, started.Address).RequestURI()
			if c.deadline != "" {
				s.run(c.deadline, shortly)
			}
			s.endsAs("connecting after the end of "+name, "account.provider_connect "+c.end, func() {
				_, before := s.duringALock("identity_providers", v.values["provider"], func() answer { return v.call(http.MethodGet, back, nil) }, func(tx pgx.Tx) {
					if _, err := tx.Exec(t.Context(), `UPDATE identity_providers SET name = 'Another'`); err != nil {
						t.Fatal(err)
					}
					if _, err := tx.Exec(t.Context(), `SELECT pg_sleep($1)`, shortly.Seconds()); err != nil {
						t.Fatal(err)
					}
				})
				changed := difference(without(before, "sign_in_attempts"), without(s.state(s.owner), "sign_in_attempts"))
				if (changed == "") != (c.deadline != "") {
					t.Errorf("connecting after the end of %s changed:\n%s", name, changed)
				}
			})
		})
	}
}

func TestASignInExpiresWhileItWaits(t *testing.T) {
	const shortly = 4 * time.Second
	type waiting struct {
		tab        *browser
		table, id  string
		method, at string
		body       any
		status     int
		action     string
	}
	for name, begin := range map[string]func(s *scene) waiting{
		"for the authenticator app": func(s *scene) waiting {
			person := s.person(s.home, "viewer")
			key := person.startApp()
			person.must(http.MethodPost, "/api/v1/me/authenticator-app/confirm", object{"code": code(t, key, 0)})
			app := s.value(`SELECT id::text FROM authenticator_apps WHERE user_id = $1`, person.userID)
			typed := object{"method": "authenticator_app", "code": code(t, key, 30*time.Second)}
			return waiting{person.afterPassword(), "authenticator_apps", app, http.MethodPost, withCode, typed, http.StatusConflict, "session.start"}
		},
		"for the session that a passkey replaces": func(s *scene) waiting {
			tab := s.person(s.home, "viewer")
			device := tab.addsPasskey()
			device.Count++
			signed := object{"credential": device.Sign(tab.challenge(aloneWithPasskey))}
			return waiting{tab, "sessions", tab.sessionID(), http.MethodPost, withPasskey, signed, http.StatusConflict, "session.start"}
		},
		"for the account at a provider": func(s *scene) waiting {
			person, v := s.person(s.home, "viewer"), s.visitor(s.route(callback), "")
			v.connected(person, v.values["provider"])
			return waiting{v.browser, "users", person.userID, http.MethodGet, v.leave(object{}), nil, http.StatusSeeOther, "session.start"}
		},
		"for the sessions that a connection ends": func(s *scene) waiting {
			route := s.route("POST /api/v1/me/providers/{provider}/connect")
			v := s.visitor(route, "viewer")
			other := v.alsoSignedIn()
			s.idp.SignInAs(openidtest.Claims{"sub": unique("subject"), "email": v.email, "email_verified": true, "name": v.name})
			started := read[struct{ Address string }](t, v.must(route.Method, v.path(route), nil))
			back := s.idp.Authorize(t, started.Address).RequestURI()
			return waiting{v.browser, "sessions", other.sessionID(), http.MethodGet, back, nil, http.StatusSeeOther, "account.provider_connect"}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := populate(t)
			w := begin(s)
			session := w.tab.session
			s.run(`UPDATE sign_in_attempts SET expires_at = now() + $1::interval`, shortly)
			counted := s.counted()
			s.endsAs("a sign-in that expired while it waited "+name, w.action+" expired", func() {
				got, before := s.duringALock(w.table, w.id, func() answer { return w.tab.call(w.method, w.at, w.body) }, func(tx pgx.Tx) {
					if _, err := tx.Exec(t.Context(), `SELECT pg_sleep($1)`, shortly.Seconds()); err != nil {
						t.Fatal(err)
					}
				})
				if got.StatusCode != w.status || w.tab.session != session {
					t.Errorf("a sign-in that expired while it waited %s = %d %s", name, got.StatusCode, got.body)
				}
				if after := s.counted(); after != counted {
					t.Errorf("a sign-in that expired while it waited %s counts %d wrong proofs", name, after-counted)
				}
				if changed := difference(without(before, "sign_in_attempts"), without(s.state(s.owner), "sign_in_attempts")); changed != "" {
					t.Errorf("a sign-in that expired while it waited %s changed:\n%s", name, changed)
				}
			})
		})
	}
}

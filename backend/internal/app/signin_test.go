package app_test

import (
	"net/http"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/router"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/openid/openidtest"
)

const signInPath = "/api/v1/auth/sign-in"

func (s *scene) route(pattern string) router.Route {
	s.t.Helper()
	routes := s.app.API.Routes()
	i := slices.IndexFunc(routes, func(route router.Route) bool { return route.Pattern() == pattern })
	if i < 0 {
		s.t.Fatalf("there is no %s", pattern)
	}
	return routes[i]
}

func (b *browser) alsoSignedIn() *browser {
	b.t.Helper()
	other := b.browser()
	other.userID, other.email, other.name = b.userID, b.email, b.name
	other.signedIn()
	return other
}

func (b *browser) signsIn() answer {
	b.t.Helper()
	return b.call(http.MethodPost, signInPath, object{"email": b.email, "password": rightPassword})
}

func (b *browser) hasSession() bool {
	b.t.Helper()
	r := b.call(http.MethodGet, "/api/v1/me", nil)
	if r.StatusCode != http.StatusOK {
		refused(b.t, "an ended session", r, http.StatusUnauthorized, "unauthenticated")
	}
	return r.StatusCode == http.StatusOK
}

var withoutRecentSignIn = []string{
	"POST /api/v1/auth/sign-out",
	"PATCH /api/v1/me",
	"DELETE /api/v1/me/sessions",
	"DELETE /api/v1/me/sessions/{session}",
	"PATCH /api/v1/orgs/{org}",
	"POST /api/v1/orgs/{org}/projects",
	"PATCH /api/v1/orgs/{org}/projects/{project}",
	"POST /api/v1/admin/organizations",
}

func TestA2(t *testing.T) {
	t.Run("session-after-sign-out", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		person := s.browser()
		person.email = s.person(s.home, "viewer").email
		if r := person.signsIn(); r.StatusCode != http.StatusOK || !person.hasSession() {
			t.Fatalf("sign-in = %d %s", r.StatusCode, r.body)
		}
		held := person.session
		person.must(http.MethodPost, "/api/v1/auth/sign-out", nil)
		if person.session != "" {
			t.Error("signing out leaves the cookie")
		}
		person.session = held
		refused(t, "the old cookie", person.call(http.MethodGet, "/api/v1/me", nil), http.StatusUnauthorized, "unauthenticated")
		refused(t, "a change with the old cookie", person.call(http.MethodPatch, "/api/v1/me", object{"name": "Another"}), http.StatusUnauthorized, "unauthenticated")
		if left := s.value(`SELECT count(*)::text FROM sessions s JOIN users u ON u.id = s.user_id WHERE u.email = $1`, person.email); left != "1" {
			t.Errorf("%s sessions are left, want the one of the other browser", left)
		}
	})

	t.Run("session-after-reset", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		for _, pattern := range []string{
			"PUT /api/v1/me/password",
			"POST /api/v1/me/authenticator-app/confirm",
			"DELETE /api/v1/me/authenticator-app",
			"POST /api/v1/me/passkeys",
			"DELETE /api/v1/me/passkeys/{passkey}",
			"POST /api/v1/me/recovery-codes",
			"DELETE /api/v1/me/providers/{provider}",
			"DELETE /api/v1/me/sessions",
		} {
			ready := s.visitor(s.route(pattern), "viewer").ready(s.route(pattern))
			other := ready.alsoSignedIn()
			if r := ready.perform(); r.StatusCode >= http.StatusBadRequest {
				t.Fatalf("%s = %d %s", pattern, r.StatusCode, r.body)
			}
			if other.hasSession() || !ready.hasSession() {
				t.Errorf("%s: another session goes on, or the own one ends", pattern)
			}
		}

		connecting := s.visitor(s.route("POST /api/v1/me/providers/{provider}/connect"), "viewer")
		other := connecting.alsoSignedIn()
		started := read[struct{ Address string }](t, connecting.must(http.MethodPost, "/api/v1/me/providers/"+connecting.values["provider"]+"/connect", nil))
		connecting.must(http.MethodGet, s.idp.Authorize(t, started.Address).RequestURI(), nil)
		if s.value(`SELECT count(*)::text FROM user_identities WHERE user_id = $1`, connecting.userID) != "1" || other.hasSession() || !connecting.hasSession() {
			t.Error("connecting a provider: it is not connected, another session goes on, or the own one ends")
		}

		for change, body := range map[string]object{
			"disabled": {"enabled": false}, "deleted": nil, "renamed": {"name": "Another", "client_id": openidtest.ClientID},
			"given another client": {"client_id": "another"}, "given another secret": {"client_secret": openidtest.ClientSecret},
		} {
			arriving := s.visitor(s.route("GET /api/v1/auth/providers/{provider}/callback"), "")
			arriving.ready(s.route("GET /api/v1/auth/providers/{provider}/callback")).perform()
			if !arriving.hasSession() {
				t.Fatal("the sign-in at the provider gives no session")
			}
			path := "/api/v1/admin/sign-in-providers/" + arriving.values["provider"]
			if change == "deleted" {
				s.operator.must(http.MethodDelete, path, nil)
			} else {
				s.operator.must(http.MethodPatch, path, body)
			}
			if goesOn := arriving.hasSession(); goesOn != (change == "renamed") {
				t.Errorf("a session goes on after its provider was %s: %v", change, goesOn)
			}
		}

		person := s.person(s.home, "viewer")
		codes := person.addApp()
		waiting := s.browser()
		waiting.email = person.email
		waiting.signsIn()
		person.must(http.MethodPut, "/api/v1/me/password", object{"current_password": rightPassword, "new_password": nextPassword})
		refused(t, "a sign-in that began with the old password",
			waiting.call(http.MethodPost, "/api/v1/auth/attempt/code", object{"method": "recovery_code", "code": codes[0]}), http.StatusConflict, "sign_in_stopped")
		refused(t, "the old password", waiting.signsIn(), http.StatusUnauthorized, "invalid_credentials")
	})

	t.Run("sign-in-limits", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		person := s.person(s.home, "viewer")
		guess := func(b *browser, email, password string) string {
			t.Helper()
			r := b.call(http.MethodPost, signInPath, object{"email": email, "password": password})
			if (r.StatusCode == http.StatusTooManyRequests) != (r.Header.Get("Retry-After") != "") {
				t.Errorf("%d with Retry-After %q", r.StatusCode, r.Header.Get("Retry-After"))
			}
			if b.session != "" {
				t.Error("a guess gives a session")
			}
			return refusal(t, r)
		}
		answers := map[string][]string{}
		for _, email := range []string{person.email, "nobody@example.com"} {
			for range 8 {
				answers[email] = append(answers[email], guess(s.browser(), email, "a wrong password"))
			}
			answers[email] = append(answers[email], guess(s.browser(), email, rightPassword))
		}
		known, unknown := answers[person.email], answers["nobody@example.com"]
		if !slices.Equal(known, unknown) {
			t.Errorf("the answers tell whether an account exists: %q and %q", known, unknown)
		}
		if known[0] != "401 invalid_credentials: The email address or password is wrong." || !slices.ContainsFunc(known[5:], tooMany) || !tooMany(known[8]) {
			t.Errorf("guessing one account from many addresses: %q", known)
		}

		one, guesses := s.browser(), 0
		for guesses < 200 && !tooMany(guess(one, "person-"+strconv.Itoa(guesses)+"@example.com", "a wrong password")) {
			guesses++
		}
		if guesses < 10 || guesses == 200 {
			t.Errorf("guessing many accounts from one address was stopped after %d", guesses)
		}

		person = s.person(s.home, "viewer")
		person.addApp()
		thief := s.browser()
		thief.email = person.email
		thief.signsIn()
		stopped := 0
		for range 8 {
			r := thief.call(http.MethodPost, "/api/v1/auth/attempt/code", object{"method": "authenticator_app", "code": "000000"})
			if r.StatusCode == http.StatusTooManyRequests {
				stopped++
			} else {
				refused(t, "a wrong code", r, http.StatusUnauthorized, "invalid_code")
			}
		}
		if stopped < 3 {
			t.Errorf("guessing codes: %d of 8 were stopped", stopped)
		}

		person = s.person(s.home, "viewer")
		device, provider := person.addsPasskey(), s.visitor(s.route(callback), "")
		s.guessedToday("password account "+person.email, 99)
		if last := guess(s.browser(), person.email, "a wrong password"); last != known[0] {
			t.Errorf("the last guess of the day = %s", last)
		}
		another := populated(t, launch(t, s.db, configure(t, s.db.application.String()), s.Network()), s.outside)
		for name, server := range map[string]*scene{"this server": s, "another server": another} {
			thief := server.browser()
			thief.email = person.email
			r := thief.signsIn()
			refused(t, "the right password after the guesses of a day at "+name, r, http.StatusTooManyRequests, "rate_limited")
			if wait, err := strconv.Atoi(r.Header.Get("Retry-After")); err != nil || wait < 19*60*60 || wait > 20*60*60 {
				t.Errorf("%s says to wait %d seconds: %v", name, wait, err)
			}
		}
		if person.signsIn(); !person.hasSession() || person.step() != "second_step" {
			t.Error("whoever is signed in cannot confirm the password while somebody else guesses it")
		}
		alone := s.browser()
		if alone.signs(device, alone.challenge(aloneWithPasskey)); !alone.hasSession() {
			t.Error("a passkey does not work while somebody else guesses the password")
		}
		s.run(`DELETE FROM passkeys WHERE user_id = $1`, person.userID)
		provider.connected(person, provider.values["provider"])
		if provider.must(http.MethodGet, provider.leave(object{}), nil); !provider.hasSession() {
			t.Error("a provider does not work while somebody else guesses the password")
		}
	})

	t.Run("recent-sign-in-every-sensitive-route", func(t *testing.T) {
		t.Parallel()
		s, asked := populate(t), 0
		for _, route := range s.app.API.Routes() {
			if route.Access < router.SignedIn {
				continue
			}
			recent := route.Changes() && !slices.Contains(withoutRecentSignIn, route.Pattern())
			ready := s.visitor(route, authz.RoleOwner).ready(route)
			since := func(ago time.Duration) {
				s.run(`UPDATE sessions SET authenticated_at = now() - make_interval(secs => $2) WHERE user_id = $1`, ready.userID, ago.Seconds())
			}
			limit := time.Hour
			if route.New {
				limit = 5 * time.Minute
			}
			if since(limit + time.Minute); recent {
				asked++
				s.unchanged(route.Pattern(), func() {
					refused(t, route.Pattern()+" after "+limit.String()+" and a minute", ready.perform(), http.StatusForbidden, "recent_sign_in_required")
				})
				since(limit - time.Minute)
			}
			if r := ready.perform(); r.StatusCode >= http.StatusBadRequest {
				t.Errorf("%s = %d %s", route.Pattern(), r.StatusCode, r.body)
			}
			s.run(`DELETE FROM identity_providers`)
		}
		if asked < 35 {
			t.Errorf("only %d routes ask for a recent sign-in", asked)
		}
		for _, pattern := range withoutRecentSignIn {
			s.route(pattern)
		}
	})

	t.Run("totp-and-recovery-code-once", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		for round := range 10 {
			for _, method := range []string{"authenticator_app", "recovery_code"} {
				person := s.person(s.home, "viewer")
				key := person.startApp()
				confirming := code(t, key, 0)
				codes := read[recoveryCodes](t, person.must(http.MethodPost, "/api/v1/me/authenticator-app/confirm", object{"code": confirming})).Codes
				typed := codes[round%len(codes)]
				if method == "authenticator_app" {
					typed = code(t, key, 30*time.Second)
				}
				thieves := []*browser{s.browser(), s.browser()}
				for _, thief := range thieves {
					thief.email = person.email
					thief.signsIn()
				}
				answers := make([]answer, len(thieves))
				s.atOnce(len(thieves), func(i int) {
					answers[i] = thieves[i].call(http.MethodPost, "/api/v1/auth/attempt/code", object{"method": method, "code": typed})
				})
				statuses := []int{answers[0].StatusCode, answers[1].StatusCode}
				if slices.Sort(statuses); !slices.Equal(statuses, []int{http.StatusOK, http.StatusUnauthorized}) {
					t.Errorf("one %s twice at the same moment: %v", method, statuses)
				}
				for i, thief := range thieves {
					if (answers[i].StatusCode == http.StatusOK) != (thief.session != "") {
						t.Errorf("the answer %d and the session do not fit", answers[i].StatusCode)
					}
				}
				late := thieves[0]
				if answers[0].StatusCode == http.StatusOK {
					late = thieves[1]
				}
				refused(t, "a used "+method, late.call(http.MethodPost, "/api/v1/auth/attempt/code", object{"method": method, "code": typed}), http.StatusUnauthorized, "invalid_code")
			}
		}
		person := s.person(s.home, "viewer")
		key := person.startApp()
		confirming := code(t, key, 0)
		person.must(http.MethodPost, "/api/v1/me/authenticator-app/confirm", object{"code": confirming})
		thief := s.browser()
		thief.email = person.email
		thief.signsIn()
		refused(t, "the code that added the app", thief.call(http.MethodPost, "/api/v1/auth/attempt/code", object{"method": "authenticator_app", "code": confirming}), http.StatusUnauthorized, "invalid_code")
	})
}

func tooMany(refusal string) bool { return refusal[:3] == "429" }

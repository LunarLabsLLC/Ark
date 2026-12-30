package app_test

import (
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/LunarLabsLLC/Ark/backend/internal/identity/passkeys/passkeytest"
)

func TestSecondFactorIsSpentWithTheSession(t *testing.T) {
	t.Run("an event cannot be written", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		for _, method := range []string{"authenticator_app", "recovery_code"} {
			person := s.person(s.home, "viewer")
			key := person.startApp()
			codes := read[recoveryCodes](t, person.must(http.MethodPost, "/api/v1/me/authenticator-app/confirm", object{"code": code(t, key, 0)})).Codes
			sent := object{"method": method, "code": codes[0]}
			if method == "authenticator_app" {
				sent["code"] = code(t, key, 30*time.Second)
			}
			waiting := person.afterPassword()
			s.unchanged(method, func() {
				s.auditFails(func() {
					refused(t, method+" without an event", waiting.call(http.MethodPost, withCode, sent), http.StatusInternalServerError, "internal_error")
				})
			})
			s.nobody(waiting, method+" without an event")
			if r := waiting.call(http.MethodPost, withCode, sent); r.StatusCode != http.StatusOK || !waiting.hasSession() {
				t.Errorf("the same %s after the repair = %d %s", method, r.StatusCode, r.body)
			}
		}
	})

	t.Run("two codes for one sign-in", underEveryIsolation(func(t *testing.T, s *scene) {
		for round := range 4 {
			person := s.person(s.home, "viewer")
			key := person.startApp()
			codes := read[recoveryCodes](t, person.must(http.MethodPost, "/api/v1/me/authenticator-app/confirm", object{"code": code(t, key, 0)})).Codes
			sent := []object{{"method": "recovery_code", "code": codes[0]}, {"method": "recovery_code", "code": codes[1]}}
			if round%2 == 1 {
				sent[1] = object{"method": "authenticator_app", "code": code(t, key, 30*time.Second)}
			}
			spent := func() string {
				return s.value(`SELECT (last_step + (SELECT count(*) FROM recovery_codes r WHERE r.user_id = a.user_id AND used_at IS NOT NULL))::text FROM authenticator_apps a WHERE user_id = $1`, person.userID)
			}
			before, waiting := spent(), person.afterPassword()
			tab := *waiting
			got := s.together(
				func() answer { return waiting.call(http.MethodPost, withCode, sent[0]) },
				func() answer { return tab.call(http.MethodPost, withCode, sent[1]) },
			)
			late := http.StatusConflict
			if s.value(`SHOW transaction_isolation`) != isolations[0] {
				late = got[1]
			}
			after, sessions := spent(), s.value(`SELECT count(*)::text FROM sessions WHERE user_id = $1`, person.userID)
			if !slices.Equal(got, []int{http.StatusOK, late}) || late < http.StatusBadRequest || sessions != "2" || s.value(`SELECT ($1::bigint - $2::bigint)::text`, after, before) != "1" {
				t.Errorf("two codes for one sign-in: %v, %s sessions, spent %s and then %s", got, sessions, before, after)
			}
		}
	}))
}

func TestFailedProofsAreEvents(t *testing.T) {
	t.Parallel()
	s := populate(t)
	for pattern, c := range map[string]struct {
		wrong     func(b *browser) object
		malformed object
	}{
		"PUT /api/v1/me/password": {
			func(*browser) object {
				return object{"current_password": "a wrong password", "new_password": nextPassword}
			},
			object{"current_password": rightPassword, "new_password": "short"},
		},
		"POST /api/v1/me/authenticator-app/confirm": {
			func(b *browser) object { b.startApp(); return object{"code": "000000"} },
			object{"code": nil},
		},
		"POST /api/v1/me/passkeys": {
			func(b *browser) object {
				device := passkeytest.New(t, publicURL)
				device.Origin = "https://attacker.test"
				return object{"name": "Key", "credential": device.Create(b.challenge(addsAPasskey + "/challenge"))}
			},
			object{"name": "", "credential": object{}},
		},
	} {
		route, person := s.route(pattern), s.person(s.home, "viewer")
		sent := c.wrong(person)
		r := person.call(route.Method, route.Path, sent)
		refused(t, pattern+" with a wrong proof", r, http.StatusUnprocessableEntity, "validation_failed")
		s.records(pattern+" with a wrong proof", r, event{Action: route.Action, Result: "refused", Reason: "proof_failed", ActorID: person.userID})
		r = person.call(route.Method, route.Path, c.malformed)
		refused(t, pattern+" with a malformed body", r, http.StatusUnprocessableEntity, "validation_failed")
		if events := s.events(r.Header.Get("X-Request-Id")); len(events) != 0 {
			t.Errorf("%s with a malformed body writes %+v", pattern, events)
		}
		sent = c.wrong(person)
		s.auditFails(func() {
			refused(t, pattern+" with a wrong proof and without an event", person.call(route.Method, route.Path, sent), http.StatusInternalServerError, "internal_error")
		})
	}
}

package app_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/token"
)

func (s *scene) charges(name string, places int, ask func() answer, status int, code string, want ...event) {
	s.t.Helper()
	before := s.counted()
	r := ask()
	if charged := s.counted() - before; charged != places {
		s.t.Errorf("%s = %d and is counted %d times, want %d", name, r.StatusCode, charged, places)
	}
	if code != "" {
		refused(s.t, name, r, status, code)
	} else if r.StatusCode != status {
		s.t.Errorf("%s = %d %s, want %d", name, r.StatusCode, r.body, status)
	}
	s.writes(name, r, want...)
}

func (b *browser) posting(path string, body any, headers ...string) func() answer {
	return func() answer { return b.call(http.MethodPost, path, body, headers...) }
}

func unproved(action, reason, userID string) event {
	return event{Action: action, Result: "refused", Reason: reason, TargetType: "account", TargetID: userID}
}

func TestOnlyAWrongProofIsCounted(t *testing.T) {
	const registerPath, invitedPath = "/api/v1/auth/attempt/register", "/api/v1/auth/invitations/register"
	t.Parallel()
	s := populate(t)
	typed := func(code string) object { return object{"method": "recovery_code", "code": code} }
	wrongApp := object{"method": "authenticator_app", "code": "000000"}

	paused := s.person(s.home, "viewer")
	codes := paused.addApp()
	s.run(`UPDATE authenticator_apps SET blocked_until = now() + interval '1 hour' WHERE user_id = $1`, paused.userID)
	s.guessedToday("code account "+paused.userID, 99)
	tab := paused.afterPassword()
	s.charges("a code while the app is paused", 0, tab.posting(withCode, wrongApp), http.StatusTooManyRequests, "rate_limited")
	s.charges("a recovery code after it", 0, tab.posting(withCode, typed(codes[0])), http.StatusOK, "", event{Action: "session.start", Result: "done", ActorID: paused.userID, TargetType: "account", TargetID: paused.userID})

	person := s.person(s.home, "viewer")
	codes = person.addApp()
	device := person.addsPasskey()
	sign := func(options json.RawMessage) object {
		device.Count++
		return object{"credential": device.Sign(options)}
	}
	tab = person.afterPassword()
	s.charges("a code of an unknown method", 0, tab.posting(withCode, object{"method": "letter", "code": codes[0]}), http.StatusUnprocessableEntity, "validation_failed")
	s.charges("an unreadable code", 0, tab.posting(withCode, object{"method": 1}), http.StatusBadRequest, "invalid_body")
	s.charges("an unreadable passkey", 0, tab.posting(withPasskey, object{"credential": object{}}), http.StatusUnprocessableEntity, "validation_failed")
	s.charges("a passkey without a challenge", 0, tab.posting(withPasskey, sign(s.browser().challenge(aloneWithPasskey))), http.StatusConflict, "sign_in_stopped")
	s.charges("a wrong code", 2, tab.posting(withCode, typed("wrong")), http.StatusUnauthorized, "invalid_code", unproved("session.start", "invalid_code", person.userID))
	options := tab.challenge(secondPasskey)
	device.Forged = true
	forged := sign(options)
	device.Forged = false
	s.charges("a wrong passkey", 1, tab.posting(withPasskey, forged), http.StatusUnauthorized, "passkey_refused", unproved("session.start", "passkey_refused", person.userID))
	s.charges("a passkey for a used challenge", 0, tab.posting(withPasskey, sign(options)), http.StatusConflict, "sign_in_stopped")

	for _, path := range []string{withCode, withPasskey} {
		waiting, sent := person.afterPassword(), typed(codes[0])
		if path == withPasskey {
			sent = sign(waiting.challenge(secondPasskey))
		}
		s.charges(path+" whose sign-in ends while it waits", 0, func() answer {
			got, _ := s.duringALock("users", person.userID, waiting.posting(path, sent), func(tx pgx.Tx) {
				if _, err := tx.Exec(t.Context(), `DELETE FROM sign_in_attempts WHERE token_hash = $1`, token.Hash(waiting.attempt)); err != nil {
					t.Fatal(err)
				}
			})
			return got
		}, http.StatusConflict, "sign_in_stopped")
	}
	ended := s.browser()
	ended.attempt = token.New()
	for path, sent := range map[string]any{
		withCode: typed(codes[0]), withPasskey: sign(s.browser().challenge(aloneWithPasskey)), secondPasskey: nil, registerPath: object{"name": "Nobody"},
	} {
		s.charges(path+" after its sign-in has ended", 0, ended.posting(path, sent), http.StatusConflict, "sign_in_stopped")
	}

	s.charges("an unreadable password", 0, s.browser().posting(signInPath, object{"email": person.email, "password": 1}), http.StatusBadRequest, "invalid_body")
	s.charges("a wrong password", 2, s.browser().posting(signInPath, object{"email": person.email, "password": "a wrong password"}), http.StatusUnauthorized, "invalid_credentials", unproved("session.start", "invalid_credentials", person.userID))

	s.charges("a wrong own password", 2, func() answer {
		return person.call(http.MethodPut, "/api/v1/me/password", object{"current_password": "a wrong password", "new_password": nextPassword})
	}, http.StatusUnprocessableEntity, "validation_failed", event{Action: "account.password_change", Result: "refused", Reason: "proof_failed", ActorID: person.userID, TargetType: "route"})
	s.charges("the own password and a short new one", 0, func() answer {
		return person.call(http.MethodPut, "/api/v1/me/password", object{"current_password": rightPassword, "new_password": "short"})
	}, http.StatusUnprocessableEntity, "validation_failed")

	v := s.visitor(s.route(callback), "")
	invite := func(email, name, password string) object {
		return object{"token": v.invitation(email), "name": name, "password": password}
	}
	s.charges("an invitation with a short password", 0, s.browser().posting(invitedPath, invite(unique("invited")+"@example.com", "Invited", "short")), http.StatusUnprocessableEntity, "validation_failed")
	s.charges("an invitation of somebody with an account", 0, s.browser().posting(invitedPath, invite(person.email, "Invited", rightPassword)), http.StatusConflict, "email_taken", unproved("account.create", "email_taken", ""))
	s.charges("a wrong invitation", 1, s.browser().posting(invitedPath, object{"token": "wrong", "name": "Invited", "password": rightPassword}), http.StatusNotFound, "invitation_invalid", unproved("account.create", "invitation_invalid", ""))

	v.invited()
	v.must(http.MethodGet, v.leave(object{"invitation": v.values["held"]}), nil)
	s.charges("an account at a provider without a name", 0, v.posting(registerPath, object{"name": ""}), http.StatusUnprocessableEntity, "validation_failed")
	v.at("register")
}

func TestTheProofOfASetup(t *testing.T) {
	const setupPath = "/api/v1/setup"
	t.Parallel()
	s := bare(t, start(t))
	claim := func(held, password string) object {
		return object{"secret": held, "email": "first@example.com", "name": "First", "password": password}
	}
	unknown := claim(setupSecret, rightPassword)
	unknown["debug"] = true
	large := claim(setupSecret, strings.Repeat("x", 100_000))
	wrong := unproved("instance.set_up", "setup_refused", "")
	unusable := func(when string, answers bool) {
		for name, c := range map[string]struct {
			ask    func() answer
			status int
			code   string
		}{
			"an unknown field":                      {s.browser().posting(setupPath, unknown), http.StatusBadRequest, "invalid_body"},
			"no body":                               {s.browser().posting(setupPath, nil), http.StatusBadRequest, "invalid_body"},
			"another content type":                  {s.browser().posting(setupPath, claim("wrong", rightPassword), "Content-Type: text/plain"), http.StatusUnsupportedMediaType, "json_required"},
			"the right secret and a short password": {s.browser().posting(setupPath, claim(setupSecret, "short")), http.StatusUnprocessableEntity, "validation_failed"},
		} {
			if !answers {
				c.status, c.code = http.StatusConflict, "already_set_up"
			}
			s.charges("a setup with "+name+when, 0, c.ask, c.status, c.code)
		}
		s.charges("a setup that is too large"+when, 0, s.browser().posting(setupPath, large), http.StatusRequestEntityTooLarge, "body_too_large")
	}
	unusable("", true)
	s.charges("a setup with a wrong secret", 1, s.browser().posting(setupPath, claim("wrong", rightPassword)), http.StatusForbidden, "setup_refused", wrong)
	s.charges("a setup with a wrong secret and a short password", 1, s.browser().posting(setupPath, claim("wrong", "short")), http.StatusForbidden, "setup_refused", wrong)
	s.charges("a setup without a secret", 1, s.browser().posting(setupPath, object{}), http.StatusForbidden, "setup_refused", wrong)
	first := s.browser()
	before := s.counted()
	if r := first.claims(first, setupSecret); r.StatusCode != http.StatusOK || s.counted() != before {
		t.Errorf("the right setup secret = %d %s and is counted %d times", r.StatusCode, r.body, s.counted()-before)
	}
	unusable(" after the setup", false)
	s.charges("a wrong secret after the setup", 0, s.browser().posting(setupPath, claim("wrong", rightPassword)), http.StatusConflict, "already_set_up")
}

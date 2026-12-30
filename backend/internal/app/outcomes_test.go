package app_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LunarLabsLLC/Ark/backend/internal/identity/openid/openidtest"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/token"
)

func (v *visitor) invited() (email string) {
	v.t.Helper()
	email = unique("invited") + "@example.com"
	v.values["held"] = v.invitation(email)
	v.idp.SignInAs(openidtest.Claims{"sub": unique("subject"), "email": email, "email_verified": true, "name": "Invited"})
	return email
}

func TestOneEndForEverySignInAtAProvider(t *testing.T) {
	t.Parallel()
	s := populate(t)
	arriving := func() *visitor { return s.visitor(s.route(callback), "") }
	expires := func() { s.run(`UPDATE sign_in_attempts SET expires_at = clock_timestamp()`) }
	begins := func(v *visitor) (id, back string) {
		started := v.must(http.MethodPost, "/api/v1/auth/providers/"+v.values["provider"]+"/start", object{})
		return started.Header.Get("X-Request-Id"), s.idp.Authorize(t, read[struct{ Address string }](t, started).Address).RequestURI()
	}

	for name, nonce := range map[string]string{"a stranger": "", "a provider that fails": "replayed"} {
		v := arriving()
		var begun string
		s.endsAs(name+" after the deadline", "session.start expired", func() {
			id, back := begins(v)
			begun = id
			v.strange()
			s.idp.Tamper(func(claims openidtest.Claims) {
				if expires(); nonce != "" {
					claims["nonce"] = nonce
				}
			})
			r := v.must(http.MethodGet, back, nil)
			s.idp.Tamper(nil)
			s.writes(name+" after the deadline", r)
			v.at("none")
		})
		if ends := s.events(begun); len(ends) != 1 || ends[0] != (event{Action: "session.start", Result: "refused", Reason: "expired", TargetType: "sign_in_provider", TargetID: v.values["provider"]}) {
			t.Errorf("%s after the deadline writes %+v for the start", name, ends)
		}
	}

	v := arriving()
	v.strange()
	s.endsAs("a refusal whose event cannot be written", "session.start expired", func() {
		_, back := begins(v)
		s.auditFails(func() {
			refused(t, "a refusal without an event", v.call(http.MethodGet, back, nil), http.StatusInternalServerError, "internal_error")
		})
		if stage := s.value(`SELECT stage || coalesce(reason, '') FROM sign_in_attempts WHERE provider_id = $1`, v.values["provider"]); stage != "returned" {
			t.Errorf("without an event the sign-in is %s", stage)
		}
	})

	v = arriving()
	s.endsAs("a provider that is turned off while it answers", "session.start provider_failed", func() {
		_, back := begins(v)
		v.connected(s.person(s.home, "viewer"), v.values["provider"])
		v.returns(back, func(v *visitor) {
			v.run(`UPDATE identity_providers SET enabled = false WHERE id = $1`, v.values["provider"])
		})
	})
	v = arriving()
	s.endsAs("a connection that ends while the sign-in waits", "session.start not_connected", func() {
		_, back := begins(v)
		person := s.person(s.home, "viewer")
		v.connected(person, v.values["provider"])
		s.duringALock("users", person.userID, func() answer { return v.must(http.MethodGet, back, nil) }, func(tx pgx.Tx) {
			if _, err := tx.Exec(t.Context(), `DELETE FROM user_identities WHERE user_id = $1`, person.userID); err != nil {
				t.Fatal(err)
			}
		})
		v.at("refused not_connected")
	})
}

func TestARefusalAndACancellationAtOnce(t *testing.T) {
	underEveryIsolation(func(t *testing.T, s *scene) {
		for range 6 {
			v := s.visitor(s.route(callback), "")
			v.strange()
			since := s.value(`SELECT clock_timestamp()::text`)
			back, tab := v.leave(object{}), *v.browser
			s.together(
				func() answer { return v.call(http.MethodGet, back, nil) },
				func() answer { return tab.call(http.MethodDelete, cancelPath, nil) },
			)
			s.run(`UPDATE sign_in_attempts SET expires_at = now()`)
			s.sweeps()
			if ends := s.value(`SELECT string_agg(reason, ' ') FROM audit_events WHERE action = 'session.start' AND created_at >= $1::text::timestamptz`, since); ends != "cancelled" && ends != "not_connected" && ends != "expired" {
				t.Errorf("a refusal and a cancellation at once end a sign-in as %q", ends)
			}
		}
	})(t)
}

func (s *scene) endsOnce(name string, b beginning, ending answer, by *browser, reason string) {
	s.t.Helper()
	s.sweeps()
	s.sweeps()
	began, later := b.begun.Header.Get("X-Request-Id"), ending.Header.Get("X-Request-Id")
	under, address, want := began, b.tab.address, ""
	if reason == "cancelled" {
		under, address = later, by.address
	}
	if reason != "" {
		want = strings.Join(strings.Fields(strings.Join([]string{under, address, b.ends.Action, "refused", reason, b.ends.TargetType, b.ends.TargetID, "unknown"}, " ")), " ")
	}
	if got := s.value(`
		SELECT coalesce(string_agg(concat_ws(' ', request_id, host(ip), action, result, reason, target_type, target_id, actor_type, actor_id, session_id), ', '), '')
		FROM audit_events WHERE request_id IN ($1, $2) AND (reason IS NOT NULL OR details ? 'step')`, began, later); got != want {
		s.t.Errorf("%s ends as %q, want %q", name, got, want)
	}
	if left := s.value(`SELECT count(*)::text FROM sign_in_attempts WHERE request_id = $1`, began); left != "0" {
		s.t.Errorf("%s is still there", name)
	}
}

func TestTheDeadlineOfASignIn(t *testing.T) {
	const (
		shortly     = 4 * time.Second
		itsOwn      = `UPDATE sign_in_attempts SET expires_at = clock_timestamp() + $2::interval WHERE token_hash = $1`
		theSessions = `UPDATE sessions SET expires_at = clock_timestamp() + $2::interval WHERE id = (SELECT session_id FROM sign_in_attempts WHERE token_hash = $1)`
	)
	type ending func(s *scene, b beginning, by *browser) func() answer
	calls := func(method, path string, body any) ending {
		return func(_ *scene, _ beginning, by *browser) func() answer {
			return func() answer { return by.call(method, path, body) }
		}
	}
	elsewhere := func(end ending) ending {
		return func(s *scene, b beginning, by *browser) func() answer {
			by.session, by.attempt = "", ""
			if by.userID == "" {
				by.userID = b.ends.TargetID
			}
			by.signedIn()
			return end(s, b, by)
		}
	}
	provider := func(method string, body any) ending {
		return func(s *scene, b beginning, _ *browser) func() answer {
			return func() answer {
				return s.operator.call(method, "/api/v1/admin/sign-in-providers/"+b.ends.TargetID, body)
			}
		}
	}
	cancels := calls(http.MethodDelete, cancelPath, nil)
	for name, c := range map[string]struct {
		kind, deadline string
		end            ending
		early          string
	}{
		"a passkey that is cancelled":                             {"a passkey", itsOwn, cancels, "cancelled"},
		"a second step that is cancelled":                         {"a second step", itsOwn, cancels, "cancelled"},
		"a provider that is cancelled":                            {"a provider", itsOwn, cancels, "cancelled"},
		"a registration that is cancelled":                        {"a registration", itsOwn, cancels, "cancelled"},
		"a connection that is cancelled":                          {"a connection", itsOwn, cancels, "cancelled"},
		"a connection of an ended session that is cancelled":      {"a connection", theSessions, cancels, "cancelled"},
		"a second step and a new password":                        {"a second step", itsOwn, elsewhere(calls(http.MethodPut, "/api/v1/me/password", object{"current_password": rightPassword, "new_password": nextPassword})), ""},
		"a provider with a new client":                            {"a provider", itsOwn, provider(http.MethodPatch, object{"client_id": "another"}), ""},
		"a registration at a provider that is turned off":         {"a registration", itsOwn, provider(http.MethodPatch, object{"enabled": false}), ""},
		"a provider that is deleted":                              {"a provider", itsOwn, provider(http.MethodDelete, nil), ""},
		"a connection and signing out":                            {"a connection", itsOwn, calls(http.MethodPost, "/api/v1/auth/sign-out", nil), ""},
		"a connection of an ended session and the other sessions": {"a connection", theSessions, elsewhere(calls(http.MethodDelete, "/api/v1/me/sessions", nil)), ""},
		"a connection and the provider of its session": {"a connection", itsOwn, func(s *scene, _ beginning, by *browser) func() answer {
			other := s.provider()
			s.run(`UPDATE sessions SET provider_id = $1 WHERE token_hash = $2`, other, token.Hash(by.session))
			return func() answer {
				return s.operator.call(http.MethodPatch, "/api/v1/admin/sign-in-providers/"+other, object{"enabled": false})
			}
		}, ""},
		"a connection and a new sign-in in the same browser": {"a connection", itsOwn, func(_ *scene, _ beginning, by *browser) func() answer {
			return by.signsIn
		}, ""},
		"a connection and a sign-in at the provider in the same browser": {"a connection", itsOwn, func(s *scene, b beginning, by *browser) func() answer {
			v := &visitor{browser: by, values: map[string]string{"provider": b.ends.TargetID}}
			v.connected(by, b.ends.TargetID)
			back := v.leave(object{})
			return func() answer { return by.call(http.MethodGet, back, nil) }
		}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := populate(t)
			ends := func(when, reason string, during func(attempt []byte, end func() answer) answer) {
				t.Helper()
				b := s.beginnings()[c.kind]
				tab := *b.tab
				tab.address = s.browser().address
				r := during(token.Hash(b.tab.attempt), c.end(s, b, &tab))
				if r.StatusCode >= http.StatusBadRequest {
					t.Errorf("%s %s = %d %s", name, when, r.StatusCode, r.body)
				}
				s.endsOnce(name+" "+when, b, r, &tab, reason)
			}
			ends("in time", c.early, func(_ []byte, end func() answer) answer { return end() })
			ends("after the deadline", "expired", func(attempt []byte, end func() answer) answer {
				s.run(c.deadline, attempt, time.Duration(0))
				return end()
			})
			ends("waiting across the deadline", "expired", func(attempt []byte, end func() answer) answer {
				s.run(c.deadline, attempt, shortly)
				r, _ := s.whileHeld(`SELECT 1 FROM sign_in_attempts WHERE token_hash = $1 FOR UPDATE`, attempt, end, func(tx pgx.Tx) {
					var live bool
					if err := tx.QueryRow(t.Context(), `
						SELECT least(a.expires_at, s.expires_at) > clock_timestamp() FROM sign_in_attempts a LEFT JOIN sessions s ON s.id = a.session_id
						WHERE a.token_hash = $1`, attempt).Scan(&live); err != nil || !live {
						t.Fatalf("%s does not wait before the deadline: %v", name, err)
					}
					if _, err := tx.Exec(t.Context(), `SELECT pg_sleep($1)`, shortly.Seconds()); err != nil {
						t.Fatal(err)
					}
				})
				return r
			})
		})
	}
}

func TestAResultThatWaitsAcrossTheDeadline(t *testing.T) {
	const shortly = 4 * time.Second
	hash := func(b *browser) []byte { return token.Hash(b.attempt) }
	for name, prepare := range map[string]func(v *visitor){
		"a stranger":        func(v *visitor) { v.strange() },
		"an invited person": func(v *visitor) { v.invited() },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := populate(t)
			v := s.visitor(s.route(callback), "")
			prepare(v)
			s.endsAs(name, "session.start expired", func() {
				invitation := object{}
				if held := v.values["held"]; held != "" {
					invitation["invitation"] = held
				}
				back, attempt := v.leave(invitation), hash(v.browser)
				s.run(`UPDATE sign_in_attempts SET expires_at = clock_timestamp() + $2::interval WHERE token_hash = $1`, attempt, shortly)
				released := make(chan error, 1)
				v.returns(back, func(*visitor) {
					tx, err := s.owner.Begin(t.Context())
					if err != nil {
						t.Error(err)
						return
					}
					if _, err := tx.Exec(t.Context(), `SELECT 1 FROM sign_in_attempts WHERE token_hash = $1 FOR UPDATE`, attempt); err != nil {
						t.Error(err)
					}
					go func() {
						_, err := tx.Exec(t.Context(), `SELECT pg_sleep($1)`, shortly.Seconds())
						released <- errors.Join(err, tx.Commit(t.Context()))
					}()
				})
				if err := <-released; err != nil {
					t.Error(err)
				}
				v.at("none")
			})
		})
	}

	t.Run("a sign-in in a browser whose session ends", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		person, v := s.person(s.home, "viewer"), s.visitor(s.route(callback), "")
		v.connected(person, v.values["provider"])
		v.userID = person.userID
		v.signedIn()
		s.endsAs("a sign-in in a browser whose session ends", "session.start expired", func() {
			back := v.leave(object{})
			s.run(`UPDATE sessions SET expires_at = clock_timestamp() + $2::interval WHERE token_hash = $1`, token.Hash(v.session), shortly)
			s.duringALock("users", person.userID, func() answer { return v.must(http.MethodGet, back, nil) }, func(tx pgx.Tx) {
				if _, err := tx.Exec(t.Context(), `SELECT pg_sleep($1)`, shortly.Seconds()); err != nil {
					t.Fatal(err)
				}
			})
			if v.hasSession() {
				t.Error("it signs in")
			}
		})
	})

	t.Run("a wrong passkey", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		person, tab := s.person(s.home, "viewer"), s.browser()
		device := person.addsPasskey()
		s.endsAs("a wrong passkey", "session.start expired", func() {
			options := tab.challenge(aloneWithPasskey)
			s.run(`UPDATE sign_in_attempts SET expires_at = clock_timestamp() + $2::interval WHERE token_hash = $1`, hash(tab), shortly)
			device.Forged = true
			r, _ := s.duringALock("users", person.userID, func() answer { return tab.signs(device, options) }, func(tx pgx.Tx) {
				if _, err := tx.Exec(t.Context(), `SELECT pg_sleep($1)`, shortly.Seconds()); err != nil {
					t.Fatal(err)
				}
			})
			refused(t, "a wrong passkey", r, http.StatusConflict, "sign_in_stopped")
		})
	})
}

func TestWhatEndsASignIn(t *testing.T) {
	const registerPath = "/api/v1/auth/attempt/register"
	t.Parallel()
	s := populate(t)
	person := s.person(s.home, "viewer")
	codes := person.addApp()
	device := person.addsPasskey()
	forged := func(b *browser, options json.RawMessage) answer {
		device.Forged = true
		defer func() { device.Forged = false }()
		return b.signs(device, options)
	}

	s.endsAs("a wrong passkey alone", "session.start passkey_refused", func() {
		tab := s.browser()
		options := tab.challenge(aloneWithPasskey)
		refused(t, "a wrong passkey alone", forged(tab, options), http.StatusUnauthorized, "passkey_refused")
		s.charges("the right passkey after it", 0, func() answer { return tab.signs(device, options) }, http.StatusConflict, "sign_in_stopped")
	})
	s.endsAs("a wrong passkey alone whose event cannot be written", "session.start expired", func() {
		tab := s.browser()
		options := tab.challenge(aloneWithPasskey)
		s.auditFails(func() {
			refused(t, "a wrong passkey without an event", forged(tab, options), http.StatusInternalServerError, "internal_error")
		})
	})

	wrongTwice := func(tab *browser) {
		refused(t, "a wrong passkey as the second step", forged(tab, tab.challenge(secondPasskey)), http.StatusUnauthorized, "passkey_refused")
		refused(t, "a wrong code", tab.call(http.MethodPost, withCode, object{"method": "recovery_code", "code": "wrong"}), http.StatusUnauthorized, "invalid_code")
		tab.at("second_step")
	}
	s.endsAs("two wrong second steps and nothing more", "session.start passkey_refused, session.start invalid_code, session.start expired", func() {
		wrongTwice(person.afterPassword())
	})
	s.endsAs("two wrong second steps and a right one", "session.start passkey_refused, session.start invalid_code, session.start done", func() {
		tab := person.afterPassword()
		wrongTwice(tab)
		tab.must(http.MethodPost, withCode, object{"method": "recovery_code", "code": codes[0]})
	})

	for reason, spoil := range map[string]func(email string){
		"email_taken": func(email string) {
			s.run(`INSERT INTO users (email, name) VALUES ($1, 'Somebody else')`, email)
		},
		"invitation_invalid": func(email string) { s.run(`DELETE FROM invitations WHERE email = $1`, email) },
	} {
		status := map[string]int{"email_taken": http.StatusConflict, "invitation_invalid": http.StatusNotFound}[reason]
		registering := func() *visitor {
			v := s.visitor(s.route(callback), "")
			email := v.invited()
			v.must(http.MethodGet, v.leave(object{"invitation": v.values["held"]}), nil)
			v.at("register")
			spoil(email)
			return v
		}
		s.endsAs("a new account with "+reason, "account.create "+reason, func() {
			v := registering()
			s.charges("a new account with "+reason, 0, v.posting(registerPath, object{"name": "Invited"}), status, reason, unproved("account.create", reason, ""))
			v.at("none")
			s.charges("the same once more", 0, v.posting(registerPath, object{"name": "Invited"}), http.StatusConflict, "sign_in_stopped")
		})
		s.endsAs("a new account with "+reason+" and no event", "session.start expired", func() {
			v := registering()
			s.auditFails(func() {
				refused(t, "a refusal without an event", v.call(http.MethodPost, registerPath, object{"name": "Invited"}), http.StatusInternalServerError, "internal_error")
			})
			v.at("register")
		})
	}
	if strings.Contains(s.value(`SELECT coalesce(string_agg(DISTINCT reason, ' '), '') FROM audit_events`), "sign_in_stopped") {
		t.Error("a step after the end of a sign-in is an event")
	}
}

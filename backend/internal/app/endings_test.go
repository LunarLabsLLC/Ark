package app_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LunarLabsLLC/Ark/backend/internal/app"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/token"
)

const (
	cancelPath = "/api/v1/auth/attempt"
	cancels    = "DELETE " + cancelPath
)

func (s *scene) sweeps() {
	s.t.Helper()
	if err := s.app.Sweep(s.t.Context()); err != nil {
		s.t.Fatal(err)
	}
}

func (s *scene) writes(name string, r answer, want ...event) {
	s.t.Helper()
	got := s.events(r.Header.Get("X-Request-Id"))
	if len(got) != len(want) {
		s.t.Errorf("%s = %d and writes %+v, want %d events", name, r.StatusCode, got, len(want))
		return
	}
	for i, one := range got {
		if one != want[i] {
			s.t.Errorf("%s writes the event %+v, want %+v", name, one, want[i])
		}
	}
}

func (s *scene) endsAs(name, want string, act func()) {
	s.t.Helper()
	since := s.value(`SELECT clock_timestamp()::text`)
	act()
	s.run(`UPDATE sign_in_attempts SET expires_at = now()`)
	s.sweeps()
	s.sweeps()
	if got := s.value(`
		SELECT coalesce(string_agg(action || ' ' || coalesce(reason, result), ', ' ORDER BY created_at), '') FROM audit_events
		WHERE created_at >= $1::text::timestamptz AND action IN ('session.start', 'account.provider_connect', 'account.create')`, since); got != want {
		s.t.Errorf("%s ends as %q, want %q", name, got, want)
	}
}

type beginning struct {
	begun answer
	tab   *browser
	ends  event
}

func (s *scene) beginnings() map[string]beginning {
	s.t.Helper()
	found := map[string]beginning{}
	begin := func(name string, tab *browser, path string, body any, ends event) {
		s.t.Helper()
		found[name] = beginning{tab.must(http.MethodPost, path, body), tab, ends}
	}
	begin("a passkey", s.browser(), aloneWithPasskey, nil, event{Action: "session.start", TargetType: "account"})

	person := s.person(s.home, "viewer")
	person.addApp()
	tab := s.browser()
	begin("a second step", tab, signInPath, object{"email": person.email, "password": rightPassword}, event{Action: "session.start", TargetType: "account", TargetID: person.userID})

	provider := s.provider()
	begin("a provider", s.browser(), "/api/v1/auth/providers/"+provider+"/start", object{}, event{Action: "session.start", TargetType: "sign_in_provider", TargetID: provider})

	connecting := s.person(s.home, "viewer")
	begin("a connection", connecting, "/api/v1/me/providers/"+provider+"/connect", nil, event{Action: "account.provider_connect", TargetType: "sign_in_provider", TargetID: provider})

	v := s.visitor(s.route(callback), "")
	v.invited()
	begin("a registration", v.browser, "/api/v1/auth/providers/"+v.values["provider"]+"/start", object{"invitation": v.values["held"]},
		event{Action: "session.start", TargetType: "sign_in_provider", TargetID: v.values["provider"]})
	v.must(http.MethodGet, s.idp.Authorize(s.t, read[struct{ Address string }](s.t, found["a registration"].begun).Address).RequestURI(), nil)
	v.at("register")
	return found
}

func (s *scene) finished() *visitor {
	s.t.Helper()
	v := s.visitor(s.route(callback), "")
	v.strange()
	v.must(http.MethodGet, v.leave(object{}), nil)
	v.at("refused not_connected")
	return v
}

func TestEveryBeginningHasAnEnd(t *testing.T) {
	refusedBecause := func(e event, reason string) event {
		e.Result, e.Reason = "refused", reason
		return e
	}
	count := func(s *scene) string {
		return s.value(`SELECT count(*)::text FROM audit_events WHERE reason IN ('cancelled', 'expired')`)
	}

	t.Run("by the person", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		for name, b := range s.beginnings() {
			tab := *b.tab
			s.auditFails(func() {
				s.unchanged(name, func() {
					refused(t, name+" cancelled without an event", b.tab.call(http.MethodDelete, cancelPath, nil), http.StatusInternalServerError, "internal_error")
				})
			})
			s.writes(name+" cancelled", b.tab.must(http.MethodDelete, cancelPath, nil), refusedBecause(b.ends, "cancelled"))
			s.writes(name+" cancelled again in another tab", tab.must(http.MethodDelete, cancelPath, nil))
		}
		s.writes("a sign-in that the provider has ended", s.finished().must(http.MethodDelete, cancelPath, nil))
		if left := s.value(`SELECT count(*)::text FROM sign_in_attempts`); left != "0" {
			t.Errorf("%s attempts are left", left)
		}
		s.sweeps()
		if written := count(s); written != "5" {
			t.Errorf("%s ends are written for 5 beginnings", written)
		}
	})

	t.Run("by the clock", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		begun := s.beginnings()
		s.finished()
		s.sweeps()
		if written := count(s); written != "0" {
			t.Errorf("%s ends are written before anything has expired", written)
		}
		s.run(`UPDATE sessions SET expires_at = now() WHERE id IN (SELECT session_id FROM sign_in_attempts WHERE connecting)`)
		s.unchanged("an expired session with a sign-in that somebody uses", func() {
			tx, err := s.owner.Begin(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(t.Context()) }()
			if _, err := tx.Exec(t.Context(), `SELECT 1 FROM sign_in_attempts WHERE connecting FOR UPDATE`); err != nil {
				t.Fatal(err)
			}
			soon, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			if err := s.app.Sweep(soon); err != nil {
				t.Errorf("what has expired waits for a sign-in that somebody uses: %v", err)
			}
		})
		s.run(`UPDATE sign_in_attempts SET expires_at = now() WHERE NOT connecting`)
		s.auditFails(func() {
			s.unchanged("expiry without an event", func() {
				if err := s.app.Sweep(t.Context()); err == nil {
					t.Error("what has expired ends without an event")
				}
			})
		})
		s.sweeps()
		s.sweeps()
		for name, b := range begun {
			id := b.begun.Header.Get("X-Request-Id")
			var ends []event
			for _, one := range s.events(id) {
				if one.Reason != "" {
					ends = append(ends, one)
				}
			}
			if want := refusedBecause(b.ends, "expired"); len(ends) != 1 || ends[0] != want {
				t.Errorf("%s that expires writes %+v, want %+v", name, ends, want)
			}
			if at := s.value(`SELECT host(ip) FROM audit_events WHERE request_id = $1 AND reason = 'expired'`, id); at != b.tab.address {
				t.Errorf("%s that expires names the address %s, want %s", name, at, b.tab.address)
			}
		}
		if written, left := count(s), s.value(`SELECT (SELECT count(*) FROM sign_in_attempts)::text || ' ' || (SELECT count(*) FROM sessions WHERE expires_at <= now())`); written != "5" || left != "0 0" {
			t.Errorf("%s ends are written for 5 beginnings, %s attempts and expired sessions are left", written, left)
		}
	})

	t.Run("while the server runs", func(t *testing.T) {
		t.Parallel()
		cfg, logs := configure(t, migrated(t).application.String()), &syncBuffer{}
		pool := connect(t, cfg.DatabaseURL.Reveal())
		a, err := app.Build(t.Context(), cfg, pool, nowhere(), jsonLog(logs), "")
		if err != nil {
			t.Fatal(err)
		}
		a.SweepEvery(20 * time.Millisecond)
		serve(t, logs, a.Serve)
		for round := range 3 {
			if _, err := pool.Exec(t.Context(), `INSERT INTO sign_in_attempts (token_hash, stage, request_id, expires_at) VALUES ($1, 'passkey', $2, now())`,
				token.Hash(token.New()), unique("request")); err != nil {
				t.Fatal(err)
			}
			for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(5 * time.Millisecond) {
				var written int
				if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM audit_events WHERE reason = 'expired'`).Scan(&written); err != nil {
					t.Fatal(err)
				}
				if written == round+1 {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("%d ends are written after %d expired", written, round+1)
				}
			}
		}
	})
}

func TestTheEarlierSessionOfABrowserEndsWithTheNextSignIn(t *testing.T) {
	underEveryIsolation(func(t *testing.T, s *scene) {
		for _, twoStep := range []bool{false, true} {
			person := s.person(s.home, "viewer")
			var codes []string
			if twoStep {
				codes = person.addApp()
			}
			v := s.visitorIn(s.home, s.route(callback), person)
			v.connected(person, v.values["provider"])
			earlier, tab := person.sessionID(), *person
			is := func(when, want string) {
				t.Helper()
				if left := s.value(`SELECT count(*)::text FROM sessions WHERE id = $1`, earlier); left != want {
					t.Errorf("%s: %s earlier sessions are left, want %s", when, left, want)
				}
			}
			signedIn := event{Action: "session.start", Result: "done", ActorID: person.userID, TargetType: "account", TargetID: person.userID}
			finish := func() answer { return v.call(http.MethodGet, v.leave(object{}), nil) }
			if twoStep {
				s.writes("the return before a second step", finish())
				is("before the second step", "1")
				if !tab.hasSession() {
					t.Error("the return before a second step signs the browser out")
				}
				finish = func() answer {
					return v.call(http.MethodPost, withCode, object{"method": "recovery_code", "code": codes[0]})
				}
			}
			s.auditFails(func() {
				refused(t, "a sign-in without an event", finish(), http.StatusInternalServerError, "internal_error")
			})
			is("after a sign-in without an event", "1")
			s.writes("the sign-in", finish(), signedIn)
			is("after the sign-in", "0")
			if !v.hasSession() || tab.hasSession() {
				t.Error("the browser does not have the new session alone")
			}
		}
	})(t)
}

func TestALateSignInIsStoredWhileItsSessionEnds(t *testing.T) {
	underEveryIsolation(func(t *testing.T, s *scene) {
		for name, end := range map[string]func(b *browser, provider string) answer{
			"signing out": func(b *browser, _ string) answer { return b.call(http.MethodPost, "/api/v1/auth/sign-out", nil) },
			"ending it elsewhere": func(b *browser, _ string) answer {
				id := b.sessionID()
				b.signedIn()
				return b.call(http.MethodDelete, "/api/v1/me/sessions/"+id, nil)
			},
			"ending the others": func(b *browser, _ string) answer {
				b.signedIn()
				return b.call(http.MethodDelete, "/api/v1/me/sessions", nil)
			},
			"a sign-in in the same browser": func(b *browser, _ string) answer { return b.signsIn() },
			"turning its provider off": func(b *browser, provider string) answer {
				b.run(`UPDATE sessions SET provider_id = $1 WHERE id = $2`, provider, b.sessionID())
				return b.operator.call(http.MethodPatch, "/api/v1/admin/sign-in-providers/"+provider, object{"enabled": false})
			},
		} {
			person, own, asked, id := s.person(s.home, "viewer"), s.provider(), s.provider(), unique("request")
			session := person.sessionID()
			got, _ := s.whileHeld(`
				INSERT INTO sign_in_attempts (token_hash, stage, provider_id, session_id, request_id, expires_at)
				SELECT decode(md5($1::text) || md5($1::text), 'hex'), 'provider', p.id, s.id, r.id, clock_timestamp()
				FROM (SELECT split_part($1::text, ' ', 1)::uuid AS id) s, (SELECT split_part($1::text, ' ', 2)::uuid AS id) p, (SELECT split_part($1::text, ' ', 3) AS id) r`,
				session+" "+asked+" "+id, func() answer { return end(person, own) }, func(pgx.Tx) {})
			if got.StatusCode >= http.StatusBadRequest {
				t.Errorf("%s = %d %s", name, got.StatusCode, got.body)
			}
			if left := s.value(`SELECT count(*)::text FROM sessions WHERE id = $1`, session); left != "0" {
				t.Errorf("%s leaves the session", name)
			}
			s.sweeps()
			want := event{Action: "session.start", Result: "refused", Reason: "expired", TargetType: "sign_in_provider", TargetID: asked}
			if ends := s.events(id); len(ends) != 1 || ends[0] != want {
				t.Errorf("%s ends a late sign-in with %+v, want %+v", name, ends, want)
			}
		}
	})(t)
}

func TestWhatIsNotAnEvent(t *testing.T) {
	t.Parallel()
	s := populate(t)
	wrongCode := object{"method": "authenticator_app", "code": "000000"}
	invalid := func(person *browser) event {
		return event{Action: "session.start", Result: "refused", Reason: "invalid_code", TargetType: "account", TargetID: person.userID}
	}

	r := s.browser().call(http.MethodPost, signInPath, object{"email": "nobody@example.com", "password": rightPassword})
	refused(t, "a wrong password without a session", r, http.StatusUnauthorized, "invalid_credentials")
	s.writes("a wrong password without a session", r, event{Action: "session.start", Result: "refused", Reason: "invalid_credentials", TargetType: "account"})

	early := s.person(s.home, "viewer")
	early.addApp()
	tab := early.afterPassword()
	s.writes("a wrong code", tab.call(http.MethodPost, withCode, wrongCode), invalid(early))
	s.guessedToday("code account "+early.userID, 100)
	r = tab.call(http.MethodPost, withCode, wrongCode)
	refused(t, "a code after the guesses of a day", r, http.StatusTooManyRequests, "rate_limited")
	s.writes("a code after the guesses of a day", r)

	blocked := s.person(s.home, "viewer")
	blocked.addApp()
	tab = blocked.afterPassword()
	s.writes("a wrong code before the pause", tab.call(http.MethodPost, withCode, wrongCode), invalid(blocked))
	s.run(`UPDATE authenticator_apps SET blocked_until = now() + interval '1 minute' WHERE user_id = $1`, blocked.userID)
	r = tab.call(http.MethodPost, withCode, wrongCode)
	refused(t, "a code while the app is paused", r, http.StatusTooManyRequests, "rate_limited")
	s.writes("a code while the app is paused", r)

	s.guessedToday("password account "+blocked.email, 100)
	r = s.browser().call(http.MethodPost, signInPath, object{"email": blocked.email, "password": "a wrong password"})
	refused(t, "a password after the guesses of a day", r, http.StatusTooManyRequests, "rate_limited")
	s.writes("a password after the guesses of a day", r)

	busy := s.person(s.home, "viewer")
	s.guessedToday("confirmation account "+busy.sessionID(), 100)
	r = busy.call(http.MethodPut, "/api/v1/me/password", object{"current_password": "a wrong password", "new_password": nextPassword})
	refused(t, "the own password after the guesses of a day", r, http.StatusTooManyRequests, "rate_limited")
	s.writes("the own password after the guesses of a day", r)

	for name, caller := range map[string]*browser{"nobody": s.browser(), "an ended session": {scene: s, peer: "127.0.0.1", address: "203.0.113.9", session: token.New()}, "an unknown key": {scene: s, peer: "127.0.0.1", address: "203.0.113.9", key: "ark_unknown_key"}} {
		r := caller.call(http.MethodPatch, "/api/v1/me", object{"name": "Nobody"})
		refused(t, "a change by "+name, r, http.StatusUnauthorized, "unauthenticated")
		s.writes("a change by "+name, r)
	}

	device := s.person(s.home, "viewer").addsPasskey()
	options := s.browser().challenge(aloneWithPasskey)
	device.Count++
	for path, body := range map[string]object{
		"/api/v1/auth/attempt/register": {"name": "Nobody"}, withCode: wrongCode, withPasskey: {"credential": device.Sign(options)}, secondPasskey: nil,
	} {
		ended := s.browser()
		ended.attempt = token.New()
		var sent any
		if body != nil {
			sent = body
		}
		r := ended.call(http.MethodPost, path, sent)
		refused(t, path+" after its sign-in has ended", r, http.StatusConflict, "sign_in_stopped")
		s.writes(path+" after its sign-in has ended", r)
	}
}

func TestAProviderThatChangesBeforeTheSignInLeaves(t *testing.T) {
	for name, c := range map[string]struct {
		change object
		status int
		code   string
	}{
		"nothing":           {nil, http.StatusOK, ""},
		"its name":          {object{"name": "Another"}, http.StatusOK, ""},
		"its client ID":     {object{"client_id": "another"}, http.StatusConflict, "sign_in_stopped"},
		"its client secret": {object{"client_secret": "another"}, http.StatusConflict, "sign_in_stopped"},
		"it is turned off":  {object{"enabled": false}, http.StatusNotFound, "not_found"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := populate(t)
			for _, pattern := range []string{"POST /api/v1/auth/providers/{provider}/start", "POST /api/v1/me/providers/{provider}/connect"} {
				route := s.route(pattern)
				ready := s.visitor(route, "viewer").ready(route)
				read := 0
				s.idp.BeforeDiscovery(func() {
					if read++; read == 1 && c.change != nil {
						s.operator.must(http.MethodPatch, "/api/v1/admin/sign-in-providers/"+ready.values["provider"], c.change)
					}
				})
				r := ready.perform()
				s.idp.BeforeDiscovery(nil)
				if c.code == "" && r.StatusCode != c.status || c.code != "" && (r.StatusCode != c.status || !strings.Contains(r.body, c.code)) || read != 1 {
					t.Errorf("%s = %d %s after %d readings, want %d %s", pattern, r.StatusCode, r.body, read, c.status, c.code)
				}
				if begun := s.value(`SELECT count(*)::text FROM sign_in_attempts WHERE provider_id = $1`, ready.values["provider"]); (begun == "1") != (c.code == "") {
					t.Errorf("%s: %s sign-ins have begun", pattern, begun)
				}
			}
		})
	}
}

package app_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/router"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/config"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
)

func whatIsSaid(t *testing.T, r answer) string {
	t.Helper()
	said := read[object](t, r)
	delete(said, "request_id")
	headers := r.Header.Clone()
	headers.Del("X-Request-Id")
	return fmt.Sprint(r.StatusCode, said, headers)
}

func (s *scene) claims(b *browser, held any) answer {
	s.t.Helper()
	return b.call(http.MethodPost, "/api/v1/setup", object{"secret": held, "email": unique("first") + "@example.com", "name": "First", "password": rightPassword})
}

func (in *instance) administrators() string {
	in.t.Helper()
	return in.value(`SELECT count(*) || ' accounts, ' || count(*) FILTER (WHERE instance_admin) || ' administrators' FROM users`)
}

func TestA2Setup(t *testing.T) {
	t.Run("setup-needs-proof", func(t *testing.T) {
		t.Parallel()
		db := migrated(t)
		cfg := configure(t, db.application.String())
		without := cfg
		without.SetupSecret = secret.Secret{}
		none := bare(t, launch(t, db, without, nowhere()))
		first := bare(t, launch(t, db, cfg, nowhere()))
		none.unchanged("a claim without the setup secret", func() {
			same := map[string]string{}
			open := func(name string, r answer) {
				refused(t, name, r, http.StatusForbidden, "setup_refused")
				same[whatIsSaid(t, r)] = name
			}
			for name, held := range map[string]any{
				"nothing": "", "no value": nil, "the right one at a server that has none": setupSecret, "a wrong one": setupSecret + "x", "a part": setupSecret[:32],
				"another case": strings.ToUpper(setupSecret), "a space": " ",
			} {
				for _, at := range []*scene{none, first} {
					if at == none || held != setupSecret {
						open(name, at.claims(at.browser(), held))
					}
				}
			}
			for _, at := range []*scene{none, first} {
				open("no field", at.browser().call(http.MethodPost, "/api/v1/setup", object{"email": "first@example.com", "name": "First", "password": rightPassword}))
				open("no field and nothing else", at.browser().call(http.MethodPost, "/api/v1/setup", object{}))
				open("a wrong one and a wrong address", at.browser().call(http.MethodPost, "/api/v1/setup", object{"secret": "wrong", "email": "x", "name": "", "password": "x"}))
			}
			if len(same) != 1 {
				t.Errorf("the refusals tell the causes apart: %v", same)
			}
		})
		administrator := first.browser()
		if r := first.claims(administrator, setupSecret); r.StatusCode != http.StatusOK || !administrator.hasSession() {
			t.Fatalf("the right setup secret = %d %s", r.StatusCode, r.body)
		}
		administrator.must(http.MethodGet, "/api/v1/admin/system", nil)
		restarted := bare(t, launch(t, db, cfg, nowhere()))
		other := cfg
		other.SetupSecret = secret.New("another-setup-secret-of-the-operator")
		changed := bare(t, launch(t, db, other, nowhere()))
		first.unchanged("a second claim", func() {
			same := map[string]string{}
			closed := func(name string, r answer) {
				refused(t, name, r, http.StatusConflict, "already_set_up")
				same[whatIsSaid(t, r)] = name
			}
			for name, try := range map[string]struct {
				at   *scene
				held any
			}{
				"nothing": {first, ""}, "no value": {first, nil}, "the used one": {first, setupSecret}, "the used one after a restart": {restarted, setupSecret},
				"another one after a restart": {changed, "another-setup-secret-of-the-operator"}, "a wrong one": {first, "wrong"}, "the used one at a server that has none": {none, setupSecret},
			} {
				closed(name, try.at.claims(try.at.browser(), try.held))
			}
			for _, body := range []string{"", "{}", "null", "[]", `{"secret":1}`, `{"debug":true}`, `{"secret":"`, `{"secret":"` + setupSecret + `","email":"x","name":"","password":"x"}`} {
				b := first.browser()
				closed(body, b.send(first.app.API, http.MethodPost, "/api/v1/setup", strings.NewReader(body)))
				closed(body+" as text", b.send(first.app.API, http.MethodPost, "/api/v1/setup", strings.NewReader(body), "Content-Type: text/plain"))
			}
			if len(same) != 1 {
				t.Errorf("the refusals tell the causes apart: %v", same)
			}
		})
		if got := first.administrators(); got != "1 accounts, 1 administrators" {
			t.Error(got)
		}
		if config := read[struct {
			Open bool `json:"setup_open"`
		}](t, restarted.browser().must(http.MethodGet, "/api/v1/auth/config", nil)); config.Open {
			t.Error("the setup is open again")
		}
	})

	t.Run("setup-two-at-once", func(t *testing.T) {
		for _, isolation := range isolations {
			t.Run(isolation, func(t *testing.T) {
				t.Parallel()
				claimedTogether(t, isolation)
			})
		}
	})

	t.Run("setup-nothing-in-log", func(t *testing.T) {
		t.Parallel()
		for name, held := range map[string]string{"with": setupSecret, "without": ""} {
			db := migrated(t)
			cfg := configure(t, db.application.String())
			cfg.SetupSecret = secret.New(held)
			s := bare(t, launch(t, db, cfg, nowhere()))
			refused(t, name, s.claims(s.browser(), "marked-wrong-setup-secret"), http.StatusForbidden, "setup_refused")
			for word := range logged(t, s.logs) {
				refused(t, "a word of the log as the setup secret", s.claims(s.browser(), word), http.StatusForbidden, "setup_refused")
				if r := s.browser().call(http.MethodGet, "/api/v1/me", nil, "Cookie: __Host-ark_session="+word); r.StatusCode != http.StatusUnauthorized {
					t.Errorf("a word of the log as a cookie = %d", r.StatusCode)
				}
			}
			claimed := s.browser()
			if r := s.claims(claimed, setupSecret); (r.StatusCode == http.StatusOK) != (held != "") {
				t.Errorf("%s a setup secret: the right one = %d", name, r.StatusCode)
			}
			s.stop()
			secrets := marks{"setup secret": setupSecret, "wrong secret": "marked-wrong-setup-secret", "password": rightPassword, "sealing key": sealingKey}
			if claimed.session != "" {
				secrets["session"] = claimed.session
			}
			secrets.searchLog(t, s.logs)
		}
	})

	t.Run("https-before-secrets", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		for _, route := range s.app.API.Routes() {
			if route.Access == router.Everyone {
				continue
			}
			ready := s.visitor(route, authz.RoleOwner).ready(route)
			s.unencrypted(route.Pattern(), ready.browser, func(headers ...string) answer { return ready.perform(headers...) })
			if route.Access == router.Member && !route.Changes() {
				program := s.browser()
				_, program.key = s.apiKey(ready.userID, s.home, authz.Scopes)
				s.unencrypted(route.Pattern()+" with a key", program, func(headers ...string) answer {
					return program.call(route.Method, ready.at, nil, headers...)
				})
			}
		}
		for _, path := range []string{"/", "/healthz", "/nothing"} {
			person := s.person(s.home, "viewer")
			s.unencrypted(path+" with a cookie", person, func(headers ...string) answer { return person.call(http.MethodGet, path, nil, headers...) })
		}
		env := environment(t, "unused")
		for _, address := range []string{"http://ark.test", "ark.test", ""} {
			env["ARK_PUBLIC_URL"] = address
			if _, err := config.Load(func(name string) (string, bool) { v, ok := env[name]; return v, ok }); err == nil || !strings.Contains(err.Error(), "ARK_PUBLIC_URL") {
				t.Errorf("the server starts with the public address %q: %v", address, err)
			}
		}
	})
}

func (s *scene) lastUse() string {
	s.t.Helper()
	return s.value(`SELECT coalesce(string_agg(id || ' ' || coalesce(used::text, 'never'), ', ' ORDER BY id), '') FROM (SELECT id, last_seen_at AS used FROM sessions UNION ALL SELECT id, last_used_at FROM api_keys) every`)
}

func (s *scene) unencrypted(name string, b *browser, ask func(headers ...string) answer) {
	s.t.Helper()
	s.run(`UPDATE sessions SET last_seen_at = now() - interval '1 hour'`)
	s.run(`UPDATE api_keys SET last_used_at = now() - interval '1 hour'`)
	before := s.lastUse()
	defer func() {
		if s.lastUse() != before {
			s.t.Errorf("%s: a secret that came without encryption was used", name)
		}
		if b.session+b.key != "" {
			if b.call(http.MethodGet, "/api/v1/orgs/"+s.home.slug, nil); s.lastUse() == before {
				s.t.Errorf("%s: this test does not notice the use of a secret", name)
			}
		}
	}()
	s.unchanged(name, func() {
		for kind, request := range map[string]struct{ peer, header string }{
			"plain HTTP": {"127.0.0.1", "X-Forwarded-Proto: http"}, "no statement of the proxy": {"127.0.0.1", "X-Forwarded-Proto: "},
			"two statements":                     {"127.0.0.1", "X-Forwarded-Proto: https, http"},
			"a statement of an unlisted address": {"198.51.100.9", "X-Forwarded-Proto: https"},
		} {
			b.peer = request.peer
			r := ask(request.header)
			refused(s.t, name+" over "+kind, r, http.StatusForbidden, "https_required")
			if len(r.Cookies()) > 0 || r.Header.Get("Location") != "" {
				s.t.Errorf("%s over %s sets a cookie or redirects", name, kind)
			}
		}
		b.peer = "127.0.0.1"
	})
}

func logged(t *testing.T, logs *syncBuffer) map[string]bool {
	t.Helper()
	words := map[string]bool{}
	for line := range strings.Lines(logs.String()) {
		fields := map[string]any{}
		if err := json.Unmarshal([]byte(line), &fields); err != nil {
			t.Fatal(err)
		}
		for _, value := range fields {
			text := fmt.Sprint(value)
			for _, word := range append(slices.Collect(strings.FieldsSeq(text)), text) {
				words[word] = true
			}
		}
	}
	return words
}

func claimedTogether(t *testing.T, isolation string) {
	t.Helper()
	db := migrated(t)
	cfg := configure(t, db.application.String())
	server := func() *scene {
		return bare(t, launchOn(t, db, cfg, nowhere(), connectAt(t, *db.application, isolation)))
	}
	servers := []*scene{server(), server()}
	browsers := make([]*browser, 8)
	for i := range browsers {
		browsers[i] = servers[i%2].browser()
	}
	answers := make([]answer, len(browsers))
	servers[0].atOnce(len(browsers), func(i int) { answers[i] = browsers[i].claims(browsers[i], setupSecret) })
	won, late := 0, map[string]bool{}
	for i, r := range answers {
		if r.StatusCode == http.StatusOK && browsers[i].session != "" {
			won++
			continue
		}
		refused(t, "a claim that came too late", r, http.StatusConflict, "already_set_up")
		late[whatIsSaid(t, r)] = true
		if browsers[i].session != "" {
			t.Error("a refused claim has a session")
		}
	}
	if got := servers[0].administrators(); won != 1 || len(late) != 1 || got != "1 accounts, 1 administrators" {
		t.Errorf("%d claims won and the others got %v: %s", won, late, got)
	}
}

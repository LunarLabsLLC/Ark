package app_test

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/LunarLabsLLC/Ark/backend/internal/app"
	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/router"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/transport"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/openid/openidtest"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database/databasetest"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/sealing"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/token"
)

const (
	markOfFailures   = "marked-in-a-failing-request"
	shortestSearched = 12
	shortestCode     = 6
)

var shownOnce = map[string][]string{
	"POST /api/v1/me/authenticator-app":                                     {"secret", "uri", "qr_code"},
	"POST /api/v1/me/authenticator-app/confirm":                             {"recovery_codes"},
	"POST /api/v1/me/passkeys":                                              {"recovery_codes"},
	"POST /api/v1/me/recovery-codes":                                        {"recovery_codes"},
	"POST /api/v1/orgs/{org}/api-keys":                                      {"secret"},
	"POST /api/v1/orgs/{org}/invitations":                                   {"link"},
	"POST /api/v1/orgs/{org}/projects/{project}/agents/{agent}/enrollments": {"token"},
	"POST /api/v1/orgs/{org}/recovery-kit":                                  {"password"},
	"POST /api/v1/orgs/{org}/service-accounts/{service_account}/api-keys":   {"secret"},
}

var secretFields = []string{"access_key_id", "client_secret", "code", "current_password", "invitation", "new_password", "password", "secret", "secret_access_key", "session_token", "token"}

var cookieNames = []string{transport.SessionCookie, transport.AttemptCookie}

type collection struct {
	secrets  marks
	known    map[string]bool
	answers  []excerpt
	stored   []excerpt
	problems []string
	shown    int
}

func newCollection() *collection {
	return &collection{secrets: marks{}, known: map[string]bool{}}
}

func (c *collection) add(name, value string) {
	if len(value) < shortestCode || c.known[value] {
		return
	}
	c.known[value] = true
	name += " #" + strconv.Itoa(len(c.known))
	if len(value) < shortestSearched {
		c.secrets[name+" in quotation marks"] = strconv.Quote(value)
		return
	}
	raw := []byte(value)
	for notation, text := range map[string]string{
		"": value, " in hex": hex.EncodeToString(raw), " in base64": base64.RawStdEncoding.EncodeToString(raw), " in base64 for addresses": base64.RawURLEncoding.EncodeToString(raw),
	} {
		c.secrets[name+notation] = text
	}
}

func (c *collection) sent(pattern string, body object) {
	for field, value := range body {
		switch value := value.(type) {
		case object:
			c.sent(pattern, value)
		case string:
			if slices.Contains(secretFields, field) {
				c.add(field+" sent to "+pattern, value)
			}
		}
	}
}

type delivery struct{ name, value string }

func (c *collection) deliver(place string, deliveries ...delivery) {
	for _, one := range deliveries {
		c.problems = append(c.problems, c.secrets.find([]excerpt{{place + " in its " + one.name, one.value}})...)
		if one.secret() == "" {
			c.problems = append(c.problems, place+" has an empty "+one.name)
		} else if c.known[one.secret()] {
			c.problems = append(c.problems, place+" shows a "+one.name+" that is already known")
		}
	}
	for _, one := range deliveries {
		c.add(one.name+" shown by "+place, one.secret())
	}
	c.shown += len(deliveries)
}

func (d delivery) secret() string { return d.value[strings.Index(d.value, "#")+1:] }

func (c *collection) watch(b *browser, pattern string, sent []byte, got answer) {
	b.t.Helper()
	place := fmt.Sprintf("answer %d of %s in request %s", got.StatusCode, pattern, got.Header.Get("X-Request-Id"))
	var body object
	if json.Unmarshal(sent, &body) == nil {
		c.sent(pattern, body)
	}
	c.add("API key at "+pattern, b.key)
	rest, text := object{}, got.body
	if fields := shownOnce[pattern]; fields != nil && got.StatusCode < http.StatusBadRequest && json.Unmarshal([]byte(text), &rest) == nil {
		var deliveries []delivery
		for _, field := range fields {
			switch value := rest[field].(type) {
			case string:
				deliveries = append(deliveries, delivery{field, value})
			case []any:
				for _, one := range value {
					deliveries = append(deliveries, delivery{field, fmt.Sprint(one)})
				}
			default:
				c.problems = append(c.problems, place+" lacks its "+field)
			}
			delete(rest, field)
		}
		c.deliver(place, deliveries...)
		remaining, err := json.Marshal(rest)
		if err != nil {
			b.t.Fatal(err)
		}
		text = string(remaining)
	}
	headers := got.Header.Clone()
	headers.Del("Set-Cookie")
	for _, cookie := range got.Cookies() {
		if cookie.MaxAge >= 0 && slices.Contains(cookieNames, cookie.Name) {
			c.deliver(place, delivery{cookie.Name, cookie.Value})
			cookie.Value = ""
		}
		headers.Add("Set-Cookie", fmt.Sprintf("%q=%q %s", cookie.Name, cookie.Value, cookie.Raw[strings.Index(cookie.Raw+";", ";"):]))
	}
	c.add("session at "+pattern, b.session)
	c.add("sign-in attempt at "+pattern, b.attempt)
	c.answers = append(c.answers, excerpt{place, fmt.Sprint(headers, text)})
}

func (c *collection) store(s *scene, tables ...string) {
	s.t.Helper()
	c.stored = append(c.stored, excerpt{"the database", s.state(s.owner, tables...)})
}

func (c *collection) check(t *testing.T) {
	t.Helper()
	for _, problem := range c.problems {
		t.Error(problem)
	}
	c.secrets.searchAll(t, c.answers)
	c.secrets.searchAll(t, c.stored)
}

func TestTheSecretsTestNoticesARepeat(t *testing.T) {
	const pattern, held, code = "POST /api/v1/orgs/{org}/api-keys", "ark_first_marked-secret-of-a-key", "417093"
	b := &browser{scene: &scene{instance: &instance{server: server{t: t}}}}
	reply := func(status int, body, cookie string) answer {
		r := answer{Response: &http.Response{StatusCode: status, Header: http.Header{}}, body: body}
		if cookie != "" {
			r.Header.Set("Set-Cookie", cookie)
		}
		return r
	}
	session := transport.SessionCookie + "=marked-token-of-a-session; Path=/"
	for name, c := range map[string]struct {
		pattern string
		again   answer
		noticed bool
	}{
		"another secret":               {pattern, reply(201, `{"secret":"ark_second_marked-secret-of-a-key","name":"Key"}`, transport.SessionCookie+"=another-token-of-a-session; Path=/"), false},
		"the same field":               {pattern, reply(201, `{"secret":"`+held+`","name":"Key"}`, ""), true},
		"a part of the same field":     {pattern, reply(201, `{"secret":"another `+held+`","name":"Key"}`, ""), true},
		"another field":                {pattern, reply(201, `{"secret":"ark_second_marked-secret-of-a-key","name":"`+held+`"}`, ""), true},
		"an answer to another request": {"GET /api/v1/orgs/{org}/api-keys", reply(200, `{"secret":"`+held+`"}`, ""), true},
		"a failed answer":              {pattern, reply(409, `{"secret":"`+held+`"}`, ""), true},
		"an empty field":               {pattern, reply(201, `{"secret":"","name":"Key"}`, ""), true},
		"no field":                     {pattern, reply(201, `{"name":"Key"}`, ""), true},
		"the same session":             {pattern, reply(409, `{}`, session), true},
		"an empty session":             {pattern, reply(409, `{}`, transport.SessionCookie+"=; Path=/"), true},
		"the end of a session":         {pattern, reply(409, `{}`, transport.SessionCookie+"=; Path=/; Max-Age=0"), false},
		"another cookie":               {pattern, reply(409, `{}`, "theme="+held+"; Path=/"), true},
		"a header":                     {pattern, answer{Response: &http.Response{StatusCode: 409, Header: http.Header{"X-Request-Id": {held}}}, body: `{}`}, true},
		"a short code":                 {"GET /api/v1/me", reply(200, `{"code":"`+code+`"}`, ""), true},
		"digits that are not a code":   {"GET /api/v1/me", reply(200, `{"id":"1`+code+`"}`, ""), false},
	} {
		all := newCollection()
		all.watch(b, pattern, []byte(`{"code":"`+code+`"}`), reply(201, `{"secret":"`+held+`","name":"Key"}`, session))
		if found := append(all.problems, all.secrets.find(all.answers)...); len(found) > 0 || all.shown != 2 {
			t.Fatalf("the first answer: %d secrets shown, %q", all.shown, found)
		}
		all.watch(b, c.pattern, nil, c.again)
		if found := append(all.problems, all.secrets.find(all.answers)...); (len(found) > 0) != c.noticed {
			t.Errorf("a secret in %s: %q", name, found)
		}
	}
}

func (s *scene) fail(handler *router.Router, route router.Route) {
	s.t.Helper()
	const mark = markOfFailures
	v := s.visitor(route, authz.RoleOwner)
	sent, at := v.body(route), v.path(route)
	ask := func(path, body string, headers ...string) {
		s.t.Helper()
		v.send(handler, route.Method, path, strings.NewReader(body), headers...)
	}
	ask(at, `{"`+mark+`":1}`)
	ask(at, `{"password":"`+mark)
	ask(at, mark, "Content-Type: text/plain")
	ask(at, mark, "Content-Type: "+mark)
	ask(at+"?"+strings.Join([]string{"token", "limit", "cursor", "actor", "since", "result", "state", "code", "error", mark}, "="+mark+"&")+"="+mark, "")
	ask(at, "", "Origin: https://"+mark)
	ask(at, "", "X-Csrf-Token: "+mark)
	ask(at, "", "Authorization: Bearer ark_"+mark+"_"+mark)
	ask(at, "", "Cookie: "+transport.SessionCookie+"="+mark+"; "+transport.AttemptCookie+"="+mark)
	ask(at, "", "User-Agent: "+mark, "Referer: https://"+mark, "X-Forwarded-For: "+mark, "X-Request-Id: "+mark)
	if replaced := pathParameter.ReplaceAllString(route.Path, mark); replaced != route.Path {
		ask(replaced, "")
	}
	body, _ := sent.(object)
	for field, value := range body {
		if _, text := value.(string); text && !slices.Contains([]string{"account_holder", "client_id", "description", "issuer", "name", "region", "slug"}, field) {
			changed := maps.Clone(body)
			changed[field] = mark
			v.call(route.Method, at, changed)
		}
	}
}

var repeated = map[string][]int{
	"POST /api/v1/me/authenticator-app":                                     {200, 200, 200},
	"POST /api/v1/me/authenticator-app/confirm":                             {409, 409, 409},
	"POST /api/v1/me/passkeys":                                              {409, 409, 409},
	"POST /api/v1/me/recovery-codes":                                        {200, 401, 409},
	"POST /api/v1/orgs/{org}/api-keys":                                      {201, 201, 201},
	"POST /api/v1/orgs/{org}/invitations":                                   {201, 201, 201},
	"POST /api/v1/orgs/{org}/projects/{project}/agents/{agent}/enrollments": {201, 201, 201},
	"POST /api/v1/orgs/{org}/recovery-kit":                                  {409, 409, 409},
	"POST /api/v1/orgs/{org}/service-accounts/{service_account}/api-keys":   {201, 201, 201},
}

func (s *scene) shownToOne(c *collection, route router.Route) {
	s.t.Helper()
	const administers = "/api/v1/orgs/{org}"
	o := s.organization()
	receiver := s.visitorIn(o, route, s.person(o, authz.RoleOwner)).ready(route)
	before := c.shown
	if r := receiver.perform(); r.StatusCode >= http.StatusBadRequest || r.Header.Get("Cache-Control") != "private, no-store" || c.shown == before {
		s.t.Errorf("%s = %d with Cache-Control %q and %d secrets", route.Pattern(), r.StatusCode, r.Header.Get("Cache-Control"), c.shown-before)
	}
	sessions := []*browser{receiver.browser, receiver.alsoSignedIn(), s.person(receiver.org, authz.RoleOwner)}
	var statuses []int
	for _, b := range sessions {
		statuses = append(statuses, b.call(route.Method, receiver.at, receiver.sent).StatusCode)
	}
	if !slices.Equal(statuses, repeated[route.Pattern()]) {
		s.t.Errorf("%s again in three sessions = %v, want %v", route.Pattern(), statuses, repeated[route.Pattern()])
	}
	for _, b := range sessions {
		if !b.hasSession() {
			b.signedIn()
		}
	}
	for _, other := range s.app.API.Routes() {
		if other.Changes() || !strings.HasPrefix(other.Path, administers) && !strings.HasPrefix(other.Path, "/api/v1/me") {
			continue
		}
		at := *receiver.visitor
		at.values = map[string]string{}
		at.prepare(other)
		maps.Copy(at.values, receiver.values)
		for _, b := range sessions {
			b.must(other.Method, at.path(other), nil)
		}
	}
}

func TestA5(t *testing.T) {
	t.Run("secret-marked-everywhere", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		c := newCollection()
		password, _ := s.db.application.User.Password()
		for name, value := range map[string]string{
			"setup secret": setupSecret, "sealing key": sealingKey, "password": rightPassword, "next password": nextPassword, "secret of the sign-in provider": openidtest.ClientSecret,
			"password of the database": password, "access token": "access-token-for-tests", "error of the provider": "text of the provider", "mark of failing requests": markOfFailures,
			"key of the certificate authority": strings.Split(agentCAKey, "\n")[1],
		} {
			c.add(name, value)
		}
		s.watch = c.watch
		handlers := []*router.Router{s.app.API, s.app.Metrics}
		for _, handler := range handlers {
			for _, route := range handler.Routes() {
				v := s.visitor(route, authz.RoleOwner)
				body := v.body(route)
				if r := v.send(handler, route.Method, v.path(route), asJSON(t, body)); r.StatusCode >= http.StatusBadRequest {
					t.Errorf("%s = %d %s", route.Pattern(), r.StatusCode, r.body)
				}
				s.fail(handler, route)
				c.store(s, "identity_providers", "user_identities", "sessions", "sign_in_attempts", "sign_in_guesses")
				s.run(`DELETE FROM identity_providers`)
			}
		}
		for pattern := range shownOnce {
			s.shownToOne(c, s.route(pattern))
		}
		s.agentSecrets(c)
		s.idp.RefuseWith("invalid_client")
		s.visitor(s.route(callback), "").ready(s.route(callback)).perform()
		s.idp.RefuseWith("")
		ready := s.readyToChange()
		s.auditFails(func() {
			for _, p := range ready {
				p.perform()
			}
		})

		metrics := get(t, s.metrics+"/metrics").body
		s.stop()
		c.secrets.searchLog(t, s.logs)
		c.secrets.search(t, "the metrics", metrics)
		c.store(s)
		c.store(s, "audit_events", "sign_in_guesses")
		c.check(t)
		if len(c.secrets) < 1000 || len(c.answers) < 800 || c.shown < 100 || !strings.Contains(s.logs.String(), "a sign-in at a provider failed") || !strings.Contains(s.logs.String(), "request failed") {
			t.Errorf("only %d notations of secrets were searched in %d answers, %d were shown", len(c.secrets), len(c.answers), c.shown)
		}
		s.inTheProcess(c.secrets)
	})

	t.Run("secret-names-its-issuer", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		for pattern, c := range map[string]struct{ list, stored string }{
			"POST /api/v1/orgs/{org}/api-keys":                                    {"api-keys", `SELECT encode(secret_hash, 'hex') FROM api_keys WHERE id = $1`},
			"POST /api/v1/orgs/{org}/service-accounts/{service_account}/api-keys": {"api-keys", `SELECT encode(secret_hash, 'hex') FROM api_keys WHERE id = $1`},
			"POST /api/v1/orgs/{org}/invitations":                                 {"invitations", `SELECT encode(token_hash, 'hex') FROM invitations WHERE id = $1`},
		} {
			issuer := s.visitor(s.route(pattern), authz.RoleOwner).ready(s.route(pattern))
			type issued struct {
				ID        string
				ExpiresAt string `json:"expires_at"`
				CreatedBy string `json:"created_by"`
				InvitedBy string `json:"invited_by"`
			}
			r := issuer.perform()
			made, shown := read[issued](t, r), read[struct{ Secret, Link string }](t, r)
			listed := read[struct{ Data []issued }](t, s.person(issuer.org, authz.RoleOwner).must(http.MethodGet, "/api/v1/orgs/"+issuer.org.slug+"/"+c.list, nil))
			if made.ID == "" || made.ExpiresAt == "" || made.CreatedBy+made.InvitedBy != issuer.name || !slices.Contains(listed.Data, made) {
				t.Errorf("%s by %s = %+v, listed as %+v", pattern, issuer.name, made, listed.Data)
			}
			held := shown.Secret + shown.Link[strings.Index(shown.Link, "#")+1:]
			if stored := s.value(c.stored, made.ID); held == "" || stored != hex.EncodeToString(token.Hash(held)) {
				t.Errorf("%s: the secret does not belong to the stored hash", pattern)
			}
			if c.list == "api-keys" {
				program := s.browser()
				program.key = held
				program.must(http.MethodGet, "/api/v1/orgs/"+issuer.org.slug, nil)
			}
		}
	})

	t.Run("secret-moved-to-other-row", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		var sealed []string
		rows, err := s.owner.Query(t.Context(), `SELECT table_name || '.' || column_name FROM information_schema.columns WHERE column_name LIKE 'sealed%' ORDER BY 1`)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				t.Fatal(err)
			}
			sealed = append(sealed, name)
		}
		if want := []string{"authenticator_apps.sealed_secret", "identity_providers.sealed_client_secret", "instance.sealed_key_check", "recovery_kits.sealed_password", "repositories.sealed_password", "sign_in_method_setups.sealed_secret", "storage_credentials.sealed_secret"}; !slices.Equal(sealed, want) {
			t.Errorf("sealed columns = %v, this test knows %v", sealed, want)
		}

		one, other := s.person(s.home, "viewer"), s.person(s.home, "viewer")
		keys := map[*browser]string{}
		for _, person := range []*browser{one, other} {
			keys[person] = person.startApp()
			person.must(http.MethodPost, "/api/v1/me/authenticator-app/confirm", object{"code": code(t, keys[person], 0)})
		}
		s.run(`UPDATE authenticator_apps SET sealed_secret = (SELECT sealed_secret FROM authenticator_apps WHERE user_id = $1), last_step = 0 WHERE user_id = $2`, one.userID, other.userID)
		thief := s.browser()
		thief.email = other.email
		thief.signsIn()
		r := thief.call(http.MethodPost, "/api/v1/auth/attempt/code", object{"method": "authenticator_app", "code": code(t, keys[one], 0)})
		refused(t, "the secret of another authenticator app", r, http.StatusInternalServerError, "internal_error")
		if thief.session != "" {
			t.Error("a moved secret signs in")
		}

		one, other = s.person(s.home, "viewer"), s.person(s.home, "viewer")
		key := one.startApp()
		other.startApp()
		s.run(`UPDATE sign_in_method_setups SET sealed_secret = (SELECT sealed_secret FROM sign_in_method_setups WHERE session_id = $1) WHERE session_id = $2`, one.sessionID(), other.sessionID())
		refused(t, "the secret of another setup", other.call(http.MethodPost, "/api/v1/me/authenticator-app/confirm", object{"code": code(t, key, 0)}), http.StatusInternalServerError, "internal_error")
		one.must(http.MethodPost, "/api/v1/me/authenticator-app/confirm", object{"code": code(t, key, 0)})

		move := func(table, from, to string) {
			for _, statement := range []string{
				`ALTER TABLE ` + table + ` DISABLE TRIGGER USER`,
				`UPDATE ` + table + ` SET sealed_password = (SELECT sealed_password FROM ` + table + ` WHERE id = '` + from + `') WHERE id = '` + to + `'`,
				`ALTER TABLE ` + table + ` ENABLE TRIGGER USER`,
			} {
				if _, err := s.owner.Exec(t.Context(), statement); err != nil {
					t.Fatal(err)
				}
			}
		}
		const kitOf = `SELECT id::text FROM recovery_kits WHERE organization_id = $1`
		ours, theirs := s.organization(), s.organization()
		custodian := s.person(theirs, authz.RoleOwner)
		stolen, held := s.person(ours, authz.RoleOwner).delivered(ours), custodian.delivered(theirs)
		move("recovery_kits", s.value(kitOf, ours.id), s.value(kitOf, theirs.id))
		for name, password := range map[string]string{"the recovery password of another organization": stolen, "the own recovery password after the move": held} {
			refused(t, name, custodian.call(http.MethodPost, theirs.at(acceptancePath), acceptance(password)), http.StatusInternalServerError, "internal_error")
		}
		s.unattended = true
		first, second := s.repositoryAt(s.organization()), s.register(s.home)
		s.tested()
		second.passes()
		s.acceptedKit(s.home)
		reached, release := s.store.Hold(t, 1)
		moved := second.orders("one")
		await(t, reached)
		move("repositories", first.id, moved.id)
		release()
		s.tested()
		s.unattended = false
		moved.is("a repository with the password of another one", "cancelled", "interrupted")
		if _, started := handedOver.Load(second.bucket + "/" + ownPrefix + "one/"); started {
			t.Error("the engine got a password from another row")
		}

		from, to := s.provider(), s.visitor(s.route(callback), "")
		s.run(`UPDATE identity_providers SET sealed_client_secret = (SELECT sealed_client_secret FROM identity_providers WHERE id = $1) WHERE id = $2`, from, to.values["provider"])
		r = to.call(http.MethodPost, "/api/v1/auth/providers/"+to.values["provider"]+"/start", object{})
		refused(t, "the client secret of another provider", r, http.StatusInternalServerError, "internal_error")
		id := r.Header.Get("X-Request-Id")
		if !slices.ContainsFunc(slices.Collect(strings.Lines(s.logs.String())), func(line string) bool {
			return strings.Contains(line, id) && strings.Contains(line, `"cause":"the client secret of a sign-in provider cannot be opened"`)
		}) {
			t.Errorf("the log does not say what failed in this request:\n%s", s.logs)
		}
	})

	t.Run("secret-from-dump", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		person := s.person(s.home, "viewer")
		appKey := person.startApp()
		person.must(http.MethodPost, "/api/v1/me/authenticator-app/confirm", object{"code": code(t, appKey, 0)})
		waiting := s.person(s.home, "viewer")
		setupKey := waiting.startApp()
		s.provider()
		place, job := s.register(s.home), s.repositoryAt(s.home).handed()
		_, key := s.apiKey(person.userID, s.home, authz.Scopes)
		dump := s.state(s.owner)
		c := newCollection()
		for name, value := range map[string]string{"app": appKey, "setup": setupKey, "client secret": openidtest.ClientSecret, "storage key": place.maintenance.Secret, "storage token": place.reader.Token, "recovery password": job.Recovery.Reveal(), "daily password": job.Password.Reveal(), "session": person.session, "key": key, "password": rightPassword, "sealing key": sealingKey} {
			c.add(name, value)
		}
		c.secrets.search(t, "the dump", dump)

		opens := func(vault *sealing.Vault) (opened []string) {
			for place, statement := range map[sealing.Place]string{
				{Table: "authenticator_apps", Column: "sealed_secret"}:        `SELECT id::text, sealed_secret FROM authenticator_apps`,
				{Table: "sign_in_method_setups", Column: "sealed_secret"}:     `SELECT session_id::text, sealed_secret FROM sign_in_method_setups WHERE sealed_secret IS NOT NULL`,
				{Table: "identity_providers", Column: "sealed_client_secret"}: `SELECT id::text, sealed_client_secret FROM identity_providers`,
				{Table: "storage_credentials", Column: "sealed_secret"}:       `SELECT id::text, sealed_secret FROM storage_credentials WHERE identity = 'maintenance'`,
				{Table: "recovery_kits", Column: "sealed_password"}:           `SELECT id::text, sealed_password FROM recovery_kits`,
				{Table: "repositories", Column: "sealed_password"}:            `SELECT id::text, sealed_password FROM repositories`,
				{Table: "instance", Column: "sealed_key_check"}:               `SELECT id::text, sealed_key_check FROM instance`,
			} {
				var value []byte
				if err := s.owner.QueryRow(t.Context(), statement+" LIMIT 1").Scan(&place.Row, &value); err != nil {
					t.Fatal(err)
				}
				if _, err := vault.Open(place, value); err == nil {
					opened = append(opened, place.Table)
				}
			}
			return opened
		}
		cfg := configure(t, s.db.application.String())
		for name, try := range map[string]struct {
			key  secret.Secret
			want int
		}{"the right key": {cfg.SecretKey, 7}, "another key": {secret.New(strings.Repeat("another key ", 4)), 0}, "no key": {secret.Secret{}, 0}} {
			vault, err := sealing.New(try.key)
			if err != nil {
				t.Fatal(err)
			}
			if opened := opens(vault); len(opened) != try.want {
				t.Errorf("%s opens %v", name, opened)
			}
		}
		link := s.visitor(s.route("GET /api/v1/orgs/{org}/members"), authz.RoleOwner)
		invited := link.invitation(unique("invited") + "@example.com")
		if !strings.Contains(s.state(s.owner, "invitations"), hex.EncodeToString(token.Hash(invited))) {
			t.Error("an invitation is not stored as a hash")
		}
		refused(t, "the stored hash of an invitation", s.browser().call(http.MethodPost, "/api/v1/auth/invitations/preview", object{"token": hex.EncodeToString(token.Hash(invited))}), http.StatusNotFound, "invitation_invalid")
		program := s.browser()
		program.key = key
		program.must(http.MethodGet, "/api/v1/orgs/"+s.home.slug, nil)
		for table, statement := range map[string]string{
			"sessions": `SELECT '', token_hash FROM sessions WHERE user_id = $1`, "api_keys": `SELECT prefix, secret_hash FROM api_keys WHERE user_id = $1`,
		} {
			var prefix string
			var hash []byte
			if err := s.owner.QueryRow(t.Context(), statement, person.userID).Scan(&prefix, &hash); err != nil {
				t.Fatal(err)
			}
			if table == "api_keys" && !strings.HasPrefix(key, prefix+"_") {
				t.Fatalf("the stored prefix %s is not the one of the key", prefix)
			}
			for _, text := range []string{hex.EncodeToString(hash), base64.RawURLEncoding.EncodeToString(hash), string(hash)} {
				thief := s.browser()
				if thief.session = text; table == "api_keys" {
					thief.session, thief.key = "", prefix+"_"+text
				}
				refused(t, "the stored hash of "+table, thief.call(http.MethodGet, "/api/v1/orgs/"+s.home.slug, nil), http.StatusUnauthorized, "unauthenticated")
			}
		}
		if !strings.Contains(dump, hex.EncodeToString(token.Hash(person.session))) {
			t.Error("the dump has no hash of the session, so this test searches the wrong place")
		}
		cfg.SecretKey = secret.New(strings.Repeat("another key ", 4))
		if _, err := app.Build(t.Context(), cfg, s.pool, nowhere(), jsonLog(&syncBuffer{}), ""); err == nil || !strings.Contains(err.Error(), "ARK_SECRET_KEY_FILE has another key") {
			t.Errorf("the server starts with another key: %v", err)
		}
	})
}

func (s *scene) inTheProcess(secrets marks) {
	t := s.t
	t.Helper()
	program := filepath.Join(t.TempDir(), "ark-server")
	if out, err := exec.CommandContext(t.Context(), "go", "build", "-o", program, "../../cmd/ark-server").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	owner, application := databasetest.URLs(t)
	secrets = maps.Clone(secrets)
	for name, url := range map[string]string{"owner": owner.String(), "application": application.String()} {
		secrets["address of the database for the "+name] = url
	}
	ownerPassword, _ := owner.User.Password()
	password, _ := application.User.Password()
	secrets["password of the owner"], secrets["password of the application"] = ownerPassword, password
	env := environment(t, application.String())
	command := func(name string, logs io.Writer) *exec.Cmd {
		cmd := exec.CommandContext(t.Context(), program, name)
		for name, value := range env {
			cmd.Env = append(cmd.Env, name+"="+value)
		}
		cmd.Stdout, cmd.Stderr = logs, logs
		return cmd
	}
	logs := &syncBuffer{}
	if err := command("serve", logs).Run(); err == nil || !strings.Contains(logs.String(), "run ark-server migrate") {
		t.Errorf("the server starts with an empty database: %v %s", err, logs)
	}
	secrets.search(t, "the output of the refused start", logs.String())
	env["ARK_MIGRATION_DATABASE_URL_FILE"] = secretFile(t, owner.String())
	for range 2 {
		if err := command("migrate", logs).Run(); err != nil {
			t.Fatalf("migrate: %v %s", err, logs)
		}
	}
	delete(env, "ARK_MIGRATION_DATABASE_URL_FILE")
	logs = &syncBuffer{}
	server := command("serve", logs)
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	stopped := make(chan error, 1)
	go func() { stopped <- server.Wait() }()
	api, _, _ := listening(t, logs, stopped)
	claim := object{"secret": setupSecret, "email": "first@example.com", "name": "First", "password": rightPassword}
	r := send(t, http.MethodPost, api+"/api/v1/setup", asJSON(t, claim), "X-Forwarded-Proto: https", "Origin: "+publicURL, "Content-Type: application/json")
	if r.StatusCode != http.StatusOK {
		t.Errorf("the setup of the real server = %d %s", r.StatusCode, r.body)
	}
	for _, file := range []string{"cmdline", "environ"} {
		seen, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(server.Process.Pid), file))
		if err != nil || len(seen) == 0 {
			t.Fatalf("read %s: %v", file, err)
		}
		secrets.search(t, file+" of the process", string(seen))
	}
	if err := server.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	select {
	case err := <-stopped:
		if err != nil {
			t.Errorf("the server ends with %v: %s", err, logs)
		}
	case <-ctx.Done():
		t.Error("the server does not stop")
	}
	secrets.searchLog(t, logs)
}

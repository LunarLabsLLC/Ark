package app_test

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/LunarLabsLLC/Ark/backend/internal/identity/openid/openidtest"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/token"
)

const (
	passkeyStart  = "passkey start"
	providerStart = "provider start"
)

func (s *scene) begun(way, address string) string {
	s.t.Helper()
	return s.value(`SELECT coalesce(max(guesses), 0)::text FROM sign_in_guesses WHERE key_hash = $1`, token.Hash(way+" address "+address))
}

func (v *visitor) strange() {
	v.idp.SignInAs(openidtest.Claims{"sub": unique("subject"), "email": "nobody@example.com", "email_verified": true, "name": "Nobody"})
}

func TestUnfinishedSignInsOfADay(t *testing.T) {
	const office = "198.51.100.8"
	t.Parallel()
	s := populate(t)
	person, two := s.person(s.home, "viewer"), s.person(s.home, "viewer")
	device, second := person.addsPasskey(), two.addsPasskey()
	provider := s.visitor(s.route(callback), "").values["provider"]
	startPath := map[string]string{passkeyStart: aloneWithPasskey, providerStart: "/api/v1/auth/providers/" + provider + "/start"}
	desk := func() *visitor {
		v := &visitor{browser: s.browser(), values: map[string]string{"provider": provider}, org: s.home}
		v.address = office
		return v
	}
	begin := func(way string, v *visitor) answer {
		return v.call(http.MethodPost, startPath[way], map[string]any{passkeyStart: nil, providerStart: object{}}[way])
	}
	expires := func() {
		s.run(`UPDATE sign_in_attempts SET expires_at = now()`)
		s.sweeps()
	}
	cancelled := func(v *visitor) { v.must(http.MethodDelete, cancelPath, nil) }

	for way, unfinished := range map[string]map[string]func(v *visitor){
		passkeyStart: {
			"cancelled": func(v *visitor) { v.challenge(aloneWithPasskey); cancelled(v) },
			"expired":   func(v *visitor) { v.challenge(aloneWithPasskey); expires() },
			"passkey_refused": func(v *visitor) {
				options := v.challenge(aloneWithPasskey)
				device.Forged = true
				defer func() { device.Forged = false }()
				refused(t, "a wrong passkey", v.signs(device, options), http.StatusUnauthorized, "passkey_refused")
			},
		},
		providerStart: {
			"cancelled": func(v *visitor) { v.leave(object{}); cancelled(v) },
			"cancelled at the provider": func(v *visitor) {
				v.must(http.MethodGet, strings.Replace(v.leave(object{}), "code=", "error=access_denied&code=", 1), nil)
			},
			"expired":       func(v *visitor) { v.leave(object{}); expires() },
			"not_connected": func(v *visitor) { v.strange(); v.must(http.MethodGet, v.leave(object{}), nil) },
			"provider_failed": func(v *visitor) {
				s.idp.RefuseWith("invalid_grant")
				defer s.idp.RefuseWith("")
				v.must(http.MethodGet, v.leave(object{}), nil)
			},
		},
	} {
		s.guessedToday(way+" address "+office, 300-len(unfinished))
		for end, act := range unfinished {
			reason, _, _ := strings.Cut(end, " ")
			s.endsAs(way+" "+end, "session.start "+reason, func() { act(desk()) })
		}
		if begun := s.begun(way, office); begun != "300" {
			t.Errorf("%s of a %s are counted after %d unfinished ones, want 300", begun, way, len(unfinished))
		}
	}

	restarted := bare(t, launch(t, s.db, configure(t, s.db.application.String()), s.idp.Network()))
	for way := range startPath {
		for name, at := range map[string]*scene{"the next one": s, "the next one after a restart": restarted} {
			v := desk()
			v.scene = at
			s.unchanged(way+" "+name, func() {
				r := begin(way, v)
				refused(t, way+" "+name, r, http.StatusTooManyRequests, "rate_limited")
				if wait, err := strconv.Atoi(r.Header.Get("Retry-After")); err != nil || wait < 3600 || v.attempt != "" {
					t.Errorf("%s %s has to wait %q", way, name, r.Header.Get("Retry-After"))
				}
				s.writes(way+" "+name, r)
			})
		}
		other := desk()
		other.address = s.browser().address
		if r := begin(way, other); r.StatusCode != http.StatusOK {
			t.Errorf("%s from another address = %d %s", way, r.StatusCode, r.body)
		}
	}

	waiting := desk()
	waiting.email = two.email
	waiting.signsIn()
	if r := waiting.signs(second, waiting.challenge(secondPasskey)); r.StatusCode != http.StatusOK || !waiting.hasSession() {
		t.Errorf("a password and a passkey as the second step after the starts of a day = %d %s", r.StatusCode, r.body)
	}
	s.guessedToday(passkeyStart+" address "+office, 299)
	alone := desk()
	if r := alone.signs(device, alone.challenge(aloneWithPasskey)); r.StatusCode != http.StatusOK || !alone.hasSession() {
		t.Errorf("a passkey after the starts of a day at providers = %d %s", r.StatusCode, r.body)
	}
	refused(t, "a provider after it", begin(providerStart, desk()), http.StatusTooManyRequests, "rate_limited")
	s.guessedToday(passkeyStart+" address "+office, 300)
	s.guessedToday(providerStart+" address "+office, 299)
	back := desk()
	back.connected(person, provider)
	if back.must(http.MethodGet, back.leave(object{}), nil); back.step() != "second_step" {
		t.Error("a provider does not lead to the second step")
	}
	refused(t, "a passkey after it", begin(passkeyStart, desk()), http.StatusTooManyRequests, "rate_limited")
}

func TestTheLastSignInOfADay(t *testing.T) {
	t.Parallel()
	s := populate(t)
	plain, two, holder := s.person(s.home, "viewer"), s.person(s.home, "viewer"), s.person(s.home, "viewer")
	codes, device := two.addApp(), holder.addsPasskey()
	v := s.visitor(s.route(callback), "")
	v.connected(plain, v.values["provider"])
	atProvider := s.idp.SignedIn()
	v.connected(two, v.values["provider"])
	twoAtProvider := s.idp.SignedIn()
	for name, c := range map[string]struct {
		way           string
		begin, finish func(v *visitor)
	}{
		"a passkey": {
			passkeyStart, func(v *visitor) { v.values["options"] = string(v.challenge(aloneWithPasskey)) },
			func(v *visitor) { v.signs(device, json.RawMessage(v.values["options"])) },
		},
		"a provider": {
			providerStart, func(v *visitor) { s.idp.SignInAs(atProvider); v.values["back"] = v.leave(object{}) },
			func(v *visitor) { v.must(http.MethodGet, v.values["back"], nil) },
		},
		"a provider and a code": {
			providerStart, func(v *visitor) { s.idp.SignInAs(twoAtProvider); v.must(http.MethodGet, v.leave(object{}), nil) },
			func(v *visitor) {
				v.must(http.MethodPost, withCode, object{"method": "recovery_code", "code": codes[0]})
				codes = codes[1:]
			},
		},
		"an invitation at a provider": {
			providerStart, func(v *visitor) {
				v.invited()
				v.must(http.MethodGet, v.leave(object{"invitation": v.values["held"]}), nil)
			},
			func(v *visitor) { v.must(http.MethodPost, "/api/v1/auth/attempt/register", object{"name": "Invited"}) },
		},
	} {
		for window, want := range map[string]string{"the same day": "299", "the next day": "7"} {
			tab := &visitor{browser: s.browser(), values: map[string]string{"provider": v.values["provider"]}, org: s.home}
			s.guessedToday(c.way+" address "+tab.address, 299)
			c.begin(tab)
			if begun := s.begun(c.way, tab.address); begun != "300" {
				t.Errorf("%s of a day are counted while %s waits, want 300", begun, name)
			}
			if window == "the next day" {
				s.run(`UPDATE sign_in_guesses SET guesses = 7, ends_at = ends_at + interval '24 hours' WHERE key_hash = $1`, token.Hash(c.way+" address "+tab.address))
			}
			if c.finish(tab); !tab.hasSession() {
				t.Errorf("%s that took the last place of a day does not sign in", name)
			}
			if begun := s.begun(c.way, tab.address); begun != want {
				t.Errorf("%s of a day are counted after %s has signed in on %s, want %s", begun, name, window, want)
			}
		}
	}
}

func TestAStartThatFailsIsNotCounted(t *testing.T) {
	t.Parallel()
	s := populate(t)
	v := s.visitor(s.route(callback), "")
	start := "/api/v1/auth/providers/" + v.values["provider"] + "/start"
	try := func(name, way, path string, body any, status int, code string) {
		t.Helper()
		tab := s.browser()
		refused(t, name, tab.call(http.MethodPost, path, body), status, code)
		if begun := s.begun(way, tab.address); begun != "0" {
			t.Errorf("%s is counted: %s", name, begun)
		}
	}
	s.cannotAdd("sign_in_attempts", func() {
		try("a passkey that cannot be stored", passkeyStart, aloneWithPasskey, nil, http.StatusInternalServerError, "internal_error")
		try("a provider that cannot be stored", providerStart, start, object{}, http.StatusInternalServerError, "internal_error")
	})
	try("a provider that nobody added", providerStart, "/api/v1/auth/providers/"+unknownID+"/start", object{}, http.StatusNotFound, "not_found")
	try("an invitation that nobody sent", providerStart, start, object{"invitation": "wrong"}, http.StatusNotFound, "invitation_invalid")
	silent := s.provider()
	s.idp.RedirectEverything("https://attacker.test")
	try("a provider that does not answer", providerStart, "/api/v1/auth/providers/"+silent+"/start", object{}, http.StatusBadGateway, "connection_failed")

	person := s.person(s.home, "viewer")
	s.idp.RedirectEverything("")
	person.must(http.MethodPost, "/api/v1/me/providers/"+v.values["provider"]+"/connect", nil)
	if begun := s.begun(providerStart, person.address); begun != "0" {
		t.Errorf("connecting a provider is counted as an anonymous start: %s", begun)
	}
	for range 2 {
		s.run(`UPDATE sign_in_guesses SET ends_at = now() - interval '1 second'`)
		person.challenge(aloneWithPasskey)
		if begun := s.begun(passkeyStart, person.address); begun != "1" {
			t.Errorf("%s starts are counted on a new day", begun)
		}
	}
}

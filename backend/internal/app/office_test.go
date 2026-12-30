package app_test

import (
	"net/http"
	"testing"

	"github.com/LunarLabsLLC/Ark/backend/internal/identity/openid/openidtest"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/token"
)

func (in *instance) guessedToday(key string, guesses int) {
	in.t.Helper()
	in.run(`INSERT INTO sign_in_guesses (key_hash, guesses, ends_at) VALUES ($1, $2, now() + interval '20 hours')
		ON CONFLICT (key_hash) DO UPDATE SET guesses = EXCLUDED.guesses`, token.Hash(key), guesses)
}

func (in *instance) counted() (guesses int) {
	in.t.Helper()
	if err := in.pool.QueryRow(in.t.Context(), `SELECT coalesce(sum(guesses), 0) FROM sign_in_guesses`).Scan(&guesses); err != nil {
		in.t.Fatal(err)
	}
	return guesses
}

func TestManyPeopleBehindOneAddress(t *testing.T) {
	const office = "198.51.100.7"
	t.Parallel()
	s := populate(t)
	at := func(way string) string { return way + " address " + office }
	guesses := func(way string) string {
		return s.value(`SELECT guesses::text FROM sign_in_guesses WHERE key_hash = $1`, token.Hash(at(way)))
	}
	desk := func(person *browser) *browser {
		tab := s.browser()
		tab.address, tab.userID, tab.email = office, person.userID, person.email
		return tab
	}
	arrives := func(name string, tab *browser, r answer) {
		t.Helper()
		if r.StatusCode >= http.StatusBadRequest || !tab.hasSession() {
			t.Errorf("%s = %d %s", name, r.StatusCode, r.body)
		}
	}
	ways := []string{"password", "confirmation", "code", "passkey", "invitation", "passkey start", "provider start"}
	for _, way := range ways {
		s.guessedToday(at(way), 299)
	}
	holder, plain, two := s.person(s.home, "viewer"), s.person(s.home, "viewer"), s.person(s.home, "viewer")
	device, codes := holder.addsPasskey(), two.addApp()
	provider := s.visitorIn(s.home, s.route(callback), desk(two))
	provider.connected(two, provider.values["provider"])
	byPasskey := func(name string) {
		t.Helper()
		tab := desk(holder)
		arrives(name, tab, tab.signs(device, tab.challenge(aloneWithPasskey)))
	}
	byProvider := func(name string) {
		t.Helper()
		tab := &visitor{browser: desk(two), values: provider.values}
		tab.must(http.MethodGet, tab.leave(object{}), nil)
		arrives(name+", with a code", tab.browser, tab.call(http.MethodPost, withCode, object{"method": "recovery_code", "code": codes[0]}))
		codes = codes[1:]
	}
	byInvitation := func() {
		t.Helper()
		tab := &visitor{browser: desk(plain), values: provider.values, org: s.home}
		email := unique("invited") + "@example.com"
		arrives("an invitation", tab.browser, tab.call(http.MethodPost, "/api/v1/auth/invitations/register", object{"token": tab.invitation(email), "name": "Invited", "password": rightPassword}))

		tab.browser, email = desk(plain), unique("invited")+"@example.com"
		held, before := tab.invitation(email), s.idp.SignedIn()
		defer s.idp.SignInAs(before)
		s.idp.SignInAs(openidtest.Claims{"sub": unique("subject"), "email": email, "email_verified": true, "name": "Invited"})
		tab.must(http.MethodGet, tab.leave(object{"invitation": held}), nil)
		arrives("an invitation at a provider", tab.browser, tab.call(http.MethodPost, "/api/v1/auth/attempt/register", object{"name": "Invited"}))
	}
	for range 3 {
		byInvitation()
		byPasskey("a passkey")
		byProvider("a provider")
		tab := desk(plain)
		arrives("a password", tab, tab.signsIn())
		arrives("the password again in the same browser", tab, tab.signsIn())
		tab.must(http.MethodPut, "/api/v1/me/password", object{"current_password": rightPassword, "new_password": rightPassword})
	}
	for _, way := range ways {
		if left := guesses(way); left != "299" {
			t.Errorf("after right proofs only, %s are counted for %s", left, way)
		}
	}

	guesser := desk(plain)
	guesser.email = "nobody@example.com"
	refused(t, "the last wrong password", guesser.signsIn(), http.StatusUnauthorized, "invalid_credentials")
	refused(t, "a right password after it", desk(plain).signsIn(), http.StatusTooManyRequests, "rate_limited")
	byPasskey("a passkey after the passwords of a day")
	byProvider("a provider after the passwords of a day")
	inside := desk(plain)
	inside.signedIn()
	arrives("the own password, signed in, after the passwords of a day", inside, inside.signsIn())
	inside.must(http.MethodPut, "/api/v1/me/password", object{"current_password": rightPassword, "new_password": nextPassword})

	s.guessedToday(at("passkey start"), 0)
	thief := desk(holder)
	device.Forged = true
	refused(t, "the last wrong passkey", thief.signs(device, thief.challenge(aloneWithPasskey)), http.StatusUnauthorized, "passkey_refused")
	device.Forged = false
	refused(t, "a right passkey after it", thief.signs(device, thief.challenge(aloneWithPasskey)), http.StatusTooManyRequests, "rate_limited")
	byProvider("a provider after the passkeys of a day")
}

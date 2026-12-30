package app_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/openid/openidtest"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/passkeys/passkeytest"
)

const (
	aloneWithPasskey = "/api/v1/auth/passkey/challenge"
	secondPasskey    = "/api/v1/auth/attempt/passkey/challenge"
	withPasskey      = "/api/v1/auth/attempt/passkey"
	withCode         = "/api/v1/auth/attempt/code"
	addsAPasskey     = "/api/v1/me/passkeys"
)

func (b *browser) step() string {
	b.t.Helper()
	at := read[struct{ Step, Reason string }](b.t, b.must(http.MethodGet, "/api/v1/auth/attempt", nil))
	return strings.TrimSpace(at.Step + " " + at.Reason)
}

func (b *browser) at(want string) {
	b.t.Helper()
	if step := b.step(); step != want {
		b.t.Errorf("the sign-in is at %q, want %q", step, want)
	}
}

func (b *browser) signs(device *passkeytest.Device, options json.RawMessage) answer {
	b.t.Helper()
	device.Count++
	return b.call(http.MethodPost, withPasskey, object{"credential": device.Sign(options)})
}

func (b *browser) afterPassword() *browser {
	b.t.Helper()
	next := b.browser()
	next.userID, next.email = b.userID, b.email
	next.signsIn()
	next.at("second_step")
	return next
}

func (s *scene) nobody(b *browser, name string) {
	s.t.Helper()
	if b.session != "" || b.hasSession() {
		s.t.Errorf("%s signed in", name)
	}
}

func TestPasskeys(t *testing.T) {
	t.Run("sign in", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		for name, spoil := range map[string]func(*passkeytest.Device){
			"another site":                 func(d *passkeytest.Device) { d.Origin = "https://attacker.test" },
			"another port":                 func(d *passkeytest.Device) { d.Origin = publicURL + ":8443" },
			"another scheme":               func(d *passkeytest.Device) { d.Origin = strings.Replace(publicURL, "https", "http", 1) },
			"another relying party":        func(d *passkeytest.Device) { d.RPID = "attacker.test" },
			"another challenge":            func(d *passkeytest.Device) { d.Challenge = strings.Repeat("A", 43) },
			"another key":                  func(d *passkeytest.Device) { d.Forged = true },
			"nobody was checked":           func(d *passkeytest.Device) { d.Unverified = true },
			"the handle of somebody else":  func(d *passkeytest.Device) { d.UserHandle = strings.Repeat("A", 22) },
			"a handle that no account has": func(d *passkeytest.Device) { d.UserHandle = "AAAA" },
		} {
			person := s.person(s.home, "viewer")
			spoiled := person.addsPasskey()
			spoil(spoiled)
			alone, second := s.browser(), person.afterPassword()
			refused(t, name, alone.signs(spoiled, alone.challenge(aloneWithPasskey)), http.StatusUnauthorized, "passkey_refused")
			refused(t, name+" as the second step", second.signs(spoiled, second.challenge(secondPasskey)), http.StatusUnauthorized, "passkey_refused")
			s.nobody(alone, name)
			s.nobody(second, name)
		}
		person := s.person(s.home, "viewer")
		device := person.addsPasskey()
		alone, second := s.browser(), person.afterPassword()
		options := alone.challenge(aloneWithPasskey)
		thief := s.browser()
		refused(t, "the answer in another browser", thief.signs(device, options), http.StatusForbidden, "csrf_token_invalid")
		thief.challenge(aloneWithPasskey)
		refused(t, "the answer to the challenge of another browser", thief.signs(device, options), http.StatusUnauthorized, "passkey_refused")
		attempt := alone.attempt
		if r := alone.signs(device, options); r.StatusCode != http.StatusOK || !alone.hasSession() {
			t.Errorf("a passkey alone = %d %s", r.StatusCode, r.body)
		}
		thief.attempt = attempt
		refused(t, "a used challenge", thief.signs(device, options), http.StatusConflict, "sign_in_stopped")
		if r := second.signs(device, second.challenge(secondPasskey)); r.StatusCode != http.StatusOK || !second.hasSession() {
			t.Errorf("a passkey as the second step = %d %s", r.StatusCode, r.body)
		}

		other := s.person(s.home, "viewer")
		another := other.addsPasskey()
		second = person.afterPassword()
		refused(t, "the passkey of another account", second.signs(another, second.challenge(secondPasskey)), http.StatusUnauthorized, "passkey_refused")
		another.UserHandle = read[struct{ User struct{ ID string } }](t, answer{body: string(person.challenge(addsAPasskey + "/challenge"))}).User.ID
		refused(t, "the passkey of another account with the right handle", second.signs(another, second.challenge(secondPasskey)), http.StatusUnauthorized, "passkey_refused")
		s.nobody(second, "the passkey of another account")
	})

	t.Run("a copy", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		device := s.person(s.home, "viewer").addsPasskey()
		sign := func(count uint32) answer {
			b := s.browser()
			options := b.challenge(aloneWithPasskey)
			device.Count = count
			return b.call(http.MethodPost, withPasskey, object{"credential": device.Sign(options)})
		}
		if r := sign(7); r.StatusCode != http.StatusOK {
			t.Fatalf("a passkey that counts = %d %s", r.StatusCode, r.body)
		}
		for _, count := range []uint32{7, 6, 0} {
			refused(t, "a counter that does not advance", sign(count), http.StatusUnauthorized, "passkey_refused")
		}
		if !strings.Contains(s.logs.String(), "may have been copied") {
			t.Error("the operator does not learn about it")
		}
		browsers, credentials := []*browser{s.browser(), s.browser(), s.browser()}, make([]object, 3)
		device.Count = 8
		for i, b := range browsers {
			credentials[i] = object{"credential": device.Sign(b.challenge(aloneWithPasskey))}
		}
		statuses := make([]int, len(browsers))
		s.atOnce(len(browsers), func(i int) { statuses[i] = browsers[i].call(http.MethodPost, withPasskey, credentials[i]).StatusCode })
		if slices.Sort(statuses); !slices.Equal(statuses, []int{http.StatusOK, http.StatusUnauthorized, http.StatusUnauthorized}) {
			t.Errorf("one counter three times at the same moment: %v", statuses)
		}
	})

	t.Run("adding one", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		person := s.person(s.home, "viewer")
		creates := func(b *browser, device *passkeytest.Device) object {
			return object{"name": "Key", "credential": device.Create(b.challenge(addsAPasskey + "/challenge"))}
		}
		for name, spoiled := range map[string]passkeytest.Device{
			"another site": {Origin: "https://attacker.test"}, "another relying party": {RPID: "attacker.test"},
			"another challenge": {Challenge: strings.Repeat("A", 43)}, "nobody was checked": {Unverified: true},
		} {
			device := passkeytest.New(t, publicURL)
			device.RPID, device.Challenge, device.Unverified = spoiled.RPID, spoiled.Challenge, spoiled.Unverified
			if spoiled.Origin != "" {
				device.Origin = spoiled.Origin
			}
			refused(t, name, person.call(http.MethodPost, addsAPasskey, creates(person, device)), http.StatusUnprocessableEntity, "validation_failed")
		}
		sent := creates(person, passkeytest.New(t, publicURL))
		refused(t, "the answer in another session", person.alsoSignedIn().call(http.MethodPost, addsAPasskey, sent), http.StatusConflict, "setup_stopped")
		s.run(`UPDATE sign_in_method_setups SET expires_at = now() - interval '1 second'`)
		refused(t, "an answer that came too late", person.call(http.MethodPost, addsAPasskey, sent), http.StatusConflict, "setup_stopped")
		sent = creates(person, passkeytest.New(t, publicURL))
		person.must(http.MethodPost, addsAPasskey, sent)
		refused(t, "the same answer again", person.call(http.MethodPost, addsAPasskey, sent), http.StatusConflict, "setup_stopped")
	})
}

func TestSecondStep(t *testing.T) {
	t.Parallel()
	s := populate(t)
	person := s.person(s.home, "viewer")
	codes := person.addApp()
	use := func(b *browser, method, value string) answer {
		return b.call(http.MethodPost, withCode, object{"method": method, "code": value})
	}

	waiting := person.afterPassword()
	refused(t, "a code without a sign-in", use(s.browser(), "recovery_code", codes[0]), http.StatusForbidden, "csrf_token_invalid")
	refused(t, "making an account in place of the second step", waiting.call(http.MethodPost, "/api/v1/auth/attempt/register", object{"name": "Thief"}), http.StatusConflict, "sign_in_stopped")
	refused(t, "the password as the second step", use(waiting, "password", rightPassword), http.StatusUnprocessableEntity, "validation_failed")
	waiting.session = waiting.attempt
	refused(t, "the sign-in as a session", waiting.call(http.MethodGet, "/api/v1/me", nil), http.StatusUnauthorized, "unauthenticated")
	waiting.session = ""
	s.run(`UPDATE sign_in_attempts SET expires_at = now() - interval '1 second'`)
	refused(t, "a sign-in that took too long", use(waiting, "recovery_code", codes[0]), http.StatusConflict, "sign_in_stopped")
	waiting.at("none")

	ready := s.visitor(s.route("GET /api/v1/auth/providers/{provider}/callback"), "")
	ready.connected(person, ready.values["provider"])
	ready.must(http.MethodGet, ready.leave(object{}), nil)
	ready.at("second_step")
	s.nobody(ready.browser, "a provider without the second step")
	s.operator.must(http.MethodPatch, "/api/v1/admin/sign-in-providers/"+ready.values["provider"], object{"enabled": false})
	refused(t, "the second step after the provider was turned off", use(ready.browser, "recovery_code", codes[0]), http.StatusConflict, "sign_in_stopped")
	s.operator.must(http.MethodPatch, "/api/v1/admin/sign-in-providers/"+ready.values["provider"], object{"enabled": true})

	ready.must(http.MethodGet, ready.leave(object{}), nil)
	if r := use(ready.browser, "recovery_code", codes[0]); r.StatusCode != http.StatusOK || !ready.hasSession() {
		t.Fatalf("a recovery code = %d %s", r.StatusCode, r.body)
	}
	refused(t, "a provider that does not say when the person signed in, with a new second step", ready.call(http.MethodPost, "/api/v1/me/recovery-codes", nil), http.StatusForbidden, "recent_sign_in_required")
}

func TestSignInAtAProvider(t *testing.T) {
	t.Run("belongs to one browser and works once", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		starts := func() *visitor { return s.visitor(s.route("GET /api/v1/auth/providers/{provider}/callback"), "") }
		attacker := starts()
		attacker.connected(s.person(s.home, "viewer"), attacker.values["provider"])
		back := attacker.leave(object{})
		stranger, victim := s.browser(), s.person(s.home, "viewer")
		own := victim.session
		for name, b := range map[string]*browser{"a browser that did not start": stranger, "somebody who is signed in": victim} {
			b.must(http.MethodGet, back, nil)
			if name == "somebody who is signed in" && b.session != own {
				t.Error("a link of an attacker replaced the session")
			}
		}
		s.nobody(stranger, "the link of an attacker")

		s.idp.AcceptCodesAgain()
		copied := s.browser()
		copied.attempt = attacker.attempt
		attacker.must(http.MethodGet, back, nil)
		if !attacker.hasSession() {
			t.Error("the browser that started is not signed in")
		}
		copied.must(http.MethodGet, back, nil)
		s.nobody(copied, "the second use of an answer")

		browser := starts()
		browser.connected(s.person(s.home, "viewer"), browser.values["provider"])
		for name, spoil := range map[string]func(url.Values){
			"without a state":             func(q url.Values) { q.Del("state") },
			"with another state":          func(q url.Values) { q.Set("state", strings.Repeat("A", 43)) },
			"of another provider":         func(q url.Values) { q.Set("iss", "https://attacker.test") },
			"with a code of someone else": func(q url.Values) { q.Set("code", "another-code") },
			"with an error":               func(q url.Values) { q.Set("error", "server_error") },
			"that was cancelled":          func(q url.Values) { q.Set("error", "access_denied") },
		} {
			address, err := url.Parse(browser.leave(object{}))
			if err != nil {
				t.Fatal(err)
			}
			query := address.Query()
			spoil(query)
			browser.must(http.MethodGet, address.Path+"?"+query.Encode(), nil)
			s.nobody(browser.browser, "an answer "+name)
			if want := map[bool]string{true: "refused cancelled", false: "refused provider_failed"}[name == "that was cancelled"]; !strings.Contains(name, "state") {
				browser.at(want)
			}
		}
		moved := strings.Replace(browser.leave(object{}), browser.values["provider"], s.provider(), 1)
		browser.must(http.MethodGet, moved, nil)
		s.nobody(browser.browser, "an answer at the address of another provider")
		late := browser.leave(object{})
		s.run(`UPDATE sign_in_attempts SET expires_at = now() - interval '1 second'`)
		browser.must(http.MethodGet, late, nil)
		s.nobody(browser.browser, "an answer that came too late")
		for claim, value := range map[string]any{"aud": "another-client", "iss": "https://attacker.test", "nonce": "replayed", "exp": 1, "sub": "person\x00"} {
			s.idp.Tamper(func(c openidtest.Claims) { c[claim] = value })
			browser.must(http.MethodGet, browser.leave(object{}), nil)
			browser.at("refused provider_failed")
			s.nobody(browser.browser, "a forged "+claim)
		}
	})

	t.Run("a statement of the provider gives no right", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		v := s.visitor(s.route("GET /api/v1/auth/providers/{provider}/callback"), "")
		owner := s.person(s.home, authz.RoleOwner)
		as := func(email string, verified bool) {
			s.idp.SignInAs(openidtest.Claims{
				"sub": unique("subject"), "email": email, "email_verified": verified, "name": "Thief", "groups": []string{"owner", "admin"}, "roles": []string{"instance-admin"},
			})
		}
		before := s.state(s.owner, "users", "memberships", "user_identities")
		as(owner.email, true)
		v.must(http.MethodGet, v.leave(object{}), nil)
		v.at("refused not_connected")
		invited := unique("invited") + "@example.com"
		held := v.invitation(invited)
		as("another@example.com", true)
		v.must(http.MethodGet, v.leave(object{"invitation": held}), nil)
		v.at("refused not_connected")
		as(invited, false)
		v.must(http.MethodGet, v.leave(object{"invitation": held}), nil)
		v.at("refused email_unverified")
		s.nobody(v.browser, "an address that a provider names")
		if after := s.state(s.owner, "users", "memberships", "user_identities"); after != before {
			t.Errorf("a statement of a provider changed\n%s", difference(before, after))
		}
		as(invited, true)
		v.must(http.MethodGet, v.leave(object{"invitation": held}), nil)
		v.at("register")
		v.must(http.MethodPost, "/api/v1/auth/attempt/register", object{"name": "Invited"})
		if role := s.value(`SELECT r.key || ' ' || u.instance_admin FROM users u JOIN memberships m ON m.user_id = u.id JOIN roles r ON r.id = m.role_id WHERE u.email = $1`, invited); role != "viewer false" {
			t.Errorf("the invited person is %s, want the role of the invitation", role)
		}
	})

	t.Run("connecting", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		route := s.route("POST /api/v1/me/providers/{provider}/connect")
		v := s.visitor(route, "viewer")
		starts := func() string {
			return s.idp.Authorize(t, read[struct{ Address string }](t, v.must(http.MethodPost, v.path(route), nil)).Address).RequestURI()
		}
		other := s.person(s.home, "viewer")
		v.connected(other, v.values["provider"])
		v.must(http.MethodGet, starts(), nil)
		v.at("refused connected_elsewhere")
		s.idp.SignInAs(openidtest.Claims{"sub": unique("subject"), "email": v.email, "email_verified": true, "name": v.name})
		back := starts()
		s.run(`DELETE FROM sessions WHERE user_id = $1`, v.userID)
		v.session = other.session
		v.must(http.MethodGet, back, nil)
		if got := s.value(`SELECT count(*)::text FROM user_identities WHERE provider_id = $1`, v.values["provider"]); got != "1" {
			t.Errorf("%s connections after the session that asked for it had ended", got)
		}
	})
}

func TestTheOnlyWayInStays(t *testing.T) {
	t.Parallel()
	s := populate(t)
	v := s.visitor(s.route("DELETE /api/v1/me/providers/{provider}"), "viewer")
	provider := "/api/v1/me/providers/" + v.values["provider"]
	v.connected(v.browser, v.values["provider"])
	s.run(`UPDATE users SET password_hash = NULL, password_changed_at = NULL WHERE id = $1`, v.userID)
	refused(t, "the only provider", v.call(http.MethodDelete, provider, nil), http.StatusConflict, "last_sign_in_method")
	s.run(`UPDATE users SET instance_admin = true WHERE id = $1`, v.userID)
	administers := "/api/v1/admin/sign-in-providers/" + v.values["provider"]
	refused(t, "turning off the own only provider", v.call(http.MethodPatch, administers, object{"enabled": false}), http.StatusConflict, "last_sign_in_method")
	refused(t, "deleting the own only provider", v.call(http.MethodDelete, administers, nil), http.StatusConflict, "last_sign_in_method")

	v.addPasskey()
	v.must(http.MethodDelete, provider, nil)
	passkey := addsAPasskey + "/" + v.values["passkey"]
	refused(t, "the only passkey", v.call(http.MethodDelete, passkey, nil), http.StatusConflict, "last_sign_in_method")
	v.must(http.MethodPut, "/api/v1/me/password", object{"current_password": "", "new_password": nextPassword})
	v.must(http.MethodDelete, passkey, nil)
	if left := s.value(`SELECT count(*)::text FROM recovery_codes WHERE user_id = $1`, v.userID); left != "0" {
		t.Errorf("%s recovery codes are left without a second step", left)
	}
}

func TestInvitationsStopWorking(t *testing.T) {
	t.Parallel()
	s := populate(t)
	org := "/api/v1/orgs/" + s.home.slug
	for name, stop := range map[string]func(inviter *browser, id, email string){
		"revoked": func(inviter *browser, id, _ string) { inviter.must(http.MethodDelete, org+"/invitations/"+id, nil) },
		"expired": func(_ *browser, id, _ string) {
			s.run(`UPDATE invitations SET expires_at = now() - interval '1 second' WHERE id = $1`, id)
		},
		"made again": func(inviter *browser, _, email string) {
			inviter.must(http.MethodPost, org+"/invitations", object{"email": email, "role_id": s.roleID("viewer")})
		},
		"the inviter left":           func(inviter *browser, _, _ string) { inviter.must(http.MethodDelete, org+"/membership", nil) },
		"the inviter lost the right": func(inviter *browser, _, _ string) { s.give(s.home, inviter.userID, s.roleID("viewer")) },
	} {
		inviter := s.person(s.home, authz.RoleOwner)
		email := strings.ToLower(unique("invited")) + "@example.com"
		made := read[struct{ ID, Link string }](t, inviter.must(http.MethodPost, org+"/invitations", object{"email": email, "role_id": s.roleID("viewer")}))
		_, held, _ := strings.Cut(made.Link, "#")
		if held == "" || strings.Contains(strings.TrimSuffix(made.Link, "#"+held), held) {
			t.Fatalf("the link %q does not keep its secret behind the #", made.Link)
		}
		guest := s.browser()
		guest.must(http.MethodPost, "/api/v1/auth/invitations/preview", object{"token": held})
		stop(inviter, made.ID, email)
		refused(t, name+": preview", guest.call(http.MethodPost, "/api/v1/auth/invitations/preview", object{"token": held}), http.StatusNotFound, "invitation_invalid")
		refused(t, name+": register", guest.call(http.MethodPost, "/api/v1/auth/invitations/register", object{"token": held, "name": "Guest", "password": rightPassword}), http.StatusNotFound, "invitation_invalid")
		s.nobody(guest, name)
	}

	v := s.visitor(s.route("POST /api/v1/orgs/{org}/invitations"), authz.RoleOwner)
	email := strings.ToLower(unique("invited")) + "@example.com"
	held := v.invitation(email)
	refused(t, "an invitation of somebody else", s.person(s.other, "viewer").call(http.MethodPost, "/api/v1/invitations/accept", object{"token": held}), http.StatusForbidden, "invitation_for_another_email")
	guests := []*browser{s.browser(), s.browser()}
	statuses := make([]int, len(guests))
	s.atOnce(len(guests), func(i int) {
		statuses[i] = guests[i].call(http.MethodPost, "/api/v1/auth/invitations/register", object{"token": held, "name": "Guest", "password": rightPassword}).StatusCode
	})
	if slices.Sort(statuses); statuses[0] != http.StatusOK || statuses[1] < http.StatusBadRequest {
		t.Errorf("one invitation twice at the same moment: %v", statuses)
	}
	if got := s.value(`SELECT count(*)::text FROM memberships m JOIN users u ON u.id = m.user_id WHERE u.email = $1`, email); got != "1" {
		t.Errorf("%s memberships from one invitation", got)
	}
}

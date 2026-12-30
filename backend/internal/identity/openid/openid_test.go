package openid

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"

	"github.com/LunarLabsLLC/Ark/backend/internal/identity/openid/openidtest"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/egress"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
)

const redirectURL = "https://ark.test/api/v1/auth/providers/one/callback"

type setup struct {
	*openidtest.Provider
	t      *testing.T
	client *Client
}

func start(t *testing.T) setup {
	t.Helper()
	idp := openidtest.Start(t)
	return setup{Provider: idp, t: t, client: New(egress.NewClient(idp.Network(), egress.Rules{}))}
}

func (s setup) provider() Provider {
	return Provider{Issuer: s.Issuer, ClientID: openidtest.ClientID, ClientSecret: secret.New(openidtest.ClientSecret), RedirectURL: redirectURL}
}

func (s setup) authorize(proof Proof) url.Values {
	s.t.Helper()
	address, err := s.client.AuthorizationURL(s.t.Context(), s.provider(), proof)
	if err != nil {
		s.t.Fatal(err)
	}
	return s.Authorize(s.t, address).Query()
}

func (s setup) finish(proof Proof, answer url.Values) (Identity, error) {
	return s.client.Finish(s.t.Context(), s.provider(), proof, answer)
}

func (s setup) signIn() (Identity, error) {
	s.t.Helper()
	proof := ProofFor(rand.Text())
	return s.finish(proof, s.authorize(proof))
}

func (s setup) works() {
	s.t.Helper()
	if _, err := s.signIn(); err != nil {
		s.t.Errorf("a correct sign-in fails: %v", err)
	}
}

func (s setup) refuses(because string) {
	s.t.Helper()
	if identity, err := s.signIn(); err == nil || !strings.Contains(reasons(err), because) {
		s.t.Errorf("signed in as %+v with error %v, want one with %q", identity, err, because)
	}
}

func reasons(err error) string {
	var all []string
	for ; err != nil; err = errors.Unwrap(err) {
		all = append(all, err.Error())
	}
	return strings.Join(all, ": ")
}

func TestSignInReadsTheIdentity(t *testing.T) {
	t.Parallel()
	s := start(t)
	got, err := s.signIn()
	if want := (Identity{Subject: "person-1", Email: "mira@provider.test", Name: "Mira", AuthenticatedAt: time.Unix(0, 0)}); err != nil || got != want {
		t.Errorf("identity = %+v %v, want %+v", got, err, want)
	}
}

func TestForgedIDTokensAreRefused(t *testing.T) {
	t.Parallel()
	for name, attack := range map[string]struct {
		tamper  func(openidtest.Claims)
		because string
	}{
		"of another client":            {func(c openidtest.Claims) { c["aud"] = "another-client" }, "audience"},
		"of several clients":           {func(c openidtest.Claims) { c["aud"] = []string{openidtest.ClientID, "another-client"} }, "another client"},
		"given to another client":      {func(c openidtest.Claims) { c["azp"] = "another-client" }, "another client"},
		"of another issuer":            {func(c openidtest.Claims) { c["iss"] = "https://attacker.test" }, "different provider"},
		"that expired":                 {func(c openidtest.Claims) { c["exp"] = time.Now().Add(-time.Second).Unix() }, "expired"},
		"without an expiry":            {func(c openidtest.Claims) { delete(c, "exp") }, "expired"},
		"of the future":                {func(c openidtest.Claims) { c["nbf"] = time.Now().Add(time.Hour).Unix() }, "before the nbf"},
		"without a nonce":              {func(c openidtest.Claims) { delete(c, "nonce") }, "another sign-in"},
		"with another nonce":           {func(c openidtest.Claims) { c["nonce"] = "a-nonce-of-the-attacker" }, "another sign-in"},
		"without a subject":            {func(c openidtest.Claims) { delete(c, "sub") }, "no usable subject"},
		"with an endless subject":      {func(c openidtest.Claims) { c["sub"] = strings.Repeat("x", 256) }, "no usable subject"},
		"with a null character":        {func(c openidtest.Claims) { c["sub"] = "person\x00-1" }, "no usable subject"},
		"with half a character":        {func(c openidtest.Claims) { c["sub"] = "person\uFFFD" }, "no usable subject"},
		"with a party that is no text": {func(c openidtest.Claims) { c["azp"] = 7 }, "another client"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := start(t)
			s.Tamper(attack.tamper)
			s.refuses(attack.because)
			s.Tamper(nil)
			s.works()
		})
	}
}

func TestOnlyTrueMeansVerified(t *testing.T) {
	t.Parallel()
	s := start(t)
	for _, flag := range []any{"true", "false", "", 1, nil, []bool{true}, openidtest.Claims{"value": true}, false} {
		s.Tamper(func(c openidtest.Claims) { c["email_verified"] = flag })
		if got, err := s.signIn(); err != nil || got.Email != "" || got.Subject != "person-1" {
			t.Errorf("email_verified %#v = %+v %v", flag, got, err)
		}
	}
	s.Tamper(func(c openidtest.Claims) { delete(c, "email_verified") })
	if got, err := s.signIn(); err != nil || got.Email != "" {
		t.Errorf("without email_verified = %+v %v", got, err)
	}
	s.Tamper(func(c openidtest.Claims) { c["email"], c["name"] = 1, []string{"Mira"} })
	if got, err := s.signIn(); err != nil || got.Email != "" || got.Name != "" {
		t.Errorf("claims of the wrong type = %+v %v", got, err)
	}
}

func TestWhenThePersonSignedInAtTheProvider(t *testing.T) {
	t.Parallel()
	s := start(t)
	if got, err := s.signIn(); err != nil || got.AuthenticatedAt.Unix() != 0 {
		t.Errorf("without auth_time = %+v %v", got, err)
	}
	earlier, longAgo := time.Now().Add(-2*time.Hour).Unix(), time.Unix(0, 0).Unix()
	for _, c := range []struct {
		stated any
		want   int64
	}{
		{earlier, earlier}, {float64(earlier) + 0.5, earlier}, {"1", longAgo}, {nil, longAgo}, {-5, longAgo}, {1e300, longAgo},
		{time.Now().Add(time.Hour).Unix(), longAgo}, {time.Now().UnixMilli(), longAgo},
	} {
		s.Tamper(func(claims openidtest.Claims) { claims["auth_time"] = c.stated })
		if got, err := s.signIn(); err != nil || got.AuthenticatedAt.Unix() != c.want {
			t.Errorf("auth_time %v = %v %v, want %d", c.stated, got.AuthenticatedAt, err, c.want)
		}
	}
	s.Tamper(func(claims openidtest.Claims) { claims["auth_time"] = time.Now().Add(time.Minute).Unix() })
	if got, err := s.signIn(); err != nil || time.Since(got.AuthenticatedAt).Abs() > 10*time.Second {
		t.Errorf("a clock that is a minute ahead = %+v %v", got, err)
	}
}

func TestClaimsAreSpelledExactly(t *testing.T) {
	t.Parallel()
	s := start(t)
	adds := func(claim string) {
		s.SignWith(func(payload []byte) string {
			return s.Keys()[0].Sign([]byte(strings.TrimSuffix(string(payload), "}") + "," + claim + "}"))
		})
	}
	for _, claim := range []string{
		`"SUB":"victim"`, `"Sub":"person-1"`, `"\u017Fub":"victim"`, `"ISS":"` + s.Issuer + `"`, `"AUD":"` + openidtest.ClientID + `"`,
		`"Exp":9999999999`, `"NONCE":"another"`, `"AZP":"` + openidtest.ClientID + `"`,
	} {
		adds(claim)
		s.refuses("misspelled")
	}
	s.SignInAs(openidtest.Claims{"sub": "person-1", "email": "thief@provider.test", "email_verified": false, "name": "Mira"})
	adds(`"EMAIL_VERIFIED":true,"Email":"victim@provider.test","NAME":"Victim"`)
	want := Identity{Subject: "person-1", Name: "Mira", AuthenticatedAt: time.Unix(0, 0)}
	if got, err := s.signIn(); err != nil || got != want {
		t.Errorf("identity = %+v %v, want %+v", got, err, want)
	}
}

func TestSeveralAudiencesNeedTheAuthorizedParty(t *testing.T) {
	t.Parallel()
	s := start(t)
	s.Tamper(func(c openidtest.Claims) {
		c["aud"], c["azp"] = []string{openidtest.ClientID, "another-client"}, openidtest.ClientID
	})
	s.works()
}

func TestOnlyPublishedSignaturesCount(t *testing.T) {
	t.Parallel()
	stranger := openidtest.NewKey(t, "first")
	encode := base64.RawURLEncoding.EncodeToString
	for name, sign := range map[string]func(s setup) func([]byte) string{
		"no signature": func(setup) func([]byte) string {
			return func(payload []byte) string {
				return encode([]byte(`{"alg":"none","typ":"JWT"}`)) + "." + encode(payload) + "."
			}
		},
		"the client secret as key": func(setup) func([]byte) string {
			return func(payload []byte) string {
				return openidtest.Sign(jose.HS256, []byte(openidtest.ClientSecret), payload)
			}
		},
		"the public key as shared secret": func(s setup) func([]byte) string {
			public := s.Keys()[0].Public()
			raw, err := public.MarshalJSON()
			if err != nil {
				t.Fatal(err)
			}
			return func(payload []byte) string { return openidtest.Sign(jose.HS256, raw, payload) }
		},
		"another key with the same ID": func(setup) func([]byte) string { return stranger.Sign },
		"a changed payload": func(s setup) func([]byte) string {
			return func(payload []byte) string {
				parts := strings.Split(s.Keys()[0].Sign(payload), ".")
				parts[1] = encode([]byte(strings.Replace(string(payload), "person-1", "person-2", 1)))
				return strings.Join(parts, ".")
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := start(t)
			s.SignWith(sign(s))
			s.refuses("")
			s.SignWith(nil)
			s.works()
		})
	}
}

func TestAlgorithmsNobodyMayUse(t *testing.T) {
	t.Parallel()
	for _, algorithm := range []string{"none", "HS256"} {
		s := start(t)
		s.Describe("id_token_signing_alg_values_supported", []string{algorithm, "ES256"})
		s.SignWith(func(payload []byte) string {
			if algorithm == "none" {
				encode := base64.RawURLEncoding.EncodeToString
				return encode([]byte(`{"alg":"none"}`)) + "." + encode(payload) + "."
			}
			return openidtest.Sign(jose.HS256, []byte(openidtest.ClientSecret), payload)
		})
		s.refuses("")
	}
}

func TestAnIDTokenWorksForItsOwnSignInOnly(t *testing.T) {
	t.Parallel()
	s := start(t)
	var stolen string
	s.SignWith(func(payload []byte) string {
		stolen = s.Keys()[0].Sign(payload)
		return stolen
	})
	s.works()
	s.SignWith(func([]byte) string { return stolen })
	s.refuses("another sign-in")
}

func TestACodeWorksInItsOwnSignInOnly(t *testing.T) {
	t.Parallel()
	s := start(t)
	attacker, victim := ProofFor("attacker"), ProofFor("victim")
	injected := s.authorize(victim)
	injected.Set("code", s.authorize(attacker).Get("code"))
	if identity, err := s.finish(victim, injected); err == nil || !strings.Contains(reasons(err), "invalid_grant") {
		t.Errorf("a code of someone else signed in as %+v: %v", identity, err)
	}
}

func TestProofsBelongToOneBrowser(t *testing.T) {
	t.Parallel()
	one, other := ProofFor("one"), ProofFor("other")
	if one != ProofFor("one") || one.State == other.State || one.Nonce == other.Nonce || one.Verifier == other.Verifier {
		t.Error("proofs do not follow the browser's secret")
	}
	if one.State == one.Nonce || one.Nonce == one.Verifier || one.State == one.Verifier || strings.Contains(one.State+one.Nonce, "one") {
		t.Error("state and nonce give the verifier or the secret away")
	}
	if !one.Started(one.State) || one.Started(other.State) || one.Started("") {
		t.Error("the state does not prove who started")
	}
}

func TestAnswersNameTheirProvider(t *testing.T) {
	t.Parallel()
	s := start(t)
	proof := ProofFor("browser")
	answer := s.authorize(proof)
	answer.Set("iss", "https://attacker.test")
	if _, err := s.finish(proof, answer); err == nil || !strings.Contains(err.Error(), "another issuer") {
		t.Errorf("an answer of another provider: %v", err)
	}
	answer = s.authorize(proof)
	answer.Del("iss")
	if _, err := s.finish(proof, answer); err != nil {
		t.Errorf("a provider that does not promise iss: %v", err)
	}
	strict := start(t)
	strict.Describe("authorization_response_iss_parameter_supported", true)
	strict.works()
	answer = strict.authorize(proof)
	answer.Del("iss")
	if _, err := strict.finish(proof, answer); err == nil {
		t.Error("a missing iss passed although the provider promises one")
	}
}

func TestErrorsOfTheProvider(t *testing.T) {
	t.Parallel()
	s := start(t)
	proof := ProofFor("browser")
	if _, err := s.finish(proof, url.Values{"error": {"access_denied"}}); !errors.Is(err, ErrCancelled) {
		t.Errorf("access_denied = %v", err)
	}
	long := strings.Repeat("x", 5000)
	if _, err := s.finish(proof, url.Values{"error": {long}}); err == nil || errors.Is(err, ErrCancelled) || strings.Contains(err.Error(), "xx") {
		t.Errorf("another error = %v", err)
	}
	s.RefuseWith("invalid_client")
	_, err := s.signIn()
	if err == nil || strings.Contains(err.Error(), openidtest.ClientSecret) || strings.Contains(err.Error(), "text of the provider") {
		t.Errorf("a refused client = %v", err)
	}
}

func TestKeysAreCachedAndRotate(t *testing.T) {
	t.Parallel()
	s := start(t)
	first, second := s.Keys()[0], openidtest.NewKey(t, "second")
	for range 3 {
		s.works()
	}
	if n := s.KeyReads(); n != 1 {
		t.Errorf("the keys were read %d times for 3 sign-ins", n)
	}
	s.Publish(first, second)
	s.works()
	if n := s.KeyReads(); n != 2 {
		t.Errorf("the keys were read %d times after a rotation, want 2", n)
	}
	s.Publish(second)
	s.SignWith(first.Sign)
	s.works()
	clear(s.client.known)
	s.refuses("")
	s.SignWith(nil)
	s.works()
}

func TestDiscoveryIsStrict(t *testing.T) {
	t.Parallel()
	for name, broken := range map[string]struct {
		field   string
		value   any
		because string
	}{
		"another issuer":             {"issuer", "https://attacker.test", "issuer"},
		"a token endpoint over http": {"token_endpoint", "http://attacker.test/token", "endpoints"},
		"keys over http":             {"jwks_uri", "http://attacker.test/keys", "endpoints"},
		"a script to go to":          {"authorization_endpoint", "javascript:alert(1)", "endpoints"},
		"no token endpoint":          {"token_endpoint", "", "endpoints"},
		"only plain challenges":      {"code_challenge_methods_supported", []string{"plain"}, "PKCE"},
		"unknown authentication":     {"token_endpoint_auth_methods_supported", []string{"private_key_jwt"}, "client authentication"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := start(t)
			s.Describe(broken.field, broken.value)
			if address, err := s.client.AuthorizationURL(t.Context(), s.provider(), ProofFor("x")); err == nil || !strings.Contains(reasons(err), broken.because) {
				t.Errorf("AuthorizationURL = %q %v", address, err)
			}
			if err := s.client.Test(t.Context(), s.provider()); err == nil || !strings.Contains(reasons(err), broken.because) {
				t.Errorf("Test = %v", err)
			}
		})
	}
}

func TestClientAuthenticationFollowsTheProvider(t *testing.T) {
	t.Parallel()
	for _, methods := range [][]string{{"client_secret_post"}, {"client_secret_basic"}, {"private_key_jwt", "client_secret_post"}} {
		s := start(t)
		s.Describe("token_endpoint_auth_methods_supported", methods)
		s.works()
	}
}

func TestValidIssuer(t *testing.T) {
	t.Parallel()
	for issuer, want := range map[string]bool{
		"https://id.example.com": true, "https://id.example.com/": true, "https://id.example.com/realms/main": true, "https://id.internal:8443": true,

		"http://id.example.com": false, "http://127.0.0.1:9000": false, "https://me:secret@id.example.com": false, "https://id.example.com?x=1": false,
		"https://id.example.com?": false, "https://id.example.com#x": false, "https://id.example.com#": false, "id.example.com": false, "": false,
		"file:///etc/passwd": false, "https://" + strings.Repeat("a", 300) + ".test": false,
	} {
		if got := ValidIssuer(issuer); got != want {
			t.Errorf("ValidIssuer(%q) = %t, want %t", issuer, got, want)
		}
	}
}

func TestTryingAProvider(t *testing.T) {
	t.Parallel()
	s := start(t)
	fails := func(name string, p Provider, because string) {
		t.Helper()
		if err := s.client.Test(t.Context(), p); err == nil || !strings.Contains(err.Error(), because) || strings.Contains(reasons(err), openidtest.ClientSecret) {
			t.Errorf("%s: %v, want %q", name, err, because)
		}
	}
	if err := s.client.Test(t.Context(), s.provider()); err != nil {
		t.Errorf("a working provider: %v", err)
	}
	wrong := s.provider()
	wrong.ClientSecret = secret.New("wrong")
	fails("a wrong secret", wrong, "refused the client")
	s.RefuseWith("invalid_request")
	fails("an unclear answer", s.provider(), "refused the client")
	s.RefuseWith("")
	s.Publish()
	fails("no keys", s.provider(), "no usable keys")
	missing := s.provider()
	missing.Issuer += "/realms/none"
	fails("no such provider", missing, "read the discovery document")
}

func TestAProviderWithSeveralHosts(t *testing.T) {
	t.Parallel()
	s := start(t)
	private, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	s.PublishAlso(jose.JSONWebKey{Key: private.Public(), KeyID: "rsa", Algorithm: "RS256", Use: "sig"})
	s.SignWith(func(payload []byte) string {
		return openidtest.Sign(jose.RS256, jose.JSONWebKey{Key: private, KeyID: "rsa"}, payload)
	})
	for field, value := range map[string]any{
		"token_endpoint": openidtest.IssuerNamed("oauth2") + "/token", "jwks_uri": openidtest.IssuerNamed("www") + "/keys",
		"id_token_signing_alg_values_supported": []string{"RS256"}, "code_challenge_methods_supported": []string{"plain", "S256"},
		"token_endpoint_auth_methods_supported": []string{"client_secret_post", "client_secret_basic"}, "authorization_response_iss_parameter_supported": true,
	} {
		s.Describe(field, value)
	}
	s.Tamper(func(c openidtest.Claims) { c["iss"] = s.Issuer })
	s.works()
	s.Tamper(func(c openidtest.Claims) { c["iss"] = s.Issuer + ".attacker.test" })
	s.refuses("different provider")
}

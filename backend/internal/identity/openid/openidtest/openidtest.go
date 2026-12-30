package openidtest

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/egress"
)

const (
	ClientID     = "ark-at-test"
	ClientSecret = "provider-client-secret-for-tests"
)

type Claims = map[string]any

type Provider struct {
	Issuer string

	mu         sync.Mutex
	server     *httptest.Server
	keys       []*Key
	extra      []jose.JSONWebKey
	keyReads   int
	grants     map[string]grant
	person     Claims
	tamper     func(Claims)
	sign       func(payload []byte) string
	discovery  Claims
	refused    string
	reusable   bool
	redirectTo string
	before     func()
}

type grant struct {
	challenge, nonce, redirect string
}

type Key struct {
	ID      string
	Private *ecdsa.PrivateKey
}

func NewKey(t *testing.T, id string) *Key {
	t.Helper()
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return &Key{ID: id, Private: private}
}

func (k *Key) Public() jose.JSONWebKey {
	return jose.JSONWebKey{Key: k.Private.Public(), KeyID: k.ID, Algorithm: string(jose.ES256), Use: "sig"}
}

func Start(t *testing.T) *Provider {
	t.Helper()
	p := &Provider{grants: map[string]grant{}, keys: []*Key{NewKey(t, "first")}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/openid-configuration", p.serveDiscovery)
	mux.HandleFunc("GET /keys", p.serveKeys)
	mux.HandleFunc("POST /token", p.serveToken)
	p.server = httptest.NewTLSServer(mux)
	p.server.Config.ErrorLog = log.New(io.Discard, "", 0)
	t.Cleanup(p.server.Close)
	p.Issuer = IssuerNamed("provider")
	p.discovery = Claims{
		"id_token_signing_alg_values_supported": []string{"ES256"}, "code_challenge_methods_supported": []string{"S256"},
	}
	p.SignInAs(Claims{"sub": "person-1", "email": "mira@provider.test", "email_verified": true, "name": "Mira"})
	return p
}

func IssuerNamed(name string) string { return "https://" + name + ".example.com" }

func (p *Provider) Network() egress.Network {
	roots := x509.NewCertPool()
	roots.AddCert(p.server.Certificate())
	return egress.Network{
		Lookup: func(_ context.Context, host string) ([]netip.Addr, error) {
			if host == "" {
				return nil, errors.New("no such host")
			}
			return []netip.Addr{netip.MustParseAddr("93.184.215.14")}, nil
		},
		Dial: func(ctx context.Context, _ netip.AddrPort) (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, "tcp", p.server.Listener.Addr().String())
		},
		Own:   func() ([]net.Addr, error) { return nil, nil },
		Roots: roots,
	}
}

func (p *Provider) change(f func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	f()
}

func (p *Provider) SignInAs(person Claims)                 { p.change(func() { p.person = person }) }
func (p *Provider) SignedIn() (person Claims)              { p.change(func() { person = p.person }); return person }
func (p *Provider) Tamper(f func(Claims))                  { p.change(func() { p.tamper = f }) }
func (p *Provider) SignWith(f func(payload []byte) string) { p.change(func() { p.sign = f }) }
func (p *Provider) Publish(keys ...*Key)                   { p.change(func() { p.keys = keys }) }
func (p *Provider) PublishAlso(key jose.JSONWebKey) {
	p.change(func() { p.extra = append(p.extra, key) })
}
func (p *Provider) Keys() []*Key                      { return p.keys }
func (p *Provider) RefuseWith(code string)            { p.change(func() { p.refused = code }) }
func (p *Provider) AcceptCodesAgain()                 { p.change(func() { p.reusable = true }) }
func (p *Provider) RedirectEverything(address string) { p.change(func() { p.redirectTo = address }) }
func (p *Provider) Describe(field string, value any)  { p.change(func() { p.discovery[field] = value }) }
func (p *Provider) BeforeDiscovery(f func())          { p.change(func() { p.before = f }) }
func (p *Provider) KeyReads() (n int)                 { p.change(func() { n = p.keyReads }); return n }

func (p *Provider) redirected(w http.ResponseWriter, r *http.Request) bool {
	if p.redirectTo != "" {
		w.Header().Set("Location", p.redirectTo+r.URL.Path)
		w.WriteHeader(http.StatusTemporaryRedirect)
	}
	return p.redirectTo != ""
}

func (p *Provider) serveDiscovery(w http.ResponseWriter, r *http.Request) {
	var before func()
	p.change(func() { before = p.before })
	if before != nil {
		before()
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.redirected(w, r) {
		issuer := "https://" + r.Host
		document := Claims{"issuer": issuer, "authorization_endpoint": issuer + "/authorize", "token_endpoint": issuer + "/token", "jwks_uri": issuer + "/keys"}
		maps.Copy(document, p.discovery)
		answer(w, http.StatusOK, document)
	}
}

func (p *Provider) serveKeys(w http.ResponseWriter, _ *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.keyReads++
	set := jose.JSONWebKeySet{Keys: append([]jose.JSONWebKey{}, p.extra...)}
	for _, key := range p.keys {
		set.Keys = append(set.Keys, key.Public())
	}
	answer(w, http.StatusOK, set)
}

func (p *Provider) Authorize(t *testing.T, address string) *url.URL {
	t.Helper()
	asked, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	q := asked.Query()
	if q.Get("response_type") != "code" || q.Get("client_id") != ClientID || !strings.Contains(q.Get("scope"), "openid") ||
		q.Get("code_challenge_method") != "S256" || len(q.Get("code_challenge")) != 43 || len(q.Get("state")) < 43 || len(q.Get("nonce")) < 43 {
		t.Fatalf("authorization request %s", address)
	}
	back, err := url.Parse(q.Get("redirect_uri"))
	if err != nil {
		t.Fatal(err)
	}
	code := rand.Text()
	p.change(func() {
		p.grants[code] = grant{challenge: q.Get("code_challenge"), nonce: q.Get("nonce"), redirect: q.Get("redirect_uri")}
	})
	back.RawQuery = url.Values{"code": {code}, "state": {q.Get("state")}, "iss": {"https://" + asked.Host}}.Encode()
	return back
}

func (p *Provider) serveToken(w http.ResponseWriter, r *http.Request) {
	id, secret, basic := r.BasicAuth()
	if !basic {
		id, secret = r.PostFormValue("client_id"), r.PostFormValue("client_secret")
	}
	code, digest := r.PostFormValue("code"), sha256.Sum256([]byte(r.PostFormValue("code_verifier")))
	var found grant
	var known bool
	var refused string
	p.change(func() {
		found, known = p.grants[code]
		refused = p.refused
		if !p.reusable {
			delete(p.grants, code)
		}
	})
	switch {
	case refused != "":
		answer(w, http.StatusBadRequest, Claims{"error": refused, "error_description": "text of the provider"})
	case id != ClientID || secret != ClientSecret:
		answer(w, http.StatusUnauthorized, Claims{"error": "invalid_client"})
	case !known || r.PostFormValue("grant_type") != "authorization_code" || r.PostFormValue("redirect_uri") != found.redirect ||
		base64.RawURLEncoding.EncodeToString(digest[:]) != found.challenge:
		answer(w, http.StatusBadRequest, Claims{"error": "invalid_grant"})
	default:
		answer(w, http.StatusOK, Claims{"access_token": "access-token-for-tests", "token_type": "Bearer", "id_token": p.idToken("https://"+r.Host, found.nonce)})
	}
}

func (p *Provider) idToken(issuer, nonce string) string {
	claims := Claims{
		"iss": issuer, "aud": ClientID, "nonce": nonce, "iat": time.Now().Unix(), "exp": time.Now().Add(5 * time.Minute).Unix(),
	}
	var tamper func(Claims)
	var sign func([]byte) string
	p.change(func() {
		maps.Copy(claims, p.person)
		tamper, sign = p.tamper, p.sign
		if sign == nil {
			sign = p.keys[len(p.keys)-1].Sign
		}
	})
	if tamper != nil {
		tamper(claims)
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		panic(err)
	}
	return sign(payload)
}

func (k *Key) Sign(payload []byte) string {
	return Sign(jose.ES256, jose.JSONWebKey{Key: k.Private, KeyID: k.ID}, payload)
}

func Sign(algorithm jose.SignatureAlgorithm, key any, payload []byte) string {
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: algorithm, Key: key}, nil)
	if err != nil {
		panic(err)
	}
	signed, err := signer.Sign(payload)
	if err != nil {
		panic(err)
	}
	compact, err := signed.CompactSerialize()
	if err != nil {
		panic(err)
	}
	return compact
}

func answer(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

package openid

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/egress"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
)

const (
	keepDiscovery   = 10 * time.Minute
	longestSession  = time.Hour
	clockSkew       = 5 * time.Minute
	maxIssuer       = 300
	maxSubject      = 255
	essentialClaims = `{"id_token":{"auth_time":{"essential":true}}}`
)

var ErrCancelled = errors.New("the person cancelled at the provider")

type Provider struct {
	Issuer       string
	ClientID     string
	ClientSecret secret.Secret
	RedirectURL  string
}

type Identity struct {
	Subject         string
	Email           string
	Name            string
	AuthenticatedAt time.Time
}

type Client struct {
	http  *http.Client
	mu    sync.Mutex
	known map[string]discovery
}

type discovery struct {
	provider    *oidc.Provider
	keysURL     string
	style       oauth2.AuthStyle
	namesIssuer bool
	readAt      time.Time
}

func New(client *http.Client) *Client {
	return &Client{http: client, known: map[string]discovery{}}
}

func ValidIssuer(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && len(raw) <= maxIssuer && egress.Usable(u) && !strings.ContainsAny(raw, "?#")
}

func (c *Client) AuthorizationURL(ctx context.Context, p Provider, proof Proof) (string, error) {
	d, err := c.discover(ctx, p.Issuer)
	if err != nil {
		return "", err
	}
	return d.client(p).AuthCodeURL(proof.State, oidc.Nonce(proof.Nonce), oauth2.S256ChallengeOption(proof.Verifier),
		oauth2.SetAuthURLParam("max_age", strconv.Itoa(int(longestSession.Seconds()))), oauth2.SetAuthURLParam("claims", essentialClaims)), nil
}

func (c *Client) Finish(ctx context.Context, p Provider, proof Proof, answer url.Values) (Identity, error) {
	d, err := c.discover(ctx, p.Issuer)
	if err != nil {
		return Identity{}, err
	}
	if issuer := answer.Get("iss"); issuer != p.Issuer && (issuer != "" || d.namesIssuer) {
		return Identity{}, fault.New("the answer comes from another issuer")
	}
	switch answer.Get("error") {
	case "":
	case "access_denied":
		return Identity{}, ErrCancelled
	default:
		return Identity{}, fault.New("the provider answered with an error")
	}
	tokens, err := d.client(p).Exchange(oidc.ClientContext(ctx, c.http), answer.Get("code"), oauth2.VerifierOption(proof.Verifier))
	if err != nil {
		return Identity{}, fault.Wrap("exchange the code", err)
	}
	raw, _ := tokens.Extra("id_token").(string)
	return d.identify(ctx, p, proof, raw)
}

func (d discovery) identify(ctx context.Context, p Provider, proof Proof, raw string) (Identity, error) {
	token, err := d.provider.Verifier(&oidc.Config{ClientID: p.ClientID}).Verify(ctx, raw)
	if err != nil {
		return Identity{}, fault.Wrap("verify the ID token", err)
	}
	var claims claimSet
	if err := token.Claims(&claims); err != nil {
		return Identity{}, fault.Wrap("read the ID token", err)
	}
	if claims.misspelled() {
		return Identity{}, fault.New("the ID token has a misspelled claim")
	}
	if subtle.ConstantTimeCompare([]byte(token.Nonce), []byte(proof.Nonce)) != 1 {
		return Identity{}, fault.New("the ID token belongs to another sign-in")
	}
	var party string
	if raw, named := claims["azp"]; named && json.Unmarshal(raw, &party) != nil || party != p.ClientID && (party != "" || len(token.Audience) > 1) {
		return Identity{}, fault.New("the ID token was issued to another client")
	}
	if token.Subject == "" || len(token.Subject) > maxSubject || strings.ContainsFunc(token.Subject, unreadable) {
		return Identity{}, fault.New("the ID token has no usable subject")
	}
	identity := Identity{Subject: token.Subject, Name: claims.text("name"), AuthenticatedAt: claims.authenticatedAt(time.Now())}
	if string(claims["email_verified"]) == "true" {
		identity.Email = claims.text("email")
	}
	return identity, nil
}

func unreadable(r rune) bool {
	return unicode.IsControl(r) || r == utf8.RuneError
}

type claimSet map[string]json.RawMessage

var protocolClaims = []string{"iss", "sub", "aud", "azp", "exp", "iat", "nbf", "nonce", "at_hash", "_claim_names", "_claim_sources"}

func (c claimSet) misspelled() bool {
	for name := range c {
		if !slices.Contains(protocolClaims, name) && slices.ContainsFunc(protocolClaims, func(exact string) bool { return strings.EqualFold(exact, name) }) {
			return true
		}
	}
	return false
}

func (c claimSet) authenticatedAt(now time.Time) time.Time {
	var seconds float64
	if json.Unmarshal(c["auth_time"], &seconds) != nil || seconds <= 0 || seconds > float64(now.Unix())+clockSkew.Seconds() {
		return time.Unix(0, 0)
	}
	if at := time.Unix(int64(seconds), 0); at.Before(now) {
		return at
	}
	return now
}

func (c claimSet) text(name string) string {
	var value string
	if json.Unmarshal(c[name], &value) != nil {
		return ""
	}
	return value
}

func (d discovery) client(p Provider) *oauth2.Config {
	endpoint := d.provider.Endpoint()
	endpoint.AuthStyle = d.style
	return &oauth2.Config{
		ClientID: p.ClientID, ClientSecret: p.ClientSecret.Reveal(), RedirectURL: p.RedirectURL, Endpoint: endpoint,
		Scopes: []string{oidc.ScopeOpenID, "email", "profile"},
	}
}

func (c *Client) discover(ctx context.Context, issuer string) (discovery, error) {
	c.mu.Lock()
	found, ok := c.known[issuer]
	c.mu.Unlock()
	if ok && time.Since(found.readAt) < keepDiscovery {
		return found, nil
	}
	fresh, err := c.read(context.WithoutCancel(ctx), issuer)
	if err != nil {
		return discovery{}, err
	}
	c.mu.Lock()
	c.known[issuer] = fresh
	c.mu.Unlock()
	return fresh, nil
}

func (c *Client) read(ctx context.Context, issuer string) (discovery, error) {
	provider, err := oidc.NewProvider(oidc.ClientContext(ctx, c.http), issuer)
	if err != nil {
		return discovery{}, fault.Wrap("read the discovery document", err)
	}
	var metadata struct {
		Authorization string   `json:"authorization_endpoint"`
		Token         string   `json:"token_endpoint"`
		Keys          string   `json:"jwks_uri"`
		Challenges    []string `json:"code_challenge_methods_supported"`
		ClientAuth    []string `json:"token_endpoint_auth_methods_supported"`
		NamesIssuer   bool     `json:"authorization_response_iss_parameter_supported"`
	}
	if err := provider.Claims(&metadata); err != nil {
		return discovery{}, fault.Wrap("read the discovery document", err)
	}
	for _, endpoint := range []string{metadata.Authorization, metadata.Token, metadata.Keys} {
		if u, err := url.Parse(endpoint); err != nil || !egress.Usable(u) {
			return discovery{}, fault.New("the provider names no usable endpoints")
		}
	}
	if metadata.Challenges != nil && !slices.Contains(metadata.Challenges, "S256") {
		return discovery{}, fault.New("the provider does not support PKCE with S256")
	}
	d := discovery{provider: provider, keysURL: metadata.Keys, namesIssuer: metadata.NamesIssuer, readAt: time.Now()}
	switch {
	case metadata.ClientAuth == nil || slices.Contains(metadata.ClientAuth, "client_secret_basic"):
		d.style = oauth2.AuthStyleInHeader
	case slices.Contains(metadata.ClientAuth, "client_secret_post"):
		d.style = oauth2.AuthStyleInParams
	default:
		return discovery{}, fault.New("the provider supports no usable client authentication")
	}
	return d, nil
}

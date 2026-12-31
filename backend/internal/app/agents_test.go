package app_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/LunarLabsLLC/Ark/backend/internal/agents/authority"
	"github.com/LunarLabsLLC/Ark/backend/internal/app"
	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/router"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
	"github.com/LunarLabsLLC/Ark/packages/contracts/agentapi"
)

const (
	agentURL = "https://127.0.0.1:8443"
	oneAgent = "/api/v1/orgs/{org}/projects/{project}/agents/{agent}"
)

var agentCAKey, agentCA = func() (string, *x509.CertPool) {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		panic(err)
	}
	raw, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		panic(err)
	}
	address, err := url.Parse(agentURL)
	if err != nil {
		panic(err)
	}
	text := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: raw}))
	signer, err := authority.New(secret.New(text), address, time.Now)
	if err != nil {
		panic(err)
	}
	return text, signer.TLS().ClientCAs
}()

func (v *visitor) agent(route router.Route) {
	v.t.Helper()
	key, state := sha256.Sum256([]byte(unique("key"))), "created"
	switch route.Pattern() {
	case "POST " + oneAgent + "/confirmation":
		state = "waiting"
	case "POST " + oneAgent + "/inventory-scans":
		state = "active"
	}
	v.fingerprint = hex.EncodeToString(key[:])
	v.values["agent"] = v.value(`
		INSERT INTO agents (organization_id, project_id, name, created_by, state, key_sha256, connection_sha256, certificate_expires_at, confirmed_by, confirmed_at)
		SELECT $1, $2, $3, $4, $5, $6, $6, now() + interval '30 days', CASE $5 WHEN 'active' THEN $4::uuid END, CASE $5 WHEN 'active' THEN now() END RETURNING id::text`,
		v.org.id, v.values["project"], unique("Machine"), v.userID, state, key[:])
}

type agent struct {
	*scene
	id, last, next string
	token          agentapi.Token
	key            ed25519.PrivateKey
	client         *http.Client
}

func (a *agent) request() string {
	a.t.Helper()
	der, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{}, a.key)
	if err != nil {
		a.t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: der}))
}

func (a *agent) ask(method, path string, body io.Reader, headers ...string) answer {
	a.t.Helper()
	asked, err := http.NewRequestWithContext(a.t.Context(), method, a.agents+path, body)
	if err != nil {
		a.t.Fatal(err)
	}
	asked.Header = http.Header{"Authorization": {"Bearer " + a.last + "." + a.next}, "Content-Type": {"application/json"}}
	for _, header := range headers {
		name, value, _ := strings.Cut(header, ": ")
		asked.Header.Set(name, value)
	}
	got, err := a.client.Do(asked)
	if err != nil {
		a.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer got.Body.Close()
	content, err := io.ReadAll(got.Body)
	if err != nil {
		a.t.Fatal(err)
	}
	strict(a.t, method+" "+path, got.Header)
	return answer{Response: got, body: string(content)}
}

func (a *agent) must(method, path string, body any) answer {
	a.t.Helper()
	got := a.ask(method, path, asJSON(a.t, body))
	if got.StatusCode != http.StatusOK {
		a.t.Fatalf("%s %s = %d %s", method, path, got.StatusCode, got.body)
	}
	return got
}

func (s *scene) enrolled(owner *visitor) (a *agent, got answer) {
	s.t.Helper()
	at := owner.path(router.Route{Path: oneAgent})
	offer := read[struct{ Token string }](s.t, owner.must(http.MethodPost, at+"/enrollments", nil))
	token, err := agentapi.ReadToken(offer.Token)
	if err != nil {
		s.t.Fatal(err)
	}
	a = &agent{scene: s, id: token.Agent, token: token, last: agentapi.Random(), next: agentapi.Random()}
	if _, a.key, err = ed25519.GenerateKey(rand.Reader); err != nil {
		s.t.Fatal(err)
	}
	transport := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: agentCA}}
	s.t.Cleanup(transport.CloseIdleConnections)
	a.client = &http.Client{Transport: transport, Timeout: 10 * time.Second}
	got = a.must(http.MethodPost, agentapi.Enroll, agentapi.Enrollment{Agent: a.id, Token: token.Secret, CertificateRequest: a.request(), Connection: a.last})
	block, _ := pem.Decode([]byte(read[agentapi.Enrolled](s.t, got).Certificate))
	if block == nil {
		s.t.Fatal("no certificate")
	}
	transport.TLSClientConfig = &tls.Config{RootCAs: agentCA, Certificates: []tls.Certificate{{Certificate: [][]byte{block.Bytes}, PrivateKey: a.key}}}
	transport.CloseIdleConnections()
	return a, got
}

func (s *scene) agentAt(pattern string) (*agent, answer) {
	s.t.Helper()
	owner := s.visitorIn(s.home, router.Route{Path: oneAgent}, s.person(s.home, authz.RoleOwner))
	a, got := s.enrolled(owner)
	at := owner.path(router.Route{Path: oneAgent})
	pin, err := agentapi.PinOfKey(a.key.Public())
	if err != nil {
		s.t.Fatal(err)
	}
	owner.must(http.MethodPost, at+"/confirmation", object{"fingerprint": pin.String()})
	owner.must(http.MethodPost, at+"/inventory-scans", nil)
	switch pattern {
	case "GET " + agentapi.Orders:
		got = a.must(http.MethodGet, agentapi.Orders+"?after=0", nil)
	case "POST " + agentapi.Reports:
		got = a.must(http.MethodPost, agentapi.Reports, a.batch())
	case "POST " + agentapi.Renew:
		got = a.must(http.MethodPost, agentapi.Renew, agentapi.Renewal{CertificateRequest: a.request()})
	}
	return a, got
}

func (a *agent) batch() agentapi.Batch {
	return agentapi.Batch{Heartbeat: agentapi.Heartbeat{
		Version: "test", Platform: "linux/amd64", Isolation: agentapi.IsolationClosed, Policy: agentapi.Policy{AllowedOrders: agentapi.OrderKinds},
	}, Reports: []agentapi.Report{}}
}

func (s *scene) agentSecrets(c *collection) {
	s.t.Helper()
	const mark = markOfFailures
	for _, route := range s.app.Agents.Routes() {
		a, got := s.agentAt(route.Pattern())
		for name, value := range map[string]string{"token of a machine": a.token.Secret, "connection value": a.last, "next connection value": a.next} {
			c.add(name, value)
		}
		c.answers = append(c.answers, excerpt{route.Pattern(), fmt.Sprint(got.Header, got.body)})
		for _, headers := range [][]string{nil, {"Content-Type: " + mark}, {"Authorization: Bearer " + mark + "." + mark}, {"User-Agent: " + mark, "X-Request-Id: " + mark, "X-Forwarded-For: " + mark}} {
			for _, body := range []string{`{"` + mark + `":1}`, `{"token":"` + mark, `{"agent":"` + mark + `","token":"` + mark + `","certificate_request":"` + mark + `","connection":"` + mark + `"}`} {
				got := a.ask(route.Method, route.Path+"?after="+mark, strings.NewReader(body), headers...)
				c.answers = append(c.answers, excerpt{route.Pattern() + " refused", fmt.Sprint(got.Header, got.body)})
			}
		}
	}
}

func (s *scene) agentLimits() {
	s.t.Helper()
	for _, route := range s.app.Agents.Routes() {
		large := strings.Repeat("x", int(route.MaxBody)+1)
		for kind, body := range map[string]io.Reader{"known": strings.NewReader(large), "unknown": unsized{strings.NewReader(large)}} {
			a, _ := s.agentAt("")
			refused(s.t, route.Pattern()+" with a too large body of "+kind+" size", a.ask(route.Method, route.Path+"?after=0", body), http.StatusRequestEntityTooLarge, "body_too_large")
		}
	}
}

func TestG3(t *testing.T) {
	t.Run("agent-gate-closed", func(t *testing.T) {
		t.Parallel()
		db, world := migrated(t), online(t)
		network := world.Network()
		closed := launchWith(t, db, configure(t, db.application.String()), network, connect(t, db.application.String()), app.Build)
		s := populated(t, closed, world)
		for _, route := range s.app.API.Routes() {
			if !strings.HasPrefix(route.Path, oneAgent[:strings.LastIndex(oneAgent, "/")]) {
				continue
			}
			ready := s.visitor(route, authz.RoleOwner).ready(route)
			if !route.Changes() || strings.HasSuffix(route.Path, "/revocation") {
				ready.must(route.Method, ready.at, ready.sent)
				continue
			}
			s.unchanged(route.Pattern(), func() {
				refused(t, route.Pattern(), ready.perform(), http.StatusConflict, "gate_closed")
			})
		}
		for _, route := range s.app.Agents.Routes() {
			s.unchanged(route.Pattern(), func() {
				refused(t, route.Pattern(), send(t, route.Method, s.agents+route.Path, strings.NewReader("{}"), "Authorization: Bearer x"), http.StatusConflict, "gate_closed")
			})
		}
	})
}

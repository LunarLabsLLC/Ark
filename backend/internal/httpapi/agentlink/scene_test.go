package agentlink_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/LunarLabsLLC/Ark/backend/internal/agents/authority"
	"github.com/LunarLabsLLC/Ark/backend/internal/agents/channel"
	"github.com/LunarLabsLLC/Ark/backend/internal/agents/gate"
	"github.com/LunarLabsLLC/Ark/backend/internal/agents/registry"
	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/agentlink"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/contracttest"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/router"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/sessions"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database/databasetest"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/paging"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/telemetry"
	"github.com/LunarLabsLLC/Ark/packages/contracts/agentapi"
)

type log struct {
	mu    sync.Mutex
	lines bytes.Buffer
}

func (l *log) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.lines.Write(p)
}

func (l *log) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.lines.String()
}

type scene struct {
	t        *testing.T
	owner    *pgxpool.Pool
	pool     *pgxpool.Pool
	key      secret.Secret
	signer   *authority.Authority
	machines *registry.Service
	grant    authz.Grant
	person   context.Context
	logs     *log
	at       string
	later    atomic.Int64
}

func (s *scene) now() time.Time { return time.Now().Add(time.Duration(s.later.Load())) }

func connect(t *testing.T, at *url.URL) *pgxpool.Pool {
	t.Helper()
	pool, err := database.Connect(t.Context(), secret.New(at.String()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func newScene(t *testing.T) *scene {
	t.Helper()
	owner, application := databasetest.URLs(t)
	s := &scene{t: t, owner: connect(t, owner), logs: &log{}}
	if _, err := database.Migrate(t.Context(), s.owner, func(tx pgx.Tx) error {
		if err := authz.SyncBuiltInRoles(t.Context(), tx); err != nil {
			return err
		}
		return database.GrantRights(t.Context(), tx, application.User.Username())
	}); err != nil {
		t.Fatal(err)
	}
	s.pool = connect(t, application)
	path := filepath.Join(t.TempDir(), "key")
	if _, err := authority.Make(path); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s.key = secret.New(string(raw))
	s.at = s.serve(agentapi.OrderKinds)
	s.grant, s.person = s.organization("first")
	return s
}

func (s *scene) serve(approved []string) (at string) {
	s.t.Helper()
	listener, err := new(net.ListenConfig).Listen(s.t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		s.t.Fatal(err)
	}
	address := &url.URL{Scheme: "https", Host: listener.Addr().String()}
	if s.signer, err = authority.New(s.key, address, s.now); err != nil {
		s.t.Fatal(err)
	}
	logger := slog.New(slog.NewJSONHandler(s.logs, nil))
	agents := channel.New(s.pool, gate.New(approved), s.signer, logger)
	s.machines = registry.New(s.pool, gate.New(approved), s.signer.Pin(), address.String())
	handler, err := router.New(agentlink.Routes(agents), router.Options{Log: logger, Durations: telemetry.NewRequestDurations(prometheus.NewRegistry()), Pool: s.pool, Agents: agents})
	if err != nil {
		s.t.Fatal(err)
	}
	server := &http.Server{Handler: handler, TLSConfig: s.signer.TLS(), ReadHeaderTimeout: 10 * time.Second}
	ctx, stop := context.WithCancel(context.WithoutCancel(s.t.Context()))
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		_ = agents.Listen(ctx)
	}()
	go func() { _ = router.ServeTLS(server, listener, logger) }()
	s.t.Cleanup(func() {
		stop()
		<-ended
		_ = server.Close()
	})
	return address.String()
}

func (s *scene) row(into []any, query string, args ...any) {
	s.t.Helper()
	if err := s.owner.QueryRow(s.t.Context(), query, args...).Scan(into...); err != nil {
		s.t.Fatal(err)
	}
}

func (s *scene) organization(name string) (authz.Grant, context.Context) {
	s.t.Helper()
	var user, org, project string
	s.row([]any{&user}, `INSERT INTO users (email, name) VALUES ($1 || '@ark.test', $1) RETURNING id::text`, name)
	s.row([]any{&org}, `INSERT INTO organizations (slug, name) VALUES ($1, $1) RETURNING id::text`, name)
	s.row([]any{&project}, `INSERT INTO projects (organization_id, slug, name) VALUES ($1, 'home', 'Home') RETURNING id::text`, org)
	if _, err := s.owner.Exec(s.t.Context(), `INSERT INTO memberships (organization_id, user_id, role_id) SELECT $1, $2, id FROM roles WHERE key = 'owner'`, org, user); err != nil {
		s.t.Fatal(err)
	}
	var begun sessions.New
	if err := database.InTx(s.t.Context(), s.owner, func(tx pgx.Tx) (err error) {
		begun, err = sessions.Begin(s.t.Context(), tx, sessions.Start{UserID: user, AuthenticatedAt: time.Now()})
		return err
	}); err != nil {
		s.t.Fatal(err)
	}
	principal, err := sessions.NewStore(s.owner).Authenticate(s.t.Context(), begun.Token)
	if err != nil {
		s.t.Fatal(err)
	}
	ctx := authz.WithPrincipal(s.t.Context(), principal)
	grant, err := authz.Authorize(ctx, s.owner, principal, authz.Target{Org: org, Project: project}, authz.AgentManage)
	if err != nil {
		s.t.Fatal(err)
	}
	return grant, ctx
}

func (s *scene) machine(name string) string {
	s.t.Helper()
	made, err := s.machines.Create(s.person, s.grant, name)
	if err != nil {
		s.t.Fatal(err)
	}
	return made.ID
}

func (s *scene) token(id string) agentapi.Token {
	s.t.Helper()
	offer, err := s.machines.Offer(s.person, s.grant, id)
	if err != nil {
		s.t.Fatal(err)
	}
	token, err := agentapi.ReadToken(offer.Token)
	if err != nil {
		s.t.Fatal(err)
	}
	return token
}

func (s *scene) state(id string) string {
	s.t.Helper()
	found, err := s.machines.Find(s.person, s.grant, id)
	if err != nil {
		s.t.Fatal(err)
	}
	return found.State
}

func (s *scene) events(query string, args ...any) (number int) {
	s.t.Helper()
	s.row([]any{&number}, `SELECT count(*) FROM audit_events WHERE `+query, args...)
	return number
}

type agent struct {
	*scene
	id          string
	key         ed25519.PrivateKey
	certificate *tls.Certificate
	last, next  string
	after       int64
	client      *http.Client
}

func (s *scene) agent(id string) *agent {
	s.t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		s.t.Fatal(err)
	}
	a := &agent{scene: s, id: id, key: key, last: agentapi.Random(), next: agentapi.Random()}
	a.connect()
	return a
}

func (a *agent) connect() {
	authorities := x509.NewCertPool()
	authorities.AddCert(a.authorityOf(a.at))
	settings := &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: authorities, Time: a.now}
	if a.certificate != nil {
		settings.Certificates = []tls.Certificate{*a.certificate}
	}
	transport := &http.Transport{TLSClientConfig: settings}
	a.t.Cleanup(transport.CloseIdleConnections)
	a.client = &http.Client{Transport: transport}
}

func (s *scene) authorityOf(at string) *x509.Certificate {
	s.t.Helper()
	conn, err := (&tls.Dialer{Config: &tls.Config{MinVersion: tls.VersionTLS13, InsecureSkipVerify: true}}).DialContext(s.t.Context(), "tcp", strings.TrimPrefix(at, "https://"))
	if err != nil {
		s.t.Fatal(err)
	}
	defer conn.Close()
	shown := conn.(*tls.Conn).ConnectionState().PeerCertificates
	if len(shown) != 2 || agentapi.PinOf(shown[1].RawSubjectPublicKeyInfo) != s.signer.Pin() {
		s.t.Fatal("the port for agents does not show the certificate of its authority")
	}
	return shown[1]
}

func (a *agent) request() string {
	a.t.Helper()
	der, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{}, a.key)
	if err != nil {
		a.t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: der}))
}

func (a *agent) hold(certificate string) {
	a.t.Helper()
	block, _ := pem.Decode([]byte(certificate))
	if block == nil {
		a.t.Fatal("no certificate")
	}
	leaf, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		a.t.Fatal(err)
	}
	a.certificate = &tls.Certificate{Certificate: [][]byte{block.Bytes}, PrivateKey: a.key, Leaf: leaf}
	a.connect()
}

func (a *agent) fingerprint() string {
	a.t.Helper()
	pin, err := agentapi.PinOfKey(a.key.Public())
	if err != nil {
		a.t.Fatal(err)
	}
	return pin.String()
}

type answered struct {
	status int
	code   string
	body   string
}

func (a *agent) ask(ctx context.Context, method, path string, body, into any) (got answered, err error) {
	var sent io.Reader = http.NoBody
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return got, err
		}
		sent = bytes.NewReader(raw)
	}
	request, err := http.NewRequestWithContext(ctx, method, a.at+path, sent)
	if err != nil {
		return got, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+a.last+"."+a.next)
	answer, err := a.client.Do(request)
	if err != nil {
		return got, err
	}
	defer answer.Body.Close()
	raw, err := io.ReadAll(answer.Body)
	if err != nil {
		return got, err
	}
	name := method + " " + request.URL.Path
	operation := contracttest.ForAgents(a.t)[name]
	contracttest.Matches(a.t, name, operation, answer.StatusCode, answer.Header, string(raw))
	if body != nil && answer.StatusCode == http.StatusOK {
		contracttest.Accepts(a.t, name, operation, body)
	}
	got = answered{status: answer.StatusCode, body: string(raw)}
	if answer.StatusCode == http.StatusOK && into != nil {
		return got, json.Unmarshal(raw, into)
	}
	var refusal struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(raw, &refusal)
	got.code = refusal.Code
	return got, nil
}

func (a *agent) post(path string, body, into any) answered {
	a.t.Helper()
	got, err := a.ask(a.t.Context(), http.MethodPost, path, body, into)
	if err != nil {
		a.t.Fatal(err)
	}
	return got
}

func (a *agent) enroll(token agentapi.Token) (done agentapi.Enrolled, got answered) {
	a.t.Helper()
	got = a.post(agentapi.Enroll, agentapi.Enrollment{Agent: a.id, Token: token.Secret, CertificateRequest: a.request(), Connection: a.last}, &done)
	if got.status == http.StatusOK {
		a.hold(done.Certificate)
	}
	return done, got
}

func (a *agent) poll(ctx context.Context) ([]agentapi.Order, answered) {
	var list agentapi.OrderList
	got, err := a.ask(ctx, http.MethodGet, agentapi.Orders+"?after="+strconv.FormatInt(a.after, 10), nil, &list)
	if err != nil {
		got.code = "no_answer"
	}
	return list.Orders, got
}

func (a *agent) advance() { a.last, a.next = a.next, agentapi.Random() }

func beat() agentapi.Heartbeat {
	return agentapi.Heartbeat{Version: "test", Platform: "linux/amd64", Isolation: agentapi.IsolationClosed, Policy: agentapi.Policy{AllowedOrders: agentapi.OrderKinds}}
}

func (a *agent) report(reports ...agentapi.Report) (done agentapi.Received, got answered) {
	a.t.Helper()
	if reports == nil {
		reports = []agentapi.Report{}
	}
	got = a.post(agentapi.Reports, agentapi.Batch{Heartbeat: beat(), Reports: reports}, &done)
	return done, got
}

func (s *scene) confirmed(name string) *agent {
	s.t.Helper()
	a := s.agent(s.machine(name))
	if _, got := a.enroll(s.token(a.id)); got.status != http.StatusOK {
		s.t.Fatalf("enroll: %+v", got)
	}
	if _, err := s.machines.Confirm(s.person, s.grant, a.id, a.fingerprint()); err != nil {
		s.t.Fatal(err)
	}
	return a
}

func (s *scene) scan(id string) registry.Order {
	s.t.Helper()
	ordered, err := s.machines.Scan(s.person, s.grant, id)
	if err != nil {
		s.t.Fatal(err)
	}
	return ordered
}

func (a *agent) copied() *agent {
	other := *a
	other.connect()
	return &other
}

type waited struct {
	orders []agentapi.Order
	answered
}

func (a *agent) waits() <-chan waited {
	done := make(chan waited, 1)
	go func() {
		orders, got := a.poll(a.t.Context())
		done <- waited{orders, got}
	}()
	a.t.Helper()
	for range 500 {
		var held bool
		if err := a.owner.QueryRow(a.t.Context(), `SELECT connection_sha256 = sha256(convert_to($2, 'UTF8')) FROM agents WHERE id = $1`, a.id, a.next).Scan(&held); err != nil {
			a.t.Fatal(err)
		}
		if held {
			time.Sleep(100 * time.Millisecond)
			return done
		}
		time.Sleep(10 * time.Millisecond)
	}
	a.t.Fatal("the request does not wait")
	return nil
}

func (a *agent) soon(done <-chan waited) waited {
	a.t.Helper()
	select {
	case got := <-done:
		return got
	case <-time.After(5 * time.Second):
		a.t.Fatal("the waiting request does not end")
		return waited{}
	}
}

var onePage = paging.Page{Limit: 50}

func otherAuthority(t *testing.T) *authority.Authority {
	t.Helper()
	path := filepath.Join(t.TempDir(), "other")
	if _, err := authority.Make(path); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	made, err := authority.New(secret.New(string(raw)), &url.URL{Scheme: "https", Host: "127.0.0.1"}, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	return made
}

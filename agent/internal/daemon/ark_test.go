package daemon_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"log"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LunarLabsLLC/Ark/agent/internal/daemon"
	"github.com/LunarLabsLLC/Ark/packages/contracts/agentapi"
)

const machine = "0e6f1d2c-3b4a-4958-8776-655443322110"

type ark struct {
	t           *testing.T
	server      *httptest.Server
	key         ed25519.PrivateKey
	certificate *x509.Certificate
	token       agentapi.Token
	lasts       time.Duration

	mu        sync.Mutex
	last      string
	previous  string
	refusal   string
	lose      int
	orders    []agentapi.Order
	confirmed int64
	reports   []agentapi.Report
	beats     []agentapi.Heartbeat
	copies    int
	renewed   int
	refused   int
	polls     int
	away      bool
	missed    int
	ahead     time.Duration
	unfit     func(agentapi.Batch) int
}

func newArk(t *testing.T) *ark {
	t.Helper()
	public, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	a := &ark{t: t, key: key, lasts: 30 * 24 * time.Hour}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IsCA: true,
		BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}
	a.certificate = template
	a.certificate = a.parse(a.sign(template, public))
	pin, err := agentapi.PinOfKey(public)
	if err != nil {
		t.Fatal(err)
	}
	a.token = agentapi.Token{Authority: pin, Agent: machine, Secret: "marked-" + agentapi.Random()}
	a.server = a.start(&x509.Certificate{IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)}, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}})
	return a
}

func (a *ark) sign(template *x509.Certificate, public ed25519.PublicKey) []byte {
	der, err := x509.CreateCertificate(rand.Reader, template, a.certificate, public, a.key)
	if err != nil {
		a.t.Error(err)
	}
	return der
}

func (a *ark) parse(der []byte) *x509.Certificate {
	parsed, err := x509.ParseCertificate(der)
	if err != nil {
		a.t.Error(err)
	}
	return parsed
}

func (a *ark) start(leaf *x509.Certificate) *httptest.Server {
	a.t.Helper()
	public, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		a.t.Fatal(err)
	}
	leaf.SerialNumber, leaf.NotBefore, leaf.NotAfter = big.NewInt(2), time.Now().Add(-time.Hour), time.Now().Add(time.Hour)
	clients := x509.NewCertPool()
	clients.AddCert(a.certificate)
	server := httptest.NewUnstartedServer(http.HandlerFunc(a.answer))
	server.Config.ErrorLog = log.New(io.Discard, "", 0)
	server.TLS = &tls.Config{
		MinVersion: tls.VersionTLS13, ClientAuth: tls.VerifyClientCertIfGiven, ClientCAs: clients, GetConfigForClient: a.meet, Time: a.now,
		Certificates: []tls.Certificate{{Certificate: [][]byte{a.sign(leaf, public), a.certificate.Raw}, PrivateKey: key}},
	}
	server.StartTLS()
	a.t.Cleanup(server.Close)
	return server
}

func (a *ark) meet(*tls.ClientHelloInfo) (*tls.Config, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.away {
		a.missed++
		return nil, errors.New("nobody is there")
	}
	return nil, nil
}

func (a *ark) now() time.Time {
	a.mu.Lock()
	defer a.mu.Unlock()
	return time.Now().Add(a.ahead)
}

func (a *ark) change(change func()) {
	a.mu.Lock()
	defer a.mu.Unlock()
	change()
}

func (a *ark) certify(request string) string {
	block, _ := pem.Decode([]byte(request))
	asked, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil || asked.CheckSignature() != nil {
		a.t.Errorf("the request cannot be used: %v", err)
		return ""
	}
	der := a.sign(&x509.Certificate{
		SerialNumber: big.NewInt(3), Subject: pkix.Name{CommonName: machine}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(a.lasts),
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}, asked.PublicKey.(ed25519.PublicKey))
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

func (a *ark) answer(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	for wait := 0; ; wait++ {
		status, body := a.decide(r, raw)
		if body == nil && wait < 20 && r.Context().Err() == nil {
			time.Sleep(20 * time.Millisecond)
			continue
		}
		if status == 0 {
			panic(http.ErrAbortHandler)
		}
		if body == nil {
			body = agentapi.OrderList{Orders: []agentapi.Order{}}
		}
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
		return
	}
}

func (a *ark) decide(r *http.Request, raw []byte) (status int, body any) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if r.URL.Path == agentapi.Enroll {
		var in agentapi.Enrollment
		if json.Unmarshal(raw, &in) != nil || in.Token != a.token.Secret || in.Agent != machine {
			return http.StatusForbidden, map[string]string{"code": "token_refused", "detail": "Make a new one."}
		}
		a.last, a.previous = in.Connection, ""
		return a.lost(), agentapi.Enrolled{Certificate: a.certify(in.CertificateRequest), LastOrder: 4, LastReport: 2}
	}
	if len(r.TLS.PeerCertificates) != 1 {
		a.t.Error("a request has no certificate")
	}
	last, next, _ := strings.Cut(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), ".")
	first, repeated := last == a.last, next == a.last && last == a.previous
	if !first && !repeated {
		a.copies++
	}
	if a.refusal != "" {
		a.refused++
		if r.URL.Path == agentapi.Reports {
			a.beat(raw)
		}
		return http.StatusForbidden, map[string]string{"code": a.refusal}
	}
	switch r.URL.Path {
	case agentapi.Orders:
		a.polls++
		if first {
			a.last, a.previous = next, last
		}
		var after int64
		_ = json.Unmarshal([]byte(r.URL.Query().Get("after")), &after)
		a.confirmed = after
		open := []agentapi.Order{}
		for _, order := range a.orders {
			if order.Number > after {
				open = append(open, order)
			}
		}
		if len(open) == 0 {
			return a.lost(), nil
		}
		return a.lost(), agentapi.OrderList{Orders: open}
	case agentapi.Renew:
		var in agentapi.Renewal
		_ = json.Unmarshal(raw, &in)
		a.renewed++
		a.lasts = 30 * 24 * time.Hour
		return http.StatusOK, agentapi.Renewed{Certificate: a.certify(in.CertificateRequest)}
	}
	batch := a.beat(raw)
	if a.unfit != nil {
		if status := a.unfit(batch); status != 0 {
			return status, map[string]string{"code": "unfit"}
		}
	}
	number := int64(2)
	if len(a.reports) > 0 {
		number = a.reports[len(a.reports)-1].Number
	}
	for _, report := range batch.Reports {
		if report.Number > number {
			a.reports, number = append(a.reports, report), report.Number
		}
	}
	return a.lost(), agentapi.Received{LastReport: number}
}

func (a *ark) beat(raw []byte) (batch agentapi.Batch) {
	if err := json.Unmarshal(raw, &batch); err != nil {
		a.t.Error(err)
	}
	a.beats = append(a.beats, batch.Heartbeat)
	return batch
}

func (a *ark) lost() (status int) {
	if a.lose > 0 {
		a.lose--
		return 0
	}
	return http.StatusOK
}

type logs struct {
	mu   sync.Mutex
	text bytes.Buffer
}

func (l *logs) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.Write(p)
}

func (l *logs) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.String()
}

func settings(t *testing.T, policy string) (daemon.Options, *logs) {
	t.Helper()
	at, said := t.TempDir(), &logs{}
	for _, folder := range []string{"state", "etc", "run"} {
		if err := os.Mkdir(filepath.Join(at, folder), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	options := daemon.Options{
		Folder: filepath.Join(at, "state"), Policy: filepath.Join(at, "etc", "agent.toml"), Root: uint32(os.Getuid()), Proc: "/proc",
		Isolation: filepath.Join(at, "none.sock"), Status: filepath.Join(at, "run", "status.json"), Version: "1.2.3-test", Log: slog.New(slog.NewTextHandler(said, nil)),
	}
	allow(t, options, policy)
	return options, said
}

func allow(t *testing.T, options daemon.Options, policy string) {
	t.Helper()
	if err := os.WriteFile(options.Policy, []byte(policy), 0o600); err != nil {
		t.Fatal(err)
	}
}

func start(t *testing.T, options daemon.Options) (stop func() error, ended <-chan error) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- daemon.Run(ctx, options) }()
	t.Cleanup(cancel)
	return func() error {
		cancel()
		select {
		case err := <-done:
			return err
		case <-time.After(10 * time.Second):
			t.Fatal("the agent does not stop")
			return nil
		}
	}, done
}

func (a *ark) shows(options daemon.Options, state string) {
	a.t.Helper()
	a.until("the status is "+state, func() bool {
		var out strings.Builder
		return daemon.Show(options, &out) == nil && strings.Contains(out.String(), state)
	})
}

func (a *ark) until(what string, reached func() bool) {
	a.t.Helper()
	for range 1500 {
		a.mu.Lock()
		done := reached()
		a.mu.Unlock()
		if done {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	a.t.Fatalf("not reached: %s", what)
}

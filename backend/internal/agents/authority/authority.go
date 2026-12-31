package authority

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"net/url"
	"os"
	"sync"
	"time"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
	"github.com/LunarLabsLLC/Ark/packages/contracts/agentapi"
)

const (
	OfAgent = 30 * 24 * time.Hour

	ofServer     = 48 * time.Hour
	renewsServer = 24 * time.Hour
	skew         = time.Hour

	keyBlock         = "PRIVATE KEY"
	certificateBlock = "CERTIFICATE"
	requestBlock     = "CERTIFICATE REQUEST"
)

type Authority struct {
	key         ed25519.PrivateKey
	certificate *x509.Certificate
	host        string
	now         func() time.Time

	mu   sync.Mutex
	leaf *tls.Certificate
	made time.Time
}

func Make(path string) (pin agentapi.Pin, err error) {
	public, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return pin, fault.Wrap("make the key", err)
	}
	if pin, err = agentapi.PinOfKey(public); err != nil {
		return pin, fault.Wrap("read the key", err)
	}
	raw, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return pin, fault.Wrap("write the key", err)
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		return pin, fault.New("the file of the certificate authority exists already; Ark never replaces it, because every machine would have to enroll again")
	}
	if err != nil {
		return pin, fault.Wrap("make the file of the certificate authority", err)
	}
	_, err = file.Write(pem.EncodeToMemory(&pem.Block{Type: keyBlock, Bytes: raw}))
	return pin, fault.Wrap("write the file of the certificate authority", errors.Join(err, file.Sync(), file.Close()))
}

func New(key secret.Secret, address *url.URL, now func() time.Time) (*Authority, error) {
	notOne := fault.New("the file of ARK_AGENT_CA_KEY_FILE has no key that ark-server make-agent-ca made")
	raw, ok := unwrap(key.Reveal(), keyBlock)
	if !ok {
		return nil, notOne
	}
	parsed, err := x509.ParsePKCS8PrivateKey(raw)
	signer, known := parsed.(ed25519.PrivateKey)
	if err != nil || !known {
		return nil, notOne
	}
	pin, err := agentapi.PinOfKey(signer.Public())
	if err != nil {
		return nil, notOne
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Ark agents"}, SubjectKeyId: pin[:20],
		NotBefore: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), NotAfter: time.Date(2076, 1, 1, 0, 0, 0, 0, time.UTC),
		IsCA: true, BasicConstraintsValid: true, MaxPathLenZero: true, KeyUsage: x509.KeyUsageCertSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, signer.Public(), signer)
	if err != nil {
		return nil, fault.Wrap("make the certificate of the authority", err)
	}
	certificate, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, fault.Wrap("read the certificate of the authority", err)
	}
	return &Authority{key: signer, certificate: certificate, host: address.Hostname(), now: now}, nil
}

func unwrap(text, kind string) ([]byte, bool) {
	block, rest := pem.Decode([]byte(text))
	if block == nil || block.Type != kind || len(block.Headers) > 0 || len(rest) > 0 {
		return nil, false
	}
	return block.Bytes, true
}

func (a *Authority) Pin() agentapi.Pin { return agentapi.PinOf(a.certificate.RawSubjectPublicKeyInfo) }

type Request struct {
	Key    agentapi.Pin
	public any
}

func ReadRequest(text string) (Request, bool) {
	raw, ok := unwrap(text, requestBlock)
	if !ok {
		return Request{}, false
	}
	request, err := x509.ParseCertificateRequest(raw)
	if err != nil || request.CheckSignature() != nil {
		return Request{}, false
	}
	public, known := request.PublicKey.(ed25519.PublicKey)
	if !known {
		return Request{}, false
	}
	key, err := agentapi.PinOfKey(public)
	return Request{Key: key, public: public}, err == nil
}

func (a *Authority) Sign(agent string, request Request) (certificate string, expires time.Time, err error) {
	der, expires, err := a.issue(&x509.Certificate{
		Subject: pkix.Name{CommonName: agent}, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}, request.public, OfAgent)
	return string(pem.EncodeToMemory(&pem.Block{Type: certificateBlock, Bytes: der})), expires, err
}

func (a *Authority) issue(template *x509.Certificate, public any, lasts time.Duration) (der []byte, expires time.Time, err error) {
	serial := make([]byte, 16)
	_, _ = rand.Read(serial)
	now := a.now()
	template.SerialNumber, template.KeyUsage, template.BasicConstraintsValid = new(big.Int).SetBytes(serial), x509.KeyUsageDigitalSignature, true
	template.NotBefore, template.NotAfter = now.Add(-skew), now.Add(lasts).Truncate(time.Second)
	der, err = x509.CreateCertificate(rand.Reader, template, a.certificate, public, a.key)
	return der, template.NotAfter, fault.Wrap("sign a certificate", err)
}

func (a *Authority) TLS() *tls.Config {
	agents := x509.NewCertPool()
	agents.AddCert(a.certificate)
	return &tls.Config{
		MinVersion: tls.VersionTLS13, GetCertificate: a.serve, ClientAuth: tls.VerifyClientCertIfGiven, ClientCAs: agents, SessionTicketsDisabled: true, Time: a.now,
	}
}

func (a *Authority) serve(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.leaf != nil && a.now().Sub(a.made) < renewsServer {
		return a.leaf, nil
	}
	public, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, fault.Wrap("make the key of the port for agents", err)
	}
	template := &x509.Certificate{ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, DNSNames: []string{a.host}}
	if ip := net.ParseIP(a.host); ip != nil {
		template.DNSNames, template.IPAddresses = nil, []net.IP{ip}
	}
	der, _, err := a.issue(template, public, ofServer)
	if err != nil {
		return nil, err
	}
	a.leaf, a.made = &tls.Certificate{Certificate: [][]byte{der, a.certificate.Raw}, PrivateKey: key}, a.now()
	return a.leaf, nil
}

type Holder struct {
	Agent   string
	Key     agentapi.Pin
	Expired bool
}

func (a *Authority) Holder(state *tls.ConnectionState) (h Holder, ok bool) {
	if state == nil || len(state.VerifiedChains) == 0 {
		return h, false
	}
	leaf := state.VerifiedChains[0][0]
	return Holder{Agent: leaf.Subject.CommonName, Key: agentapi.PinOf(leaf.RawSubjectPublicKeyInfo), Expired: a.now().After(leaf.NotAfter)}, true
}

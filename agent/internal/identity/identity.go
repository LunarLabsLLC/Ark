package identity

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"io/fs"
	"path/filepath"
	"sync"
	"time"

	"github.com/LunarLabsLLC/Ark/agent/internal/disk"
	"github.com/LunarLabsLLC/Ark/packages/contracts/agentapi"
)

const (
	identityFile   = "identity.json"
	connectionFile = "connection.json"
	renewsBefore   = 20 * 24 * time.Hour
)

var ErrNotEnrolled = errors.New("this machine has not enrolled; make a token in Ark and run ark-agent enroll")

type Identity struct {
	Address     string       `json:"address"`
	Authority   agentapi.Pin `json:"authority"`
	Agent       string       `json:"agent"`
	Key         []byte       `json:"key"`
	Certificate string       `json:"certificate"`
}

func New(address string, authority agentapi.Pin, agent string) (Identity, error) {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return Identity{}, err
	}
	return Identity{Address: address, Authority: authority, Agent: agent, Key: key.Seed()}, nil
}

func (i Identity) signer() ed25519.PrivateKey { return ed25519.NewKeyFromSeed(i.Key) }

func (i Identity) Request() (string, error) {
	der, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{Subject: pkix.Name{CommonName: i.Agent}}, i.signer())
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: der})), err
}

func (i Identity) Fingerprint() (agentapi.Pin, error) { return agentapi.PinOfKey(i.signer().Public()) }

func (i Identity) TLS() (*tls.Certificate, error) {
	block, _ := pem.Decode([]byte(i.Certificate))
	if block == nil {
		return nil, errors.New("the certificate of this machine cannot be read")
	}
	leaf, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, errors.New("the certificate of this machine cannot be read")
	}
	if public, known := leaf.PublicKey.(ed25519.PublicKey); !known || !public.Equal(i.signer().Public()) {
		return nil, errors.New("the certificate is not for the key of this machine")
	}
	return &tls.Certificate{Certificate: [][]byte{block.Bytes}, PrivateKey: i.signer(), Leaf: leaf}, nil
}

func NeedsRenewal(certificate *tls.Certificate, now time.Time) bool {
	return certificate.Leaf.NotAfter.Sub(now) < renewsBefore
}

func (i Identity) Save(folder string) error {
	return disk.Write(filepath.Join(folder, identityFile), i)
}

func Load(folder string) (i Identity, err error) {
	err = disk.Read(filepath.Join(folder, identityFile), &i)
	if errors.Is(err, fs.ErrNotExist) {
		return i, ErrNotEnrolled
	}
	if err == nil && len(i.Key) != ed25519.SeedSize {
		err = errors.New("the identity of this machine cannot be read")
	}
	return i, err
}

type Connection struct {
	mu     sync.RWMutex
	folder string
	shown  Pair
}

type Pair struct {
	Last string `json:"last"`
	Next string `json:"next"`
}

func (p Pair) String() string { return p.Last + "." + p.Next }

func Begin(folder, first string) error {
	return disk.Write(filepath.Join(folder, connectionFile), Pair{Last: first, Next: agentapi.Random()})
}

func OpenConnection(folder string) (*Connection, error) {
	c := &Connection{folder: folder}
	return c, disk.Read(filepath.Join(folder, connectionFile), &c.shown)
}

func (c *Connection) Use(send func(Pair) error) error {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return send(c.shown)
}

func (c *Connection) Shown() Pair {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.shown
}

func (c *Connection) Advance() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	next := Pair{Last: c.shown.Next, Next: agentapi.Random()}
	if err := disk.Write(filepath.Join(c.folder, connectionFile), next); err != nil {
		return err
	}
	c.shown = next
	return nil
}

package authority_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LunarLabsLLC/Ark/backend/internal/agents/authority"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/config"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
)

func TestThreat2(t *testing.T) {
	t.Run("agent-ca-key-hidden", func(t *testing.T) {
		t.Parallel()
		path := filepath.Join(t.TempDir(), "agents.key")
		pin, err := authority.Make(path)
		if err != nil {
			t.Fatal(err)
		}
		about, err := os.Stat(path)
		if err != nil || about.Mode().Perm() != 0o600 {
			t.Fatalf("the file has the mode %v, %v", about.Mode(), err)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := authority.Make(path); err == nil || !strings.Contains(err.Error(), "exists already") {
			t.Errorf("a second key: %v", err)
		}
		if after, err := os.ReadFile(path); err != nil || string(after) != string(raw) {
			t.Errorf("the key was replaced: %v", err)
		}
		address := &url.URL{Scheme: "https", Host: "agents.example.com:8443"}
		signer, err := authority.New(secret.New(string(raw)), address, time.Now)
		if err != nil || signer.Pin() != pin {
			t.Fatalf("the key of the file: %v", err)
		}
		again, err := authority.New(secret.New(string(raw)), address, time.Now)
		if err != nil || !signer.TLS().ClientCAs.Equal(again.TLS().ClientCAs) {
			t.Errorf("a server that starts again has another authority: %v", err)
		}
		served, err := signer.TLS().GetCertificate(&tls.ClientHelloInfo{})
		if err != nil {
			t.Fatal(err)
		}
		body := strings.Split(string(raw), "\n")[1]
		if shown := fmt.Sprintf("%+v %s", served, pin); strings.Contains(shown, body) {
			t.Error("the port for agents or the output of the command has the key")
		}
		other, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		der, err := x509.MarshalPKCS8PrivateKey(other)
		if err != nil {
			t.Fatal(err)
		}
		for name, text := range map[string]string{
			"nothing": "", "words": "marked words", "half a key": string(raw[:len(raw)/2]), "two keys": string(raw) + string(raw), "more behind it": string(raw) + "marked words",
			"another kind of block": strings.ReplaceAll(string(raw), "PRIVATE KEY", "SECRET KEY"), "another kind of key": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})),
		} {
			if _, err := authority.New(secret.New(text), address, time.Now); err == nil || strings.Contains(err.Error(), "marked") || strings.Contains(err.Error(), body[:20]) {
				t.Errorf("%s: %v", name, err)
			}
		}
		if err := os.Chmod(path, 0o644); err != nil {
			t.Fatal(err)
		}
		settings := map[string]string{"ARK_AGENT_CA_KEY_FILE": path, "ARK_AGENT_URL": address.String()}
		if _, err := config.Load(func(name string) (string, bool) { value, set := settings[name]; return value, set }); err == nil || !strings.Contains(err.Error(), "ARK_AGENT_CA_KEY_FILE") || strings.Contains(err.Error(), body) {
			t.Errorf("a key that everybody can read: %v", err)
		}
	})
}

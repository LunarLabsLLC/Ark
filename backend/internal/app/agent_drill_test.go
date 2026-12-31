package app_test

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/LunarLabsLLC/Ark/backend/internal/agents/authority"
	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/transport"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
)

func TestAgentDrill(t *testing.T) {
	folder, listen := os.Getenv("ARK_AGENT_DRILL"), os.Getenv("ARK_AGENT_DRILL_LISTEN")
	if folder == "" {
		t.Skip("requires the machines of tests/agent/machine.sh")
	}
	db := migrated(t)
	cfg := configure(t, db.application.String())
	cfg.AgentURL = &url.URL{Scheme: "https", Host: "ark.test:8443"}
	s := bare(t, launch(t, db, cfg, nowhere()))
	front(t, listen, strings.TrimPrefix(s.agents, "https://"), filepath.Join(folder, "lose"))

	org := s.organization()
	owner := s.person(org, authz.RoleOwner)
	owner.must(http.MethodPost, org.at("/projects"), object{"slug": "machines", "name": "Machines", "description": ""})
	keep := func(name, content string) {
		if err := os.WriteFile(filepath.Join(folder, name+".new"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(filepath.Join(folder, name+".new"), filepath.Join(folder, name)); err != nil {
			t.Fatal(err)
		}
	}
	keep("person", fmt.Sprintf("header = \"Cookie: %s=%s\"\nheader = \"X-Csrf-Token: %s\"\nheader = \"Origin: %s\"\nheader = \"X-Forwarded-Proto: https\"\nheader = \"Content-Type: application/json\"\n",
		transport.SessionCookie, owner.session, transport.CSRFToken(secret.New(owner.session)), publicURL))
	keep("metrics", s.metrics+"/metrics")
	keep("base", s.api+org.at("/projects/machines/agents"))
	for {
		if _, err := os.Stat(filepath.Join(folder, "stop")); err == nil {
			break
		}
		s.run(`UPDATE sessions SET authenticated_at = now()`)
		keep("log", s.logs.String())
		if text, err := os.ReadFile(filepath.Join(folder, "request")); err == nil {
			keep("expired", s.expired(cfg.AgentURL, string(text)))
		}
		time.Sleep(time.Second)
	}
	s.stop()
	keep("log", s.logs.String())
	keep("database", s.state(s.owner)+s.state(s.owner, "audit_events"))
}

func (s *scene) expired(address *url.URL, text string) string {
	s.t.Helper()
	signer, err := authority.New(secret.New(agentCAKey), address, func() time.Time { return time.Now().Add(-authority.OfAgent - time.Hour) })
	if err != nil {
		s.t.Fatal(err)
	}
	request, ok := authority.ReadRequest(text)
	if !ok {
		s.t.Fatal("the request cannot be read")
	}
	certificate, _, err := signer.Sign(s.value(`SELECT id::text FROM agents`), request)
	if err != nil {
		s.t.Fatal(err)
	}
	return certificate
}

func front(t *testing.T, at, to, lose string) {
	t.Helper()
	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", at)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			outside, err := listener.Accept()
			if err != nil {
				return
			}
			inside, err := new(net.Dialer).DialContext(t.Context(), "tcp", to)
			if err != nil {
				_ = outside.Close()
				continue
			}
			go pass(outside, inside, lose)
		}
	}()
}

func pass(outside, inside net.Conn, lose string) {
	var greeted, asked atomic.Bool
	pump := func(into, from net.Conn, allows func() bool) {
		defer into.Close()
		defer from.Close()
		piece := make([]byte, 32<<10)
		for {
			n, err := from.Read(piece)
			if n > 0 && !allows() {
				return
			}
			if _, failed := into.Write(piece[:n]); failed != nil || err != nil {
				return
			}
		}
	}
	go pump(inside, outside, func() bool {
		if greeted.Load() {
			asked.Store(true)
		}
		return true
	})
	pump(outside, inside, func() bool {
		if asked.Load() && loses(lose) {
			return false
		}
		greeted.Store(true)
		return true
	})
}

func loses(folder string) bool {
	left, err := os.ReadDir(folder)
	return err == nil && len(left) > 0 && os.Remove(filepath.Join(folder, left[0].Name())) == nil
}

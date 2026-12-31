package egress_test

import (
	"bufio"
	"context"
	"io"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/egress"
)

func TestJobProxy(t *testing.T) {
	t.Parallel()
	w := unreachable()
	w.leads(anyName, []string{public})
	ln, err := new(net.ListenConfig).Listen(t.Context(), "tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = egress.ServeProxy(ctx, ln, "storage.test:443", w.Network, egress.Rules{
			Private:  []string{"storage.test:443"},
			Internal: func() []string { return []string{"10.0.0.8:443"} },
		})
	}()
	defer func() { cancel(); <-done }()
	request := func(method, authority, want string) {
		t.Helper()
		c, err := (&net.Dialer{Timeout: time.Second}).DialContext(ctx, "tcp4", ln.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(time.Second))
		if _, err := io.WriteString(c, method+" "+authority+" HTTP/1.1\r\nHost: storage.test:443\r\n\r\n"); err != nil {
			t.Fatal(err)
		}
		status, err := bufio.NewReader(c).ReadString('\n')
		if err != nil || !strings.Contains(status, want) {
			t.Fatalf("%s %s: got %q, %v", method, authority, status, err)
		}
	}
	for _, other := range []string{"other.test:443", "storage.test:444", "storage.test:443@other.test:443", "127.0.0.1:443", "[::1]:443"} {
		request("CONNECT", other, "403")
	}
	request("GET", "http://storage.test:443/", "403")
	if w.connections() != nil {
		t.Fatal("wrong origin reached the network")
	}
	w.leads("storage.test", []string{public}, []string{"10.0.0.8"})
	request("CONNECT", "storage.test:443", "502")
	if !slices.Equal(w.connections(), []string{public + ":443"}) {
		t.Fatal("first address was not dialed exactly once")
	}
	request("CONNECT", "storage.test:443", "502")
	if w.connections() != nil {
		t.Fatal("rebound name reached the database")
	}
	for _, address := range never {
		w.leads("storage.test", []string{public, address})
		request("CONNECT", "storage.test:443", "502")
		if w.connections() != nil {
			t.Errorf("connected despite forbidden address %s", address)
		}
	}
}

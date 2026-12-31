package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var forbidden = regexp.MustCompile(`\s(os/exec\.|os\.StartProcess|syscall\.(forkExec|Exec|StartProcess|forkAndExecInChild)|net\.(Listen|FileListener|ListenPacket|\(\*ListenConfig\))|golang\.org/x/sys/unix\.([bB]ind|[lL]isten|[cC]onnect|[sS]end(to|msg))|plugin\.)\S*`)

const planted = `package main

import "golang.org/x/sys/unix"

func main() {
	at := &unix.SockaddrInet4{Port: 1}
	socket, _ := unix.Socket(unix.AF_INET, unix.SOCK_STREAM, 0)
	println(unix.Bind(socket, at), unix.Listen(socket, 1), unix.Connect(socket, at), unix.Sendto(socket, nil, 0, at))
}
`

func symbols(t *testing.T, program string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "program")
	if out, err := exec.CommandContext(t.Context(), "go", "build", "-o", path, program).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	out, err := exec.CommandContext(t.Context(), "go", "tool", "nm", path).Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func TestThreat17(t *testing.T) {
	t.Run("agent-order-list", func(t *testing.T) {
		if testing.Short() {
			t.Skip("builds three programs")
		}
		agent := symbols(t, ".")
		if found := forbidden.FindAllString(agent, -1); len(found) > 0 {
			t.Errorf("the agent can start a program or listen: %q", found)
		}
		if !strings.Contains(agent, "agent/internal/daemon.Run") || !forbidden.MatchString(symbols(t, "../../../backend/cmd/ark-server")) {
			t.Error("the search finds nothing at all")
		}
		plant := filepath.Join(t.TempDir(), "main.go")
		if err := os.WriteFile(plant, []byte(planted), 0o600); err != nil {
			t.Fatal(err)
		}
		found := strings.ToLower(strings.Join(forbidden.FindAllString(symbols(t, plant), -1), ""))
		for _, call := range []string{"bind", "listen", "connect", "sendto"} {
			if !strings.Contains(found, "sys/unix."+call) {
				t.Errorf("the search does not find unix.%s in %q", call, found)
			}
		}
	})
}

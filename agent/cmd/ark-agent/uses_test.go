package main

import (
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var forbidden = regexp.MustCompile(`\s(os/exec\.|os\.StartProcess|syscall\.(forkExec|Exec|StartProcess|forkAndExecInChild)|net\.(Listen|FileListener|ListenPacket|\(\*ListenConfig\))|plugin\.)\S*`)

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
			t.Skip("builds two programs")
		}
		agent := symbols(t, ".")
		if found := forbidden.FindAllString(agent, -1); len(found) > 0 {
			t.Errorf("the agent can start a program or listen: %q", found)
		}
		if !strings.Contains(agent, "agent/internal/daemon.Run") || !forbidden.MatchString(symbols(t, "../../../backend/cmd/ark-server")) {
			t.Error("the search finds nothing at all")
		}
	})
}

package policy

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/LunarLabsLLC/Ark/packages/contracts/agentapi"
)

func TestRead(t *testing.T) {
	ours := uint32(os.Getuid())
	const scan = `allowed_orders = ["inventory.scan"]`
	for name, c := range map[string]struct {
		text    string
		mode    os.FileMode
		folder  os.FileMode
		owner   uint32
		problem string
		allowed []string
	}{
		"allowed":                {"# Ark\n\n" + scan + " # why\n", 0o644, 0o755, ours, "", []string{"inventory.scan"}},
		"nothing allowed":        {"allowed_orders = []\n", 0o644, 0o755, ours, "", []string{}},
		"an empty file":          {"", 0o600, 0o755, ours, "", []string{}},
		"another owner":          {scan, 0o644, 0o755, ours + 1, agentapi.PolicyOpen, []string{}},
		"a file for its group":   {scan, 0o664, 0o755, ours, agentapi.PolicyOpen, []string{}},
		"a file for everybody":   {scan, 0o646, 0o755, ours, agentapi.PolicyOpen, []string{}},
		"a folder for everybody": {scan, 0o644, 0o777, ours, agentapi.PolicyOpen, []string{}},
		"an unknown setting":     {scan + "\nhooks = []", 0o644, 0o755, ours, agentapi.PolicyInvalid, []string{}},
		"an unknown order":       {`allowed_orders = ["inventory.scan", "shell.run"]`, 0o644, 0o755, ours, agentapi.PolicyInvalid, []string{}},
		"the setting twice":      {scan + "\n" + scan, 0o644, 0o755, ours, agentapi.PolicyInvalid, []string{}},
		"a table":                {"[orders]\n" + scan, 0o644, 0o755, ours, agentapi.PolicyInvalid, []string{}},
		"no list":                {`allowed_orders = "inventory.scan"`, 0o644, 0o755, ours, agentapi.PolicyInvalid, []string{}},
		"an open list":           {`allowed_orders = ["inventory.scan"`, 0o644, 0o755, ours, agentapi.PolicyInvalid, []string{}},
	} {
		folder := filepath.Join(t.TempDir(), "ark")
		path := filepath.Join(folder, "agent.toml")
		if err := os.Mkdir(folder, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(c.text), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, c.mode); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(folder, c.folder); err != nil {
			t.Fatal(err)
		}
		if got := Read(path, c.owner); got.Problem != c.problem || !slices.Equal(got.AllowedOrders, c.allowed) {
			t.Errorf("%s: %+v, want %q %q", name, got, c.problem, c.allowed)
		}
	}
	folder := t.TempDir()
	if err := os.Chmod(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc/hostname", filepath.Join(folder, "link")); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		"/nowhere/agent.toml": agentapi.PolicyMissing, filepath.Join(folder, "agent.toml"): agentapi.PolicyMissing, filepath.Join(folder, "link"): agentapi.PolicyInvalid,
	} {
		if got := Read(path, ours); got.Problem != want || len(got.AllowedOrders) != 0 {
			t.Errorf("%s: %+v, want %q", path, got, want)
		}
	}
}

package inventory

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LunarLabsLLC/Ark/packages/contracts/agentapi"
)

func processes(t *testing.T, mounts string, names ...string) string {
	t.Helper()
	proc := t.TempDir()
	files := map[string]string{"filesystems": "nodev\tproc\nnodev\ttmpfs\nnodev\toverlay\n\text4\n\tsquashfs\n", "1/mountinfo": mounts}
	for i, name := range names {
		files[fmt.Sprintf("%d/comm", i+2)] = name + "\n"
	}
	for path, text := range files {
		path = filepath.Join(proc, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return proc
}

func TestScan(t *testing.T) {
	proc := processes(t, `21 1 0:20 / / rw - overlay overlay rw
22 21 0:21 / /proc rw - proc proc rw
23 21 8:1 / /with\040space\134 rw shared:1 - ext4 /dev/sda1 rw
24 21 8:2 / /line\012break rw - ext4 /dev/sda2 rw
25 21 0:44 / /far rw - nfs4 host:/ rw
26 21 7:1 / /snap/one ro - squashfs /dev/loop1 ro
27 21 0:45 / /home/me/remote rw - fuse.sshfs me@host:/ rw
28 21 8:3 /etc/hostname /etc/hostname rw - ext4 /dev/sda1 rw
`, "postgres", "postgres", "mariadbd", "bash", "postgres-exporter")
	found, err := Scan(proc)
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, system := range found.FileSystems {
		paths = append(paths, system.Path+" "+system.Type)
		if measured := system.Size != nil && system.Used != nil && *system.Used <= *system.Size; measured != (system.Path == "/") {
			t.Errorf("%s has the size %v", system.Path, system.Size)
		}
	}
	if want := []string{"/ overlay", `/with space\ ext4`, "/far nfs4", "/home/me/remote fuse.sshfs"}; !slices.Equal(paths, want) || found.MoreFileSystems {
		t.Errorf("found %q, want %q", paths, want)
	}
	if want := []string{"mariadb", "postgresql"}; !slices.Equal(found.Databases, want) {
		t.Errorf("found the databases %q, want %q", found.Databases, want)
	}
	if found.ContainerRuntimes == nil {
		t.Error("the list of container runtimes is null")
	}
}

func TestScanHasALimit(t *testing.T) {
	var short, long, escaped strings.Builder
	for i := range 2 * agentapi.MostSystems {
		fmt.Fprintf(&short, "1 1 8:1 / /m%d rw - ext4 /dev/sda1 rw\n", i)
		fmt.Fprintf(&long, "1 1 8:1 / /%s%d rw - ext4 /dev/sda1 rw\n", strings.Repeat("ä", 900), i)
		fmt.Fprintf(&escaped, "1 1 0:45 / /%s%d rw - fuse.%s me rw\n", strings.Repeat("&", 980), i, strings.Repeat("<", 155))
	}
	for _, mounts := range []string{short.String(), long.String(), escaped.String()} {
		found, err := Scan(processes(t, mounts))
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(found)
		if err != nil {
			t.Fatal(err)
		}
		if n := len(found.FileSystems); n == 0 || n > agentapi.MostSystems || !found.MoreFileSystems || len(raw) > longestReport+1<<10 {
			t.Errorf("%d file systems with %d bytes, more=%v", n, len(raw), found.MoreFileSystems)
		}
		for _, system := range found.FileSystems {
			if len(system.Type) > agentapi.LongestType {
				t.Errorf("a type has %d characters", len(system.Type))
			}
		}
	}
	if _, err := Scan(processes(t, "nonsense\n")); err == nil {
		t.Error("a list of mounts that cannot be read is an empty inventory")
	}
}

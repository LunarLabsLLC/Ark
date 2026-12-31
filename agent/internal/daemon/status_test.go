package daemon

import (
	"path/filepath"
	"testing"

	"github.com/LunarLabsLLC/Ark/agent/internal/disk"
)

func TestTheLastStateStays(t *testing.T) {
	s := &status{path: filepath.Join(t.TempDir(), "status.json")}
	if !s.set(Expired, false) || !s.set(Connected, false) || !s.set(Stopped, true) {
		t.Error("a new state changes nothing")
	}
	for _, later := range []string{Unconfirmed, Connected, Unreachable} {
		if s.set(later, false) {
			t.Errorf("%s comes after the last state", later)
		}
	}
	stored := &status{}
	if err := disk.Read(s.path, stored); err != nil || stored.State != Stopped {
		t.Errorf("the stored state is %q, %v", stored.State, err)
	}
}

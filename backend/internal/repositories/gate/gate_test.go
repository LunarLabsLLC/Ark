package gate

import (
	"errors"
	"testing"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/bucket"
	"github.com/LunarLabsLLC/Ark/packages/engine"
)

func TestGate(t *testing.T) {
	if open := Release(); len(open) != 0 {
		t.Errorf("G1 is closed, but a release has the approvals %v", open)
	}
	approved := engine.New([]engine.Approval{{Platform: engine.Platform(), Digest: engine.Digest}})
	for _, kind := range bucket.Kinds {
		for name, c := range map[string]struct {
			engine engine.Engine
			open   []Approval
			opens  bool
		}{
			"both approvals":     {approved, []Approval{{engine.Digest, kind}}, true},
			"another restic":     {approved, []Approval{{"0" + engine.Digest[1:], kind}}, false},
			"no storage":         {approved, nil, false},
			"no platform":        {engine.New(nil), []Approval{{engine.Digest, kind}}, false},
			"what a release has": {engine.New(engine.Release()), Release(), false},
		} {
			g := New(c.engine, c.open)
			for _, provider := range []string{kind, kind + "-home"} {
				if g.Opens(provider) != c.opens {
					t.Errorf("%s, %s: opens is %v", provider, name, !c.opens)
				}
				if err := g.Check(provider); (err == nil) != c.opens || err != nil && !errors.Is(err, problem.Conflict("gate_closed", "")) {
					t.Errorf("%s, %s: %v", provider, name, err)
				}
			}
			for _, other := range bucket.Kinds {
				if other != kind && g.Opens(other) {
					t.Errorf("the approval of %s opens %s", kind, other)
				}
			}
		}
	}
	g := New(approved, []Approval{{engine.Digest, "minio"}})
	if err := g.Check("ceph", "minio-home"); err != nil {
		t.Errorf("one usable storage beside another: %v", err)
	}
	if g.Check() == nil {
		t.Error("an organization without a storage passes")
	}
}

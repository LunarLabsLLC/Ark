package gate

import (
	"slices"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/bucket"
	"github.com/LunarLabsLLC/Ark/packages/engine"
)

type Approval struct {
	Digest string
	Kind   string
}

func Release() []Approval { return nil }

type Gate struct {
	engine engine.Engine
	open   []Approval
}

func New(programs engine.Engine, open []Approval) Gate {
	return Gate{engine: programs, open: slices.Clone(open)}
}

func (g Gate) Opens(provider string) bool {
	return g.engine.Allows(engine.Platform()) && slices.Contains(g.open, Approval{Digest: engine.Digest, Kind: bucket.KindOf(provider)})
}

func (g Gate) Check(providers ...string) error {
	if !slices.ContainsFunc(providers, g.Opens) {
		return problem.Conflict("gate_closed", "This version of Ark does not create repositories yet. Recovery kits and repositories open with a later release.")
	}
	return nil
}

package gate

import (
	"slices"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
)

func Release() []string { return nil }

type Gate struct{ approved []string }

func New(approved []string) Gate { return Gate{slices.Clone(approved)} }

func (g Gate) Check(kinds ...string) error {
	if len(g.approved) == 0 || slices.ContainsFunc(kinds, func(kind string) bool { return !slices.Contains(g.approved, kind) }) {
		return problem.Conflict("gate_closed", "This version of Ark does not work with machines yet. Agents open with a later release.")
	}
	return nil
}

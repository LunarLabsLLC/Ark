package gate

import (
	"errors"
	"testing"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/packages/contracts/agentapi"
)

func TestGate(t *testing.T) {
	if approved := Release(); len(approved) != 0 {
		t.Errorf("G3 is closed, but a release has the approvals %v", approved)
	}
	for name, c := range map[string]struct {
		approved, asked []string
		opens           bool
	}{
		"what a release has":            {Release(), nil, false},
		"an order without any approval": {nil, []string{agentapi.InventoryScan}, false},
		"an approved order":             {agentapi.OrderKinds, []string{agentapi.InventoryScan}, true},
		"the channel of agents":         {agentapi.OrderKinds, nil, true},
		"an order without its approval": {agentapi.OrderKinds, []string{"backup.run"}, false},
	} {
		if err := New(c.approved).Check(c.asked...); (err == nil) != c.opens || err != nil && !errors.Is(err, problem.Conflict("gate_closed", "")) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

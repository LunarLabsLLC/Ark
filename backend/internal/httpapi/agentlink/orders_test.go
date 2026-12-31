package agentlink_test

import (
	"encoding/json"
	"maps"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/LunarLabsLLC/Ark/packages/contracts"
	"github.com/LunarLabsLLC/Ark/packages/contracts/agentapi"
)

func kindsOf(t *testing.T, contract []byte, name string) (kinds, fields []string) {
	t.Helper()
	doc, err := openapi3.NewLoader().LoadFromData(contract)
	if err != nil {
		t.Fatal(err)
	}
	order := doc.Components.Schemas[name].Value
	for _, kind := range order.Properties["kind"].Value.Enum {
		kinds = append(kinds, kind.(string))
	}
	return kinds, slices.Sorted(maps.Keys(order.Properties))
}

func TestThreat17(t *testing.T) {
	t.Run("agent-order-list", func(t *testing.T) {
		t.Parallel()
		page, err := os.ReadFile("../../../../docs/security/threat-model.md")
		if err != nil {
			t.Fatal(err)
		}
		_, block, found := strings.Cut(string(page), "\n```orders\n")
		block, _, closed := strings.Cut(block, "\n```")
		reviewed := strings.Fields(block)
		if !found || !closed || len(reviewed) == 0 {
			t.Fatal("the threat model has no reviewed list of orders")
		}
		var definition string
		s := newScene(t)
		s.row([]any{&definition}, `SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conname = 'agent_orders_kind'`)
		var stored []string
		for _, match := range regexp.MustCompile(`'([^']+)'`).FindAllStringSubmatch(definition, -1) {
			stored = append(stored, match[1])
		}
		sent, fields := kindsOf(t, contracts.Agents, "Order")
		shown, _ := kindsOf(t, contracts.OpenAPI, "AgentOrder")
		for where, kinds := range map[string][]string{"database": stored, "contract for agents": sent, "contract for people": shown, "code": agentapi.OrderKinds} {
			if !slices.Equal(slices.Sorted(slices.Values(kinds)), slices.Sorted(slices.Values(reviewed))) {
				t.Errorf("the %s has the orders %q, but %q were reviewed", where, kinds, reviewed)
			}
		}
		if want := []string{"kind", "number"}; !slices.Equal(fields, want) {
			t.Errorf("an order has the fields %q in the contract, want %q", fields, want)
		}
		raw, err := json.Marshal(agentapi.Order{})
		if err != nil {
			t.Fatal(err)
		}
		if order := reflect.TypeFor[agentapi.Order](); string(raw) != `{"number":0,"kind":""}` || order.NumField() != 2 {
			t.Errorf("an order is %s", raw)
		}
		if _, err := s.pool.Exec(t.Context(), `INSERT INTO agent_orders (agent_id, organization_id, number, kind, ordered_by) SELECT id, organization_id, 1, 'shell.run', created_by FROM agents WHERE id = $1`, s.machine("one")); err == nil {
			t.Error("the database takes an order of another kind")
		}
	})
}

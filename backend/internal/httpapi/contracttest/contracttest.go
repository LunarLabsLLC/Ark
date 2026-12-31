package contracttest

import (
	"encoding/json"
	"mime"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/LunarLabsLLC/Ark/packages/contracts"
)

func Documented(t testing.TB) map[string]*openapi3.Operation {
	t.Helper()
	return operationsOf(t, contracts.OpenAPI)
}

func ForAgents(t testing.TB) map[string]*openapi3.Operation {
	t.Helper()
	return operationsOf(t, contracts.Agents)
}

func operationsOf(t testing.TB, contract []byte) map[string]*openapi3.Operation {
	t.Helper()
	doc, err := openapi3.NewLoader().LoadFromData(contract)
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.Validate(t.Context()); err != nil {
		t.Fatal(err)
	}
	operations := map[string]*openapi3.Operation{}
	for path, item := range doc.Paths.Map() {
		servers := item.Servers
		if len(servers) == 0 {
			servers = doc.Servers
		}
		for method, operation := range item.Operations() {
			operations[method+" "+strings.TrimSuffix(servers[0].URL, "/")+path] = operation
		}
	}
	return operations
}

func Matches(t testing.TB, name string, operation *openapi3.Operation, status int, header http.Header, body string) {
	t.Helper()
	answer := operation.Responses.Status(status)
	if answer == nil {
		if status < http.StatusBadRequest {
			t.Errorf("%s answers with the undocumented status %d", name, status)
			return
		}
		answer = operation.Responses.Default()
	}
	if len(answer.Value.Content) == 0 {
		if body != "" {
			t.Errorf("%s answers %d with a body, but documents none", name, status)
		}
		return
	}
	mediaType, _, err := mime.ParseMediaType(header.Get("Content-Type"))
	if err != nil {
		t.Errorf("%s answers %d without a content type", name, status)
		return
	}
	content := answer.Value.Content[mediaType]
	if content == nil {
		t.Errorf("%s answers %d with undocumented %s", name, status, mediaType)
		return
	}
	if !slices.Contains([]string{"application/json", "application/problem+json"}, mediaType) {
		return
	}
	var value any
	if err := json.Unmarshal([]byte(body), &value); err != nil {
		t.Errorf("%s answers %d with something else than JSON", name, status)
		return
	}
	if err := content.Schema.Value.VisitJSON(value); err != nil {
		t.Errorf("%s answers %d outside of its contract: %v", name, status, err)
	}
}

func Accepts(t testing.TB, name string, operation *openapi3.Operation, body any) {
	t.Helper()
	if operation.RequestBody == nil {
		return
	}
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	if err := operation.RequestBody.Value.Content["application/json"].Schema.Value.VisitJSON(value); err != nil {
		t.Errorf("%s documents another body: %v", name, err)
	}
}

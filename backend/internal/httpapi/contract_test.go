package httpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/router"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/transport"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/telemetry"
	"github.com/LunarLabsLLC/Ark/packages/contracts"
)

const pages = "GET /{path...}"

func documented(t *testing.T) map[string]*openapi3.Operation {
	t.Helper()
	doc, err := openapi3.NewLoader().LoadFromData(contracts.OpenAPI)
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

func isList(operation *openapi3.Operation) bool {
	for status, answer := range operation.Responses.Map() {
		if content := answer.Value.Content.Get("application/json"); strings.HasPrefix(status, "2") && content != nil && content.Schema.Value.Properties["next_cursor"] != nil {
			return true
		}
	}
	return false
}

func queryParameters(operation *openapi3.Operation) []string {
	var names []string
	for _, parameter := range operation.Parameters {
		if parameter.Value.In == openapi3.ParameterInQuery {
			names = append(names, parameter.Value.Name)
		}
	}
	return names
}

func TestRoutesMatchContract(t *testing.T) {
	operations := documented(t)
	for _, route := range httpapi.Routes(nil, nil) {
		name := route.Pattern()
		if name == pages {
			continue
		}
		operation := operations[name]
		delete(operations, name)
		if operation == nil {
			t.Errorf("%s is served but not documented", name)
			continue
		}
		if public := operation.Security != nil && len(*operation.Security) == 0; public != (route.Access == router.Everyone) {
			t.Errorf("%s documents public=%v but has access rule %v", name, public, route.Access)
		}
		if body := operation.RequestBody != nil; body != (route.MaxBody > 0) {
			t.Errorf("%s documents body=%v but accepts %d bytes", name, body, route.MaxBody)
		}
		if list := isList(operation); list != route.List {
			t.Errorf("%s documents list=%v but serves list=%v", name, list, route.List)
		}
		if documented, read := slices.Sorted(slices.Values(queryParameters(operation))), slices.Sorted(slices.Values(route.QueryNames())); !slices.Equal(documented, read) {
			t.Errorf("%s documents the query parameters %v but reads %v", name, documented, read)
		}
	}
	for name := range operations {
		t.Errorf("%s is documented but not served", name)
	}
}

func TestAnswersMatchContract(t *testing.T) {
	noPages := func(*transport.Request) error { return problem.NoSuchRoute() }
	for _, failure := range []error{nil, errors.New("no database")} {
		handler, err := router.New(httpapi.Routes(func(context.Context) error { return failure }, noPages),
			router.Options{Log: slog.New(slog.DiscardHandler), Durations: telemetry.NewRequestDurations(prometheus.NewRegistry())})
		if err != nil {
			t.Fatal(err)
		}
		for name, operation := range documented(t) {
			method, path, _ := strings.Cut(name, " ")
			for _, body := range []string{"", "refused"} {
				w := httptest.NewRecorder()
				handler.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body)))
				want := http.StatusOK
				if body != "" {
					want = http.StatusRequestEntityTooLarge
				} else if failure != nil && path == "/readyz" {
					want = http.StatusServiceUnavailable
				}
				if w.Code != want {
					t.Errorf("%s with body %q = %d, want %d", name, body, w.Code, want)
				}
				matches(t, name, operation, w)
			}
		}
	}
}

func matches(t *testing.T, name string, operation *openapi3.Operation, w *httptest.ResponseRecorder) {
	t.Helper()
	answer := operation.Responses.Status(w.Code)
	if answer == nil {
		answer = operation.Responses.Default()
	}
	mediaType, _, err := mime.ParseMediaType(w.Header().Get("Content-Type"))
	if err != nil {
		t.Fatal(err)
	}
	content := answer.Value.Content[mediaType]
	if content == nil {
		t.Errorf("%s answers %d with undocumented %s", name, w.Code, mediaType)
		return
	}
	if !slices.Contains([]string{"application/json", "application/problem+json"}, mediaType) {
		return
	}
	var body any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if err := content.Schema.Value.VisitJSON(body); err != nil {
		t.Errorf("%s answers %d with %s: %v", name, w.Code, w.Body, err)
	}
}

package httpapi_test

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/contracttest"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/router"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/transport"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/telemetry"
)

const pages = "GET /{path...}"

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
	operations := contracttest.Documented(t)
	for _, route := range httpapi.Routes(httpapi.Services{Accounts: &identity.Service{}}) {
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
		if public := operation.Security != nil && len(*operation.Security) == 0; public != (route.Access < router.SignedIn) {
			t.Errorf("%s documents public=%v but has access rule %v", name, public, route.Access)
		}
		takesKeys := operation.Security != nil && slices.ContainsFunc(*operation.Security, func(one openapi3.SecurityRequirement) bool { return one["apiKey"] != nil })
		if takesKeys != (route.Access == router.Member && !route.Changes()) {
			t.Errorf("%s documents keys=%v", name, takesKeys)
		}
		recent, renewed := strings.Contains(operation.Description, "from the last hour"), strings.Contains(operation.Description, "from the last five minutes")
		if !strings.Contains(operation.Description, string(route.Needs)) || recent != (route.Recent && !route.New) || renewed != route.New {
			t.Errorf("%s needs %q, recent=%v and new=%v, but documents: %s", name, route.Needs, route.Recent, route.New, operation.Description)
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
		routes := httpapi.Routes(httpapi.Services{Ready: func(context.Context) error { return failure }, Web: noPages, Accounts: &identity.Service{}})
		handler, err := router.New(routes,
			router.Options{Log: slog.New(slog.DiscardHandler), Durations: telemetry.NewRequestDurations(prometheus.NewRegistry())})
		if err != nil {
			t.Fatal(err)
		}
		for name, operation := range contracttest.Documented(t) {
			method, path, _ := strings.Cut(name, " ")
			if public := operation.Security != nil && len(*operation.Security) == 0; !public || strings.HasPrefix(path, "/api/v1/auth") || path == "/api/v1/setup" {
				continue
			}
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
				contracttest.Matches(t, name, operation, w.Code, w.Header(), w.Body.String())
			}
		}
	}
}

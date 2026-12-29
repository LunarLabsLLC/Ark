package webapp_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/transport"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/webapp"
)

func visit(t *testing.T, handler transport.Handler, path string) (*httptest.ResponseRecorder, error) {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/"+path, nil)
	r.SetPathValue("path", path)
	w := httptest.NewRecorder()
	return w, handler(&transport.Request{Request: r, W: w})
}

func TestOnlyFilesOfTheBuildAreServed(t *testing.T) {
	const policy = "default-src 'none'; script-src 'self'; style-src 'self'; font-src 'self'; img-src 'self'; connect-src 'self'; " +
		"manifest-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'"
	planted := &fstest.MapFile{Data: []byte("planted")}
	handler := webapp.Handler(fstest.MapFS{
		"index.html": {Data: []byte("<h1>Ark</h1>")}, "assets/main.js": {Data: []byte("start()")}, "apis.html": {Data: []byte("apis")},
		"assets/index.html": planted, "api/v1/nothing": planted, "api/index.html": planted,
	})
	for path, want := range map[string]string{"": "<h1>Ark</h1>", "assets/main.js": "start()", "apis.html": "apis"} {
		w, err := visit(t, handler, path)
		if err != nil || w.Body.String() != want {
			t.Errorf("%q = %v %s", path, err, w.Body)
		}
		if got := w.Header().Get("Content-Security-Policy"); got != policy {
			t.Errorf("%q has the policy %q", path, got)
		}
	}
	for _, path := range []string{"assets", "assets/", "missing.js", "../webapp.go", "index.html", "assets/index.html", "api", "api/", "api/v1/nothing", "api/index.html"} {
		_, err := visit(t, handler, path)
		if p, ok := errors.AsType[*problem.Error](err); !ok || p.Status != http.StatusNotFound {
			t.Errorf("%q: %v", path, err)
		}
	}
}

func TestTheBinaryContainsAPage(t *testing.T) {
	files, err := webapp.Files()
	if err != nil {
		t.Fatal(err)
	}
	w, err := visit(t, webapp.Handler(files), "")
	if err != nil || !strings.Contains(w.Body.String(), "<title>") || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") {
		t.Errorf("page = %v %v %s", err, w.Header(), w.Body)
	}
}

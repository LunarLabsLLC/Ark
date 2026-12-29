package webapp

import (
	"cmp"
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"

	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/transport"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
)

//go:embed all:bundle
var bundle embed.FS

const policy = "default-src 'none'; script-src 'self'; style-src 'self'; font-src 'self'; img-src 'self'; connect-src 'self'; " +
	"manifest-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'"

const index = "index.html"

func Files() (fs.FS, error) {
	if _, err := fs.Stat(bundle, "bundle/dist/index.html"); err == nil {
		return fs.Sub(bundle, "bundle/dist")
	}
	return fs.Sub(bundle, "bundle/placeholder")
}

func Handler(files fs.FS) transport.Handler {
	return func(rq *transport.Request) error {
		name := rq.PathValue("path")
		if name == "api" || strings.HasPrefix(name, "api/") || path.Base(name) == index {
			return problem.NoSuchRoute()
		}
		name = cmp.Or(name, index)
		if info, err := fs.Stat(files, name); err != nil || !info.Mode().IsRegular() {
			return problem.NoSuchRoute()
		}
		rq.W.Header().Set("Content-Security-Policy", policy)
		http.ServeFileFS(rq.W, rq.Request, files, name)
		return nil
	}
}

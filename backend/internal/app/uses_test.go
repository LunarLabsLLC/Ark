package app_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

var watched = map[string][]string{
	"flag":                  nil,
	"golang.org/x/sys/unix": nil,
	"os":                    nil,
	"os/exec":               nil,
	"os/signal":             nil,
	"plugin":                nil,
	"syscall":               nil,
	"unsafe":                nil,
	"context":               {"AfterFunc"},
	"net/http":              {"DefaultClient", "DefaultTransport", "Get", "Head", "Post", "PostForm", "ProxyFromEnvironment"},
	"time":                  {"AfterFunc", "NewTicker", "NewTimer", "Tick"},
}

var reviewedUses = []string{
	"code backend/cmd/ark-server/main.go load os.LookupEnv",
	"code backend/cmd/ark-server/main.go main os.Args",
	"code backend/cmd/ark-server/main.go main os.Exit",
	"code backend/cmd/ark-server/main.go main os.Stderr",
	"code backend/cmd/ark-server/main.go run os/signal.NotifyContext",
	"code backend/cmd/ark-server/main.go run syscall.SIGINT",
	"code backend/cmd/ark-server/main.go run syscall.SIGTERM",
	"code backend/cmd/ark-server/main.go serve os.Stdout",
	"code backend/internal/app/app.go Serve Go",
	"code backend/internal/app/app.go prepareDataDir os.CreateTemp",
	"code backend/internal/app/app.go prepareDataDir os.MkdirAll",
	"code backend/internal/app/app.go prepareDataDir os.Remove",
	"code backend/internal/app/app.go serve context.AfterFunc",
	"code backend/internal/platform/config/config.go readSecret os.Getegid",
	"code backend/internal/platform/config/config.go readSecret os.Getgroups",
	"code backend/internal/platform/config/config.go readSecret os.O_RDONLY",
	"code backend/internal/platform/config/config.go readSecret os.OpenFile",
	"code backend/internal/platform/config/config.go readSecret syscall.O_NONBLOCK",
	"code backend/internal/platform/config/config.go readSecret syscall.Stat_t",
	"code backend/internal/platform/config/config.go settings os.ReadFile",
	"code backend/internal/platform/database/database.go configuration os.Environ",
	"code backend/internal/platform/fault/fault.go Describe os.ErrDeadlineExceeded",
	"code backend/internal/platform/fault/fault.go Describe syscall.Errno",
}

func differences(t *testing.T, edit ...string) []string {
	t.Helper()
	const format = `{{with .Module}}{{if .Main}}{{range $.GoFiles}}{{$.Dir}}/{{.}}
{{end}}{{range $.IgnoredGoFiles}}{{$.Dir}}/{{.}}
{{end}}{{range $.CgoFiles}}{{$.Dir}}/{{.}}
{{end}}{{end}}{{end}}`
	out, err := exec.CommandContext(t.Context(), "go", "list", "-deps", "-f", format, "../../cmd/ark-server").Output()
	if err != nil {
		t.Fatal(err)
	}
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	surplus := map[string]int{}
	for _, file := range strings.Fields(string(out)) {
		source, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		name, err := filepath.Rel(root, file)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(name, "_test.go") {
			for _, use := range uses(t, name, []byte(strings.NewReplacer(edit...).Replace(string(source)))) {
				surplus[use]++
			}
		}
	}
	for _, use := range reviewedUses {
		surplus[use]--
	}
	var different []string
	for use, number := range surplus {
		if number != 0 {
			different = append(different, fmt.Sprintf("%+d %s", number, use))
		}
	}
	return different
}

func uses(t *testing.T, name string, source []byte) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), name, source, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	imports := map[string]string{}
	for _, spec := range file.Imports {
		from, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			t.Fatal(err)
		}
		as := path.Base(from)
		if spec.Name != nil {
			as = spec.Name.Name
		}
		if _, watch := watched[from]; watch && (as == "." || as == "_") {
			found = append(found, "code "+name+" imports "+from+" as "+as)
		}
		imports[as] = from
	}
	for _, declaration := range file.Decls {
		place := "code " + name + " "
		if function, ok := declaration.(*ast.FuncDecl); ok {
			place += function.Name.Name + " "
		}
		ast.Inspect(declaration, func(node ast.Node) bool {
			switch node := node.(type) {
			case *ast.GoStmt:
				found = append(found, place+"go")
			case *ast.SelectorExpr:
				if node.Sel.Name == "Go" {
					found = append(found, place+"Go")
				}
				if from, ok := node.X.(*ast.Ident); ok {
					names, watch := watched[imports[from.Name]]
					if watch && (names == nil || slices.Contains(names, node.Sel.Name)) {
						found = append(found, place+imports[from.Name]+"."+node.Sel.Name)
					}
				}
			}
			return true
		})
	}
	slices.Sort(found)
	return found
}

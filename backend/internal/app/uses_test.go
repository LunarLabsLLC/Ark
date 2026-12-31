package app_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

type search struct {
	names    map[string][]string
	reviewed []string
}

var hiddenWork = search{
	names: map[string][]string{
		"go":                    nil,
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
	},
	reviewed: []string{
		"code backend/cmd/ark-server/main.go load os.LookupEnv",
		"code backend/cmd/ark-server/main.go main os.Args",
		"code backend/cmd/ark-server/main.go main os.Exit",
		"code backend/cmd/ark-server/main.go main os.Stderr",
		"code backend/cmd/ark-server/main.go run os/signal.NotifyContext",
		"code backend/cmd/ark-server/main.go run syscall.SIGINT",
		"code backend/cmd/ark-server/main.go run syscall.SIGTERM",
		"code backend/cmd/ark-server/main.go logger os.Stdout",
		"code backend/internal/agents/authority/authority.go Make os.ErrExist",
		"code backend/internal/agents/authority/authority.go Make os.O_CREATE",
		"code backend/internal/agents/authority/authority.go Make os.O_EXCL",
		"code backend/internal/agents/authority/authority.go Make os.O_WRONLY",
		"code backend/internal/agents/authority/authority.go Make os.OpenFile",
		"code backend/internal/agents/channel/orders.go Orders time.NewTimer",
		"code backend/internal/app/app.go Serve Go",
		"code backend/internal/app/app.go Serve Go",
		"code backend/internal/app/app.go Serve Go",
		"code backend/internal/app/app.go Serve Go",
		"code backend/internal/app/app.go prepareDataDir os.CreateTemp",
		"code backend/internal/app/app.go prepareDataDir os.MkdirAll",
		"code backend/internal/app/app.go prepareDataDir os.Remove",
		"code backend/internal/app/app.go serve context.AfterFunc",
		"code backend/internal/jobs/worker/presence.go Register os.CreateTemp",
		"code backend/internal/jobs/worker/presence.go Register os.MkdirAll",
		"code backend/internal/jobs/worker/presence.go Register os.Rename",
		"code backend/internal/jobs/worker/presence.go lockFile os.File",
		"code backend/internal/jobs/worker/presence.go lockFile syscall.EWOULDBLOCK",
		"code backend/internal/jobs/worker/presence.go lockFile syscall.Flock",
		"code backend/internal/jobs/worker/presence.go lockFile syscall.LOCK_EX",
		"code backend/internal/jobs/worker/presence.go lockFile syscall.LOCK_NB",
		"code backend/internal/jobs/worker/presence.go recordGone os.ErrNotExist",
		"code backend/internal/jobs/worker/presence.go recordGone os.OpenRoot",
		"code backend/internal/jobs/worker/presence.go recordIfGone os.ErrNotExist",
		"code backend/internal/jobs/worker/presence.go recordIfGone os.ErrNotExist",
		"code backend/internal/jobs/worker/presence.go recordIfGone os.Root",
		"code backend/internal/jobs/worker/worker.go Work Go",
		"code backend/internal/jobs/worker/worker.go os.File",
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
		"code backend/internal/platform/egress/proxy.go ServeProxy context.AfterFunc",
		"code backend/internal/platform/egress/proxy.go ServeProxy context.AfterFunc",
		"code backend/internal/platform/egress/proxy.go ServeProxy go",
		"code backend/internal/runner/runner.go run context.AfterFunc",
		"code backend/internal/runner/runner.go run go",
		"code backend/internal/runner/runner.go Serve go",
		"code backend/internal/runner/runner.go Serve os.Stdin",
		"code backend/internal/runner/socket.go ipcNamespace golang.org/x/sys/unix.Stat",
		"code backend/internal/runner/socket.go ipcNamespace golang.org/x/sys/unix.Stat_t",
		"code backend/internal/runner/socket.go receiveListener golang.org/x/sys/unix.CmsgSpace",
		"code backend/internal/runner/socket.go receiveListener golang.org/x/sys/unix.MSG_CTRUNC",
		"code backend/internal/runner/socket.go receiveListener golang.org/x/sys/unix.ParseSocketControlMessage",
		"code backend/internal/runner/socket.go receiveListener golang.org/x/sys/unix.ParseUnixRights",
		"code backend/internal/runner/socket.go receiveListener os.NewFile",
		"code backend/internal/runner/socket.go sendListener golang.org/x/sys/unix.UnixRights",
		"code packages/engine/engine.go capture os/exec.Cmd",
		"code packages/engine/engine.go execute os.File",
		"code packages/engine/engine.go execute os.Open",
		"code packages/engine/engine.go execute os/exec.CommandContext",
		"code packages/engine/engine.go piped os.File",
		"code packages/engine/engine.go piped os.Pipe",
		"code packages/engine/engine.go verified os.File",
		"code packages/engine/profile.go Platform os.ReadFile",
		"code packages/engine/profile.go Ready golang.org/x/sys/unix.AF_INET6",
		"code packages/engine/profile.go Ready golang.org/x/sys/unix.AF_NETLINK",
		"code packages/engine/profile.go Ready golang.org/x/sys/unix.AF_UNIX",
		"code packages/engine/profile.go Ready golang.org/x/sys/unix.Close",
		"code packages/engine/profile.go Ready golang.org/x/sys/unix.EACCES",
		"code packages/engine/profile.go Ready golang.org/x/sys/unix.EAFNOSUPPORT",
		"code packages/engine/profile.go Ready golang.org/x/sys/unix.EPERM",
		"code packages/engine/profile.go Ready golang.org/x/sys/unix.EPERM",
		"code packages/engine/profile.go Ready golang.org/x/sys/unix.EPERM",
		"code packages/engine/profile.go Ready golang.org/x/sys/unix.Getrlimit",
		"code packages/engine/profile.go Ready golang.org/x/sys/unix.Prlimit",
		"code packages/engine/profile.go Ready golang.org/x/sys/unix.RLIMIT_CORE",
		"code packages/engine/profile.go Ready golang.org/x/sys/unix.RLIMIT_CORE",
		"code packages/engine/profile.go Ready golang.org/x/sys/unix.RLIMIT_CORE",
		"code packages/engine/profile.go Ready golang.org/x/sys/unix.Rlimit",
		"code packages/engine/profile.go Ready golang.org/x/sys/unix.SOCK_CLOEXEC",
		"code packages/engine/profile.go Ready golang.org/x/sys/unix.SOCK_STREAM",
		"code packages/engine/profile.go Ready golang.org/x/sys/unix.ST_NOEXEC",
		"code packages/engine/profile.go Ready golang.org/x/sys/unix.ST_NOEXEC",
		"code packages/engine/profile.go Ready golang.org/x/sys/unix.ST_RDONLY",
		"code packages/engine/profile.go Ready golang.org/x/sys/unix.ST_RDONLY",
		"code packages/engine/profile.go Ready golang.org/x/sys/unix.SYS_IO_URING_SETUP",
		"code packages/engine/profile.go Ready golang.org/x/sys/unix.SYS_OPEN_BY_HANDLE_AT",
		"code packages/engine/profile.go Ready golang.org/x/sys/unix.SYS_SETRLIMIT",
		"code packages/engine/profile.go Ready golang.org/x/sys/unix.Setns",
		"code packages/engine/profile.go Ready golang.org/x/sys/unix.Socket",
		"code packages/engine/profile.go Ready golang.org/x/sys/unix.Statfs",
		"code packages/engine/profile.go Ready golang.org/x/sys/unix.Statfs_t",
		"code packages/engine/profile.go Ready golang.org/x/sys/unix.Syscall",
		"code packages/engine/profile.go Ready golang.org/x/sys/unix.Syscall",
		"code packages/engine/profile.go Ready golang.org/x/sys/unix.TMPFS_MAGIC",
		"code packages/engine/profile.go Ready os.Geteuid",
		"code packages/engine/profile.go Ready os.Getpid",
		"code packages/engine/profile.go Ready os.ReadFile",
		"code packages/engine/profile.go Ready os.ReadFile",
		"code packages/engine/profile.go Ready os.Readlink",
		"code packages/engine/profile.go privateMounts golang.org/x/sys/unix.ST_NODEV",
		"code packages/engine/profile.go privateMounts golang.org/x/sys/unix.ST_NODEV",
		"code packages/engine/profile.go privateMounts golang.org/x/sys/unix.ST_NOEXEC",
		"code packages/engine/profile.go privateMounts golang.org/x/sys/unix.ST_NOEXEC",
		"code packages/engine/profile.go privateMounts golang.org/x/sys/unix.ST_NOSUID",
		"code packages/engine/profile.go privateMounts golang.org/x/sys/unix.ST_NOSUID",
		"code packages/engine/profile.go privateMounts golang.org/x/sys/unix.ST_RDONLY",
		"code packages/engine/profile.go privateMounts golang.org/x/sys/unix.ST_RDONLY",
		"code packages/engine/profile.go privateMounts golang.org/x/sys/unix.Statfs",
		"code packages/engine/profile.go privateMounts golang.org/x/sys/unix.Statfs",
		"code packages/engine/profile.go privateMounts golang.org/x/sys/unix.Statfs",
		"code packages/engine/profile.go privateMounts golang.org/x/sys/unix.Statfs",
		"code packages/engine/profile.go privateMounts golang.org/x/sys/unix.ST_RDONLY",
		"code packages/engine/profile.go privateMounts golang.org/x/sys/unix.Statfs_t",
		"code packages/engine/profile.go privateMounts golang.org/x/sys/unix.TMPFS_MAGIC",
		"code packages/engine/profile.go privateMounts os.IsNotExist",
		"code packages/engine/profile.go privateMounts os.Stat",
		"code packages/engine/profile.go privateNetwork golang.org/x/sys/unix.AF_INET",
		"code packages/engine/profile.go privateNetwork golang.org/x/sys/unix.Close",
		"code packages/engine/profile.go privateNetwork golang.org/x/sys/unix.GetsockoptUint64",
		"code packages/engine/profile.go privateNetwork golang.org/x/sys/unix.GetsockoptUint64",
		"code packages/engine/profile.go privateNetwork golang.org/x/sys/unix.SOCK_CLOEXEC",
		"code packages/engine/profile.go privateNetwork golang.org/x/sys/unix.SOCK_STREAM",
		"code packages/engine/profile.go privateNetwork golang.org/x/sys/unix.SOL_SOCKET",
		"code packages/engine/profile.go privateNetwork golang.org/x/sys/unix.SOL_SOCKET",
		"code packages/engine/profile.go privateNetwork golang.org/x/sys/unix.SO_NETNS_COOKIE",
		"code packages/engine/profile.go privateNetwork golang.org/x/sys/unix.SO_NETNS_COOKIE",
		"code packages/engine/profile.go privateNetwork golang.org/x/sys/unix.Socket",
		"code packages/engine/profile.go privateNetwork os.ReadFile",
	},
}

var connections = search{
	names: map[string][]string{
		"net": {
			"Dial*", "DefaultResolver", "FileConn", "FileListener", "FilePacketConn", "ListenTCP", "ListenIP", "ListenMulticastUDP", "ListenPacket", "ListenUDP", "ListenUnixgram",
			"Lookup*", "Resolve*",
		},
		"net/http":                          {"Client", "DefaultClient", "DefaultTransport", "Get", "Head", "Post*", "ProxyFromEnvironment", "Transport"},
		"net/http/httputil":                 nil,
		"net/rpc":                           nil,
		"net/rpc/jsonrpc":                   nil,
		"net/smtp":                          nil,
		"net/textproto":                     {"Dial"},
		"crypto/tls":                        {"Client", "Dial*"},
		"log/syslog":                        nil,
		"github.com/coreos/go-oidc/v3/oidc": {"ClientContext", "NewProvider", "NewRemoteKeySet"},
		"github.com/jackc/pgx/v5":           {"Connect*"},
		"github.com/jackc/pgx/v5/pgconn":    {"Connect*"},
		"github.com/jackc/pgx/v5/pgxpool":   {"New*"},
		"golang.org/x/oauth2":               {"HTTPClient", "NewClient", "Transport"},
	},
	reviewed: []string{
		"code backend/cmd/ark-server/main.go healthcheck net/http.Client",
		"code backend/cmd/ark-server/main.go healthcheck net/http.Transport",
		"code backend/internal/agents/channel/channel.go hear github.com/jackc/pgx/v5.ConnectConfig",
		"code backend/internal/identity/openid/check.go Test github.com/coreos/go-oidc/v3/oidc.ClientContext",
		"code backend/internal/identity/openid/openid.go Finish github.com/coreos/go-oidc/v3/oidc.ClientContext",
		"code backend/internal/identity/openid/openid.go New net/http.Client",
		"code backend/internal/identity/openid/openid.go net/http.Client",
		"code backend/internal/identity/openid/openid.go read github.com/coreos/go-oidc/v3/oidc.ClientContext",
		"code backend/internal/identity/openid/openid.go read github.com/coreos/go-oidc/v3/oidc.NewProvider",
		"code backend/internal/platform/database/database.go Connect github.com/jackc/pgx/v5/pgxpool.NewWithConfig",
		"code backend/internal/platform/egress/egress.go Internet net.DefaultResolver",
		"code backend/internal/platform/egress/egress.go Internet net.Dialer",
		"code backend/internal/platform/egress/egress.go NewClient net/http.Client",
		"code backend/internal/platform/egress/egress.go NewClient net/http.Client",
		"code backend/internal/platform/egress/egress.go NewClient net/http.Transport",
		"code backend/internal/platform/egress/egress.go net/http.Transport",
		"code backend/internal/runner/runner.go run net.Dialer",
		"code backend/internal/runner/runner.go Serve net.FileConn",
		"code backend/internal/runner/runner.go Serve net.ListenTCP",
		"code backend/internal/runner/socket.go receiveListener net.FileListener",
		"code backend/internal/storages/s3/s3.go New net/http.Client",
		"code backend/internal/storages/s3/s3.go net/http.Client",
	},
}

var majorVersion = regexp.MustCompile(`/v[0-9]+$`)

func (s search) watches(from, name string) bool {
	names, watched := s.names[from]
	return watched && (names == nil || slices.ContainsFunc(names, func(pattern string) bool {
		prefix, open := strings.CutSuffix(pattern, "*")
		return name == pattern || open && strings.HasPrefix(name, prefix)
	}))
}

func (s search) differences(t *testing.T, edit ...string) []string {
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
			for _, use := range s.uses(t, name, []byte(strings.NewReplacer(edit...).Replace(string(source)))) {
				surplus[use]++
			}
		}
	}
	for _, use := range s.reviewed {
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

func (s search) uses(t *testing.T, name string, source []byte) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), name, source, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	_, work := s.names["go"]
	imports := map[string]string{}
	for _, spec := range file.Imports {
		from, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			t.Fatal(err)
		}
		as := path.Base(majorVersion.ReplaceAllString(from, ""))
		if spec.Name != nil {
			as = spec.Name.Name
		}
		if _, watch := s.names[from]; watch && (as == "." || as == "_") {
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
				if work {
					found = append(found, place+"go")
				}
			case *ast.SelectorExpr:
				if work && node.Sel.Name == "Go" {
					found = append(found, place+"Go")
				}
				if from, ok := node.X.(*ast.Ident); ok && s.watches(imports[from.Name], node.Sel.Name) {
					found = append(found, place+imports[from.Name]+"."+node.Sel.Name)
				}
			}
			return true
		})
	}
	slices.Sort(found)
	return found
}

var reviewedLibraries = []string{
	"github.com/coreos/go-oidc/v3/oidc",
	"github.com/go-webauthn/webauthn/protocol",
	"github.com/go-webauthn/webauthn/webauthn",
	"github.com/google/uuid",
	"github.com/jackc/pgx/v5",
	"github.com/jackc/pgx/v5/pgconn",
	"github.com/jackc/pgx/v5/pgtype",
	"github.com/jackc/pgx/v5/pgxpool",
	"github.com/pquerna/otp",
	"github.com/pquerna/otp/totp",
	"github.com/prometheus/client_golang/prometheus",
	"github.com/prometheus/client_golang/prometheus/collectors",
	"github.com/prometheus/client_golang/prometheus/promhttp",
	"golang.org/x/crypto/argon2",
	"golang.org/x/oauth2",
	"golang.org/x/sync/errgroup",
	"golang.org/x/sys/unix",
	"golang.org/x/text/unicode/norm",
	"golang.org/x/time/rate",
}

func TestA8Code(t *testing.T) {
	t.Run("egress-only-one-client", func(t *testing.T) {
		t.Parallel()
		for _, difference := range connections.differences(t) {
			t.Errorf("%s: the reviewed list does not have this number of uses, so something else can open a connection", difference)
		}
		out, err := exec.CommandContext(t.Context(), "go", "list", "-deps", "-f", `{{with .Module}}{{if .Main}}{{join $.Imports "\n"}}{{end}}{{end}}`, "../../cmd/ark-server").Output()
		if err != nil {
			t.Fatal(err)
		}
		libraries := map[string]bool{}
		for _, from := range strings.Fields(string(out)) {
			if host, _, _ := strings.Cut(from, "/"); strings.Contains(host, ".") && !strings.HasPrefix(from, "github.com/LunarLabsLLC/Ark/") {
				libraries[from] = true
			}
		}
		if used := slices.Sorted(maps.Keys(libraries)); !slices.Equal(used, reviewedLibraries) {
			t.Errorf("the server uses the libraries %q, and %q were reviewed for connections of their own", used, reviewedLibraries)
		}
		for body, want := range map[string]string{
			`import "net"; func f() { net.Dial("tcp", "") }`:                                   "code x.go f net.Dial",
			`import "net"; func f() { net.DialTimeout("tcp", "", 0) }`:                         "code x.go f net.DialTimeout",
			`import n "net"; func f() { d := n.Dialer{}; d.Dial("tcp", "") }`:                  "code x.go f net.Dialer",
			`import . "net"; func f() { Dial("tcp", "") }`:                                     "code x.go imports net as .",
			`import "net"; func f() { net.LookupHost("") }`:                                    "code x.go f net.LookupHost",
			`import "net/http"; var c http.Client`:                                             "code x.go net/http.Client",
			`import "net/http"; func f() { new(http.Client).Get("") }`:                         "code x.go f net/http.Client",
			`import "net/http"; func f() { http.DefaultClient.Do(nil) }`:                       "code x.go f net/http.DefaultClient",
			`import "net/http"; func f() { http.PostForm("", nil) }`:                           "code x.go f net/http.PostForm",
			`import "net/http"; var t http.RoundTripper = &http.Transport{}`:                   "code x.go net/http.Transport",
			`import "net/http/httputil"; func f() { httputil.NewSingleHostReverseProxy(nil) }`: "code x.go f net/http/httputil.NewSingleHostReverseProxy",
			`import "crypto/tls"; func f() { tls.Dial("tcp", "", nil) }`:                       "code x.go f crypto/tls.Dial",
			`import "net/smtp"; func f() { smtp.SendMail("", nil, "", nil, nil) }`:             "code x.go f net/smtp.SendMail",
			`import "github.com/jackc/pgx/v5"; func f() { pgx.Connect(nil, "") }`:              "code x.go f github.com/jackc/pgx/v5.Connect",
			`import "net"; import "net/http"; func f(http.Handler) { net.ParseIP("") }`:        "",
		} {
			if found := strings.Join(connections.uses(t, "x.go", []byte("package x; "+body)), "; "); found != want {
				t.Errorf("%s: found %q, want %q", body, found, want)
			}
		}
		for want, edit := range map[string][]string{
			"+1 code backend/internal/app/app.go Serve net/http.Get":                  {"a.keepSweeping(ctx)", `a.keepSweeping(ctx); http.Get("")`},
			"+1 code backend/cmd/ark-server/main.go healthcheck net/http.Client":      {"client.Do(request)", "client.Do(request); new(http.Client).Do(request)"},
			"+1 code backend/internal/platform/egress/egress.go NewClient net.Dialer": {"c := &client{network: network, rules: rules}", "c := &client{network: network, rules: rules}; new(net.Dialer).Dial(\"\", \"\")"},
		} {
			if found := strings.Join(connections.differences(t, edit...), "; "); found != want {
				t.Errorf("%s: found %q, want %q", edit[1], found, want)
			}
		}
	})
}

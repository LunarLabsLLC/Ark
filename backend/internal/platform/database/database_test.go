package database_test

import (
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database/databasetest"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
)

func connect(t *testing.T, address string) error {
	t.Helper()
	pool, err := database.Connect(t.Context(), secret.New(address))
	if err == nil {
		pool.Close()
	}
	return err
}

func home(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func with(address url.URL, parameters ...string) string {
	query := address.Query()
	for i := 0; i < len(parameters); i += 2 {
		query.Set(parameters[i], parameters[i+1])
	}
	address.RawQuery = strings.ReplaceAll(query.Encode(), "+", "%20")
	return address.String()
}

func TestConnectTakesThePasswordFromTheURLOnly(t *testing.T) {
	own := databasetest.URL(t)
	password, _ := own.User.Password()
	bare := *own
	bare.User = url.User(own.User.Username())
	files := home(t, map[string]string{".pgpass": "*:*:*:*:" + password + "\n", ".pg_service.conf": "[ark]\npassword=" + password + "\n"})
	passwords, services := filepath.Join(files, ".pgpass"), filepath.Join(files, ".pg_service.conf")
	for name, tc := range map[string]struct {
		env     map[string]string
		address string
	}{
		"password in the environment":         {map[string]string{"PGPASSWORD": password}, bare.String()},
		"password file in the environment":    {map[string]string{"PGPASSFILE": passwords}, bare.String()},
		"password file in the home directory": {map[string]string{"HOME": files}, bare.String()},
		"password file in the URL":            {nil, with(bare, "passfile", passwords)},
		"service in the environment":          {map[string]string{"PGSERVICE": "ark", "PGSERVICEFILE": services}, bare.String()},
		"service in the home directory":       {map[string]string{"HOME": files}, with(bare, "service", "ark")},
		"service in the URL":                  {nil, with(bare, "service", "ark", "servicefile", services)},
	} {
		t.Run(name, func(t *testing.T) {
			for variable, value := range tc.env {
				t.Setenv(variable, value)
			}
			if err := connect(t, tc.address); err == nil {
				t.Error("connected with a password that is not in the URL")
			} else if strings.Contains(err.Error(), password) {
				t.Error("the error shows the password")
			}
		})
	}
}

func TestConnectIgnoresOrRefusesWhatTheURLDoesNotSay(t *testing.T) {
	own := databasetest.URL(t)
	t.Run("files in the home directory", func(t *testing.T) {
		t.Setenv("HOME", home(t, map[string]string{".postgresql/postgresql.crt": "x", ".postgresql/postgresql.key": "x", ".postgresql/root.crt": "x"}))
		if err := connect(t, with(*own, "sslmode", "prefer")); err != nil {
			t.Error(err)
		}
		if err := connect(t, with(*own, "sslmode", "prefer", "sslrootcert", "/nothing/here")); err == nil {
			t.Error("a root certificate that the URL names was ignored")
		}
	})
	for variable, value := range map[string]string{"PGOPTIONS": "-c statement_timeout=1", "PGCONNECT_TIMEOUT": "10"} {
		t.Run("libpq variable "+variable, func(t *testing.T) {
			t.Setenv(variable, value)
			if err := connect(t, own.String()); err == nil || !strings.Contains(err.Error(), variable) {
				t.Errorf("error = %v, want the name of the variable", err)
			}
		})
	}
	t.Run("variable of another program", func(t *testing.T) {
		t.Setenv("PG_SERVICE_HOST", "10.0.0.1")
		if err := connect(t, own.String()); err != nil {
			t.Error(err)
		}
	})
}

func TestConnectReadsNoClientKey(t *testing.T) {
	own := databasetest.URL(t)
	server := httptest.NewTLSServer(nil)
	defer server.Close()
	pair := server.TLS.Certificates[0]
	private, err := x509.MarshalPKCS8PrivateKey(pair.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	files := home(t, map[string]string{
		"client.crt": string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: pair.Certificate[0]})),
		"client.key": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: private})),
	})
	certificate, key := filepath.Join(files, "client.crt"), filepath.Join(files, "client.key")
	for _, mode := range []os.FileMode{0o666, 0o600} {
		if err := os.Chmod(key, mode); err != nil {
			t.Fatal(err)
		}
		err := connect(t, with(*own, "sslmode", "prefer", "sslcert", certificate, "sslkey", key))
		if err == nil || !strings.Contains(err.Error(), "sslkey") || strings.Contains(err.Error(), files) {
			t.Errorf("key with mode %o: error = %v, want the name of the parameter without its value", mode, err)
		}
	}
	if err := connect(t, with(*own, "sslmode", "prefer")+"& sslcert=/nothing/here& sslkey=/nothing/here"); err != nil {
		t.Errorf("a key with another spelling of its parameter was read: %v", err)
	}
}

func TestConnectErrorsHoldNoTextOfOthers(t *testing.T) {
	const marked = "hunter2"
	own := databasetest.URL(t)
	wrong := *own
	wrong.User = url.UserPassword(own.User.Username(), marked)
	for name, tc := range map[string]struct{ address, want string }{
		"wrong password":     {wrong.String(), "SQLSTATE 28P01"},
		"answer of a server": {databasetest.Refusing(t, marked), "SQLSTATE 28000"},
		"not a URL":          {wrong.String() + "%zz&sslmode=nonsense", "not a valid Postgres connection string"},
		"no server":          {fmt.Sprintf("postgres://%s:%s@127.0.0.1:1/%s", marked, marked, marked), "connection refused"},
	} {
		err := connect(t, tc.address)
		switch {
		case err == nil:
			t.Errorf("%s: connected", name)
		case strings.Contains(err.Error(), marked) || strings.Contains(err.Error(), own.User.Username()):
			t.Errorf("%s: the error shows text of the URL or of the server", name)
		case !strings.Contains(err.Error(), tc.want):
			t.Errorf("%s: error = %v, want %q", name, err, tc.want)
		}
	}
}

func TestConnectDecidesTheSettingsOfTheSession(t *testing.T) {
	own := databasetest.URL(t)
	user := pgx.Identifier{own.User.Username()}.Sanitize()
	pool, err := database.Connect(t.Context(), secret.New(own.String()))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	for _, statement := range []string{
		"CREATE SCHEMA " + user, "ALTER ROLE " + user + " SET default_transaction_isolation = 'serializable'", "ALTER ROLE " + user + " SET search_path = 'elsewhere'",
	} {
		if _, err := pool.Exec(t.Context(), statement); err != nil {
			t.Fatal(err)
		}
	}
	for name, address := range map[string]string{
		"settings of the role": own.String(),
		"settings in the URL":  with(*own, "default_transaction_isolation", "repeatable read", "search_path", "elsewhere"),
		"options in the URL":   with(*own, "options", `-c default_transaction_isolation=repeatable\ read -c search_path=elsewhere`),
	} {
		pool, err := database.Connect(t.Context(), secret.New(address))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var isolation, path string
		if err := pool.QueryRow(t.Context(), `SELECT current_setting('transaction_isolation'), current_setting('search_path')`).Scan(&isolation, &path); err != nil {
			t.Fatal(err)
		}
		if isolation != "read committed" || path != "public, pg_temp" {
			t.Errorf("%s: %s with the path %s", name, isolation, path)
		}
		pool.Close()
	}
}

func TestEndpointsNamesEveryDatabaseServer(t *testing.T) {
	own := databasetest.URL(t)
	first, reached := own.Host, map[string]bool{}
	own.Host += ",second.example.com:6432,[2606:4700::5]:5433," + first
	pool, err := database.Connect(t.Context(), secret.New(own.String()))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := pool.AcquireFunc(t.Context(), func(conn *pgxpool.Conn) error {
		reached[conn.Conn().PgConn().Conn().RemoteAddr().String()] = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	reached[first] = true
	found := database.Endpoints(pool)
	named := slices.DeleteFunc(slices.Clone(found), func(address string) bool { return reached[address] })
	if len(found) != len(reached)+2 || !slices.Equal(named, []string{"second.example.com:6432", "[2606:4700::5]:5433"}) {
		t.Errorf("servers = %q, want also %v", found, reached)
	}
	cfg, err := pgxpool.ParseConfig("postgres://ark@/ark?host=/run/postgresql,third.example.com&sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	lazy, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer lazy.Close()
	if found := database.Endpoints(lazy); !slices.Equal(found, []string{"third.example.com:5432"}) {
		t.Errorf("servers beside a socket = %q", found)
	}
}

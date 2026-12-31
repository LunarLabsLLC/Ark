package databasetest

import (
	"cmp"
	"context"
	"crypto/rand"
	"net"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgproto3"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
)

func URL(t testing.TB) *url.URL {
	t.Helper()
	owner, _ := URLs(t)
	return owner
}

func server(t testing.TB) string {
	t.Helper()
	address := os.Getenv("ARK_TEST_DATABASE_URL")
	if address == "" {
		if testing.Short() {
			t.Skip("integration test")
		}
		t.Fatal("ARK_TEST_DATABASE_URL is not set; run with -short to skip integration tests")
	}
	return address
}

func URLs(t testing.TB) (owner, application *url.URL) {
	t.Helper()
	at, err := url.Parse(server(t))
	if err != nil {
		t.Fatal(err)
	}
	owner, application = new(*at), new(*at)
	owner.User, application.User = role(t), role(t)
	name := owner.User.Username()
	opener := database.OpenerOf(name)
	Administer(t, "CREATE ROLE "+opener+" NOLOGIN; GRANT "+opener+" TO "+name)
	t.Cleanup(func() { Administer(t, "DROP ROLE "+opener) })
	Administer(t, "CREATE DATABASE "+name+" OWNER "+name)
	t.Cleanup(func() { Administer(t, "DROP DATABASE "+name+" WITH (FORCE)") })
	owner.Path, application.Path = "/"+name, "/"+name
	return owner, application
}

func role(t testing.TB) *url.Userinfo {
	t.Helper()
	name, password := "ark_test_"+strings.ToLower(rand.Text()), rand.Text()
	Administer(t, "CREATE ROLE "+name+" LOGIN PASSWORD '"+password+"'")
	t.Cleanup(func() { Administer(t, "DROP ROLE "+name) })
	return url.UserPassword(name, password)
}

func New(t testing.TB) *pgxpool.Pool {
	t.Helper()
	pool, err := database.Connect(t.Context(), secret.New(URL(t).String()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func Refusing(t testing.TB, message string) string {
	t.Helper()
	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			server := pgproto3.NewBackend(conn, conn)
			if _, err := server.ReceiveStartupMessage(); err == nil {
				server.Send(&pgproto3.ErrorResponse{Severity: "FATAL", Code: "28000", Message: message, Detail: message, Hint: message})
				_ = server.Flush()
			}
			conn.Close()
		}
	}()
	return "postgres://ark:ark@" + listener.Addr().String() + "/ark?sslmode=disable"
}

func Administer(t testing.TB, statement string) {
	t.Helper()
	AdministerIn(t, "", statement)
}

func AdministerIn(t testing.TB, name, statement string) {
	t.Helper()
	ctx := context.WithoutCancel(t.Context())
	cfg, err := pgx.ParseConfig(server(t))
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database = cmp.Or(name, cfg.Database)
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	if _, err := conn.Exec(ctx, statement); err != nil {
		t.Fatal(err)
	}
}

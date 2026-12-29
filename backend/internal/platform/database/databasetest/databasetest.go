package databasetest

import (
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
	server := os.Getenv("ARK_TEST_DATABASE_URL")
	if server == "" {
		if testing.Short() {
			t.Skip("integration test")
		}
		t.Fatal("ARK_TEST_DATABASE_URL is not set; run with -short to skip integration tests")
	}
	own, err := url.Parse(server)
	if err != nil {
		t.Fatal(err)
	}
	name, password := "ark_test_"+strings.ToLower(rand.Text()), rand.Text()
	administer(t, server, "CREATE ROLE "+name+" LOGIN PASSWORD '"+password+"'")
	t.Cleanup(func() { administer(t, server, "DROP ROLE "+name) })
	administer(t, server, "CREATE DATABASE "+name+" OWNER "+name)
	t.Cleanup(func() { administer(t, server, "DROP DATABASE "+name+" WITH (FORCE)") })
	own.User, own.Path = url.UserPassword(name, password), "/"+name
	return own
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

func administer(t testing.TB, server, statement string) {
	t.Helper()
	ctx := context.WithoutCancel(t.Context())
	conn, err := pgx.Connect(ctx, server)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	if _, err := conn.Exec(ctx, statement); err != nil {
		t.Fatal(err)
	}
}

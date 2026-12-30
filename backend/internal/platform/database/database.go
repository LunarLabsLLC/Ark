package database

import (
	"context"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
)

func Connect(ctx context.Context, url secret.Secret) (*pgxpool.Pool, error) {
	cfg, err := configuration(url.Reveal())
	if err != nil {
		return nil, err
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fault.Wrap("open database pool", err)
	}
	ping, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := pool.Ping(ping); err != nil {
		pool.Close()
		return nil, fault.Wrap("reach database", err)
	}
	return pool, nil
}

func Endpoints(pool *pgxpool.Pool) []string {
	first := pool.Config().ConnConfig
	var found []string
	if reached, known := first.Tracer.(*peers); known {
		found = reached.addresses()
	}
	for _, at := range append([]*pgconn.FallbackConfig{{Host: first.Host, Port: first.Port}}, first.Fallbacks...) {
		if network, address := pgconn.NetworkAddress(at.Host, at.Port); network == "tcp" && !slices.Contains(found, address) {
			found = append(found, address)
		}
	}
	return found
}

var libpqVariable = regexp.MustCompile(`^PG([A-Z]+|CONNECT_TIMEOUT)$`)

func configuration(url string) (*pgxpool.Config, error) {
	for _, entry := range os.Environ() {
		if name, _, _ := strings.Cut(entry, "="); libpqVariable.MatchString(name) {
			return nil, fault.New("the environment has " + name + ", but only ARK_DATABASE_URL_FILE may describe the database connection; unset it")
		}
	}
	scheme, address, _ := strings.Cut(url, "://")
	if scheme == "postgres" || scheme == "postgresql" {
		address, err := withoutOtherFiles(address)
		if err != nil {
			return nil, err
		}
		if cfg, err := pgxpool.ParseConfig(scheme + "://" + address); err == nil {
			cfg.ConnConfig.RuntimeParams["default_transaction_isolation"] = "read committed"
			cfg.ConnConfig.RuntimeParams["search_path"] = "public, pg_temp"
			cfg.ConnConfig.Tracer = &peers{}
			return cfg, nil
		}
	}
	return nil, fault.New("database URL is not a valid Postgres connection string")
}

func withoutOtherFiles(address string) (string, error) {
	const replaceable, final = "sslrootcert=", "sslcert=&sslkey=&passfile=&servicefile="
	userinfo := ""
	if end := strings.IndexAny(address, "@/"); end >= 0 && address[end] == '@' {
		userinfo, address = address[:end+1], address[end+1:]
	}
	server, query, _ := strings.Cut(address, "?")
	if named, _ := url.ParseQuery(query); named.Has("sslcert") || named.Has("sslkey") {
		return "", fault.New("the database URL has sslcert or sslkey, but Ark does not support client certificates; remove them")
	}
	return userinfo + server + "?" + strings.TrimSuffix(replaceable+"&"+query, "&") + "&" + final, nil
}

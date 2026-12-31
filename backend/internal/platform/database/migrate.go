package database

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"io/fs"
	"path"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
)

//go:embed migrations/*.sql
var embedded embed.FS

const (
	migrationLock      = 7230418851
	extensionMigration = "0005_btree_gist.sql"
)

func Migrate(ctx context.Context, pool *pgxpool.Pool, finish func(tx pgx.Tx) error) ([]string, error) {
	migrations, err := fs.Sub(embedded, "migrations")
	if err != nil {
		return nil, err
	}
	return migrate(ctx, pool, migrations, finish)
}

func migrate(ctx context.Context, pool *pgxpool.Pool, migrations fs.FS, finish func(tx pgx.Tx) error) ([]string, error) {
	names, err := fs.Glob(migrations, "*.sql")
	if err != nil {
		return nil, err
	}
	var applied []string
	err = InTx(ctx, pool, func(tx pgx.Tx) error {
		applied = nil
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, migrationLock); err != nil {
			return fault.Wrap("lock migrations", err)
		}
		if _, err := tx.Exec(ctx, `
			CREATE TABLE IF NOT EXISTS schema_migrations (
				name text PRIMARY KEY,
				checksum bytea NOT NULL,
				applied_at timestamptz NOT NULL DEFAULT now()
			)`); err != nil {
			return fault.Wrap("create migration table", err)
		}
		done, err := appliedMigrations(ctx, tx)
		if err != nil {
			return err
		}
		for name := range done {
			if !slices.Contains(names, name) {
				return fault.New("the database has a migration that this version of Ark does not know; upgrade Ark instead of downgrading")
			}
		}
		for i, name := range names {
			body, err := fs.ReadFile(migrations, name)
			if err != nil {
				return err
			}
			sum := sha256.Sum256(body)
			if i < len(done) {
				recorded, ran := done[name]
				if !ran {
					return fault.New("migration " + name + " did not run, but a later one did")
				}
				if !bytes.Equal(recorded, sum[:]) {
					return fault.New("migration " + name + " was changed after it was applied")
				}
				continue
			}
			if _, err := tx.Exec(ctx, string(body)); err != nil {
				if _, refused := violated(err, "42501", "0A000", "58P01"); refused && name == extensionMigration {
					return fault.New("the database has no extension btree_gist, which keeps two jobs out of one place, and its owner cannot create it; run as an administrator of PostgreSQL in this database: CREATE EXTENSION btree_gist WITH SCHEMA public")
				}
				return fault.Wrap("apply migration "+name, err)
			}
			if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations (name, checksum) VALUES ($1, $2)`, name, sum[:]); err != nil {
				return fault.Wrap("record migration "+name, err)
			}
			applied = append(applied, name)
		}
		return finish(tx)
	})
	return applied, fault.Wrap("migrate the database", err)
}

func pending(ctx context.Context, pool *pgxpool.Pool) (bool, error) {
	names, err := fs.Glob(embedded, "migrations/*.sql")
	if err != nil {
		return false, err
	}
	done, err := appliedMigrations(ctx, pool)
	if err != nil {
		return false, err
	}
	for _, name := range names {
		body, err := fs.ReadFile(embedded, name)
		if err != nil {
			return false, err
		}
		if sum := sha256.Sum256(body); !bytes.Equal(done[path.Base(name)], sum[:]) {
			return true, nil
		}
	}
	return len(done) != len(names), nil
}

func appliedMigrations(ctx context.Context, tx Querier) (map[string][]byte, error) {
	rows, err := tx.Query(ctx, `SELECT name, checksum FROM schema_migrations`)
	if err != nil {
		return nil, fault.Wrap("read applied migrations", err)
	}
	done := map[string][]byte{}
	var name string
	var checksum []byte
	_, err = pgx.ForEachRow(rows, []any{&name, &checksum}, func() error {
		done[name] = bytes.Clone(checksum)
		return nil
	})
	return done, fault.Wrap("read applied migrations", err)
}

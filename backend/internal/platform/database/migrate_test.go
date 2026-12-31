package database_test

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/sync/errgroup"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database/databasetest"
)

func nothing(pgx.Tx) error { return nil }

func TestMigrateAppliesOnceUnderConcurrency(t *testing.T) {
	t.Parallel()
	pool := databasetest.New(t)
	runs := make([][]string, 4)
	var group errgroup.Group
	for i := range runs {
		group.Go(func() (err error) {
			runs[i], err = database.Migrate(t.Context(), pool, nothing)
			return err
		})
	}
	if err := group.Wait(); err != nil {
		t.Fatal(err)
	}
	applied := 0
	for _, names := range runs {
		if len(names) > 0 {
			applied++
		}
	}
	if applied != 1 {
		t.Errorf("%d of %d concurrent starts applied migrations, want 1", applied, len(runs))
	}
}

func TestMigrateRefusesUnsafeHistory(t *testing.T) {
	t.Parallel()
	first := fstest.MapFS{"0001_a.sql": {Data: []byte("CREATE TABLE a (id int)")}}
	for name, tc := range map[string]struct {
		next fstest.MapFS
		want string
	}{
		"edited migration":  {fstest.MapFS{"0001_a.sql": {Data: []byte("CREATE TABLE a (id bigint)")}}, "was changed after it was applied"},
		"newer database":    {fstest.MapFS{}, "does not know"},
		"broken migration":  {fstest.MapFS{"0001_a.sql": first["0001_a.sql"], "0002_b.sql": {Data: []byte("CREATE TABLE b (id int); SELECT nope")}}, "apply migration 0002_b.sql"},
		"unchanged history": {first, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pool := databasetest.New(t)
			if _, err := database.MigrateFrom(t.Context(), pool, first, nothing); err != nil {
				t.Fatal(err)
			}
			_, err := database.MigrateFrom(t.Context(), pool, tc.next, nothing)
			if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
				t.Errorf("error = %v, want %q", err, tc.want)
			}
			var leftover bool
			if err := pool.QueryRow(t.Context(), `SELECT to_regclass('b') IS NOT NULL`).Scan(&leftover); err != nil || leftover {
				t.Errorf("failed migration left table b behind: %v %v", leftover, err)
			}
		})
	}
}

func TestMigrateRefusesAnEarlierMigrationAfterALaterOne(t *testing.T) {
	t.Parallel()
	pool := databasetest.New(t)
	files := fstest.MapFS{"0002_b.sql": {Data: []byte("CREATE TABLE b (id int)")}}
	if _, err := database.MigrateFrom(t.Context(), pool, files, nothing); err != nil {
		t.Fatal(err)
	}
	files["0001_a.sql"] = &fstest.MapFile{Data: []byte("CREATE TABLE a (id int)")}
	if applied, err := database.MigrateFrom(t.Context(), pool, files, nothing); err == nil || !strings.Contains(err.Error(), "0001_a.sql") {
		t.Errorf("applied %v with the error %v", applied, err)
	}
	var made bool
	if err := pool.QueryRow(t.Context(), `SELECT to_regclass('a') IS NOT NULL`).Scan(&made); err != nil || made {
		t.Errorf("the earlier migration ran: %v %v", made, err)
	}
}

func TestKeepHistoryRefusesTheChange(t *testing.T) {
	t.Parallel()
	pool := databasetest.New(t)
	if _, err := database.Migrate(t.Context(), pool, nothing); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `
		CREATE TABLE notes (body text);
		CREATE TRIGGER notes_stay BEFORE UPDATE OR DELETE ON notes FOR EACH ROW EXECUTE FUNCTION keep_history();
		INSERT INTO notes VALUES ('first')`); err != nil {
		t.Fatal(err)
	}
	for _, change := range []string{`UPDATE notes SET body = 'second'`, `DELETE FROM notes`} {
		_, err := pool.Exec(t.Context(), change)
		if refused, ok := errors.AsType[*pgconn.PgError](err); !ok || refused.Code != "23001" {
			t.Errorf("%s: %v", change, err)
		}
	}
}

func TestMigrateNamesTheExtensionThatIsMissing(t *testing.T) {
	t.Parallel()
	pool := databasetest.New(t)
	name := pool.Config().ConnConfig.Database
	databasetest.Administer(t, "REVOKE CREATE ON DATABASE "+name+" FROM "+name)
	_, err := database.Migrate(t.Context(), pool, nothing)
	if err == nil {
		t.Fatal("an owner without the right to create an extension has created one")
	}
	_, command, named := strings.Cut(err.Error(), "run as an administrator of PostgreSQL in this database: ")
	if !named {
		t.Fatalf("the error is %v", err)
	}
	databasetest.AdministerIn(t, name, command)
	if applied, err := database.Migrate(t.Context(), pool, nothing); err != nil || !slices.Contains(applied, "0006_jobs.sql") {
		t.Errorf("after the command that the error names: applied %v, %v", applied, err)
	}
}

func TestMigrateEndsTheStorageTestsThatRan(t *testing.T) {
	t.Parallel()
	pool, all, before := databasetest.New(t), fstest.MapFS{}, fstest.MapFS{}
	names, err := fs.Glob(os.DirFS("migrations"), "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		body, err := fs.ReadFile(os.DirFS("migrations"), name)
		if err != nil {
			t.Fatal(err)
		}
		all[name] = &fstest.MapFile{Data: body}
	}
	maps.Copy(before, all)
	maps.DeleteFunc(before, func(name string, _ *fstest.MapFile) bool { return name >= "0005" })
	if _, err := database.MigrateFrom(t.Context(), pool, before, nothing); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `
		INSERT INTO provider_addresses (address, provider) VALUES ('s3.example.com', 'test');
		WITH o AS (INSERT INTO organizations (slug, name) VALUES ('org', 'Org') RETURNING id),
			u AS (INSERT INTO users (email, name) VALUES ('a@example.com', 'A') RETURNING id),
			b AS (INSERT INTO bucket_owners (provider, bucket, organization_id) SELECT 'test', 'bucket', id FROM o RETURNING id, organization_id),
			s AS (INSERT INTO storages (organization_id, name, address, provider, bucket_owner_id, created_by) SELECT organization_id, 'Storage', 's3.example.com', 'test', b.id, u.id FROM b, u RETURNING id, organization_id, created_by),
			c AS (INSERT INTO storage_credentials (organization_id, storage_id, identity, sealed_secret, created_by) SELECT organization_id, id, identity, 'x', created_by FROM s, unnest(ARRAY['reader', 'maintenance']) identity RETURNING id, identity)
		INSERT INTO storage_tests (organization_id, storage_id, reader_id, maintenance_id, address, object, started_by, request_id, state, problem, ended_at)
		SELECT s.organization_id, s.id, r.id, m.id, 's3.example.com', object, s.created_by, object, state, problem, ended_at
		FROM s JOIN c r ON r.identity = 'reader' JOIN c m ON m.identity = 'maintenance',
			(VALUES ('running', 'running', NULL, NULL::timestamptz), ('failed', 'failed', 'no_answer', now())) test (object, state, problem, ended_at)`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.MigrateFrom(t.Context(), pool, all, nothing); err != nil {
		t.Fatal(err)
	}
	var ended string
	if err := pool.QueryRow(t.Context(), `
		SELECT string_agg(t.object || ' ' || t.state || ' ' || coalesce(e.action || ' ' || e.result || ' ' || e.actor_type || ' ' || e.target_name, 'without an event'), ', ' ORDER BY t.object)
		FROM storage_tests t LEFT JOIN audit_events e ON e.request_id = t.request_id AND e.details ->> 'test' = t.id::text AND e.target_id = t.storage_id`).Scan(&ended); err != nil {
		t.Fatal(err)
	}
	if want := "failed failed without an event, running unknown storage.test_result unknown unknown Storage"; ended != want {
		t.Errorf("the tests are %q, want %q", ended, want)
	}
}

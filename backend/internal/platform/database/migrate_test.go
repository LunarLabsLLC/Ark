package database_test

import (
	"errors"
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

package app_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LunarLabsLLC/Ark/backend/internal/app"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database/databasetest"
)

const tooManyRights = "can change the audit log"

func quoted(of *url.URL) string { return pgx.Identifier{of.User.Username()}.Sanitize() }

func execute(t *testing.T, pool *pgxpool.Pool, statements ...string) {
	t.Helper()
	for _, statement := range statements {
		if _, err := pool.Exec(t.Context(), statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
}

func TestMigrateRefusesAnApplicationWithTooManyRights(t *testing.T) {
	for name, prepare := range map[string]func(t *testing.T, owner *pgxpool.Pool, db *databases, spare *url.URL){
		"the owner of the tables": func(_ *testing.T, _ *pgxpool.Pool, db *databases, _ *url.URL) { db.application = db.owner },
		"a member of the owner": func(t *testing.T, _ *pgxpool.Pool, db *databases, _ *url.URL) {
			databasetest.Administer(t, "GRANT "+quoted(db.owner)+" TO "+quoted(db.application))
		},
		"a superuser": func(t *testing.T, _ *pgxpool.Pool, db *databases, _ *url.URL) {
			databasetest.Administer(t, "ALTER ROLE "+quoted(db.application)+" SUPERUSER")
		},
		"a member of a role that may delete events": func(t *testing.T, owner *pgxpool.Pool, db *databases, spare *url.URL) {
			execute(t, owner, "ALTER DEFAULT PRIVILEGES GRANT DELETE ON TABLES TO "+quoted(spare))
			databasetest.Administer(t, "GRANT "+quoted(spare)+" TO "+quoted(db.application))
		},
		"a member of a role that may make tables, after SET ROLE": func(t *testing.T, owner *pgxpool.Pool, db *databases, spare *url.URL) {
			execute(t, owner, "GRANT CREATE ON SCHEMA public TO "+quoted(spare))
			databasetest.Administer(t, "GRANT "+quoted(spare)+" TO "+quoted(db.application)+" WITH INHERIT FALSE")
		},
		"a member of a role that may write what the operator records": func(t *testing.T, owner *pgxpool.Pool, db *databases, spare *url.URL) {
			execute(t, owner, "ALTER DEFAULT PRIVILEGES GRANT INSERT ON TABLES TO "+quoted(spare))
			databasetest.Administer(t, "GRANT "+quoted(spare)+" TO "+quoted(db.application))
		},
		"a member of a role that may read every table": func(t *testing.T, owner *pgxpool.Pool, db *databases, spare *url.URL) {
			execute(t, owner, "ALTER DEFAULT PRIVILEGES GRANT SELECT ON TABLES TO "+quoted(spare))
			databasetest.Administer(t, "GRANT "+quoted(spare)+" TO "+quoted(db.application))
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, spare := databasetest.URLs(t)
			var db databases
			db.owner, db.application = databasetest.URLs(t)
			owner := connect(t, db.owner.String())
			prepare(t, owner, &db, spare)
			if err := migrate(t, db); err == nil || !strings.Contains(err.Error(), tooManyRights) {
				t.Errorf("the migration = %v", err)
			}
			var tables int
			if err := owner.QueryRow(t.Context(), `SELECT count(*) FROM pg_tables WHERE schemaname = 'public'`).Scan(&tables); err != nil || tables != 0 {
				t.Errorf("the refused migration leaves %d tables: %v", tables, err)
			}
		})
	}

	t.Run("a right that came later", func(t *testing.T) {
		t.Parallel()
		db := migrated(t)
		pool := connect(t, db.application.String())
		starts := func() error {
			_, err := app.Build(t.Context(), configure(t, db.application.String()), pool, nowhere(), jsonLog(&syncBuffer{}), "")
			return err
		}
		if err := starts(); err != nil {
			t.Fatal(err)
		}
		for _, role := range []string{database.OpenerOf(db.owner.User.Username()), quoted(db.owner)} {
			databasetest.Administer(t, "GRANT "+role+" TO "+quoted(db.application))
			if err := starts(); err == nil || !strings.Contains(err.Error(), tooManyRights) {
				t.Errorf("the server starts as a member of %s: %v", role, err)
			}
			databasetest.Administer(t, "REVOKE "+role+" FROM "+quoted(db.application))
		}
	})
}

func TestMigrateGivesTheCredentialsToAnotherRole(t *testing.T) {
	t.Parallel()
	var db databases
	db.owner, db.application = databasetest.URLs(t)
	owner := connect(t, db.owner.String())
	opener := database.OpenerOf(db.owner.User.Username())
	refuses := func(what, reason string) {
		t.Helper()
		if err := migrate(t, db); err == nil || !strings.Contains(err.Error(), reason) {
			t.Errorf("%s: the migration = %v", what, err)
		}
	}

	databasetest.Administer(t, "ALTER ROLE "+opener+" LOGIN")
	refuses("an owner that can sign in", "can sign in")
	databasetest.Administer(t, "ALTER ROLE "+opener+" NOLOGIN CREATEDB")
	refuses("an owner with a right of an administrator", "can sign in")
	databasetest.Administer(t, "ALTER ROLE "+opener+" NOCREATEDB")
	administrator, other := databasetest.URLs(t)
	databasetest.Administer(t, "ALTER ROLE "+quoted(administrator)+" CREATEROLE")
	for what, c := range map[string]struct{ role, member, options string }{
		"the application as a member":        {opener, quoted(db.application), ""},
		"another member":                     {opener, quoted(other), ""},
		"another member that only grants it": {opener, quoted(other), " WITH ADMIN TRUE, INHERIT FALSE, SET FALSE"},
		"an administrator that sets it":      {opener, quoted(administrator), " WITH ADMIN TRUE, INHERIT FALSE, SET TRUE"},
		"an administrator that inherits it":  {opener, quoted(administrator), " WITH ADMIN TRUE, INHERIT TRUE, SET FALSE"},
		"an owner that is a member":          {quoted(other), opener, ""},
	} {
		databasetest.Administer(t, "GRANT "+c.role+" TO "+c.member+c.options)
		refuses(what, "revoke these memberships")
		databasetest.Administer(t, "REVOKE "+c.role+" FROM "+c.member)
	}
	databasetest.Administer(t, "DROP ROLE "+opener)
	create := `CREATE ROLE "` + opener + `" NOLOGIN; GRANT "` + opener + `" TO ` + quoted(db.owner)
	refuses("no owner, and a user that cannot make one", create)
	databasetest.Administer(t, create)
	databasetest.Administer(t, "GRANT "+opener+" TO "+quoted(administrator)+" WITH ADMIN TRUE, INHERIT FALSE, SET FALSE")
	if err := migrate(t, db); err != nil {
		t.Fatalf("after the command that the error names: %v", err)
	}
	if err := migrate(t, db); err != nil {
		t.Errorf("the second time: %v", err)
	}
	databasetest.Administer(t, "ALTER ROLE "+quoted(db.owner)+" CREATEROLE")
	if err := migrate(t, db); err != nil {
		t.Errorf("a user that can make roles: %v", err)
	}

	var owns, public bool
	if err := owner.QueryRow(t.Context(), `
		SELECT pg_get_userbyid(proowner) = $1, EXISTS (SELECT 1 FROM aclexplode(proacl) WHERE grantee = 0) FROM pg_proc WHERE proname = 'open_credential'`,
		opener).Scan(&owns, &public); err != nil || !owns || public {
		t.Errorf("open_credential belongs to %s: %v, everybody may call it: %v, %v", opener, owns, public, err)
	}
}

func TestMigrateLeavesOtherTablesAlone(t *testing.T) {
	t.Parallel()
	var db databases
	db.owner, db.application = databasetest.URLs(t)
	owner := connect(t, db.owner.String())
	execute(t, owner, "CREATE TABLE unrelated (id int)", "GRANT UPDATE, DELETE ON unrelated TO "+quoted(db.application), "GRANT SELECT ON unrelated TO PUBLIC")
	if err := migrate(t, db); err != nil {
		t.Fatal(err)
	}
	execute(t, connect(t, db.application.String()), "SELECT * FROM unrelated", "UPDATE unrelated SET id = 1", "DELETE FROM unrelated")
}

func TestEventsGoToTheProtectedTable(t *testing.T) {
	t.Parallel()
	db := migrated(t)
	owner, application := connect(t, db.owner.String()), quoted(db.application)
	execute(t, owner,
		"CREATE SCHEMA "+application, "GRANT USAGE ON SCHEMA "+application+" TO "+application,
		"CREATE TABLE "+application+".audit_events (LIKE public.audit_events INCLUDING DEFAULTS)",
		"GRANT ALL ON "+application+".audit_events TO "+application,
	)
	plain, err := pgxpool.New(t.Context(), db.application.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(plain.Close)
	var shadowed bool
	if err := plain.QueryRow(t.Context(), `SELECT 'audit_events'::regclass <> 'public.audit_events'::regclass`).Scan(&shadowed); err != nil || !shadowed {
		t.Fatalf("this test does not shadow the audit log: %v", err)
	}
	s := bare(t, launchOn(t, db, configure(t, db.application.String()), nowhere(), plain))
	operator := s.person(organization{}, instanceAdmin)
	r := operator.must(http.MethodPost, "/api/v1/admin/organizations", object{"name": "Audited"})
	s.pool = s.owner
	s.records("a change", r, event{Action: "organization.create", Result: "done", OrganizationID: read[struct{ ID string }](t, r).ID})
	if listed := operator.must(http.MethodGet, "/api/v1/admin/audit-events", nil); !strings.Contains(listed.body, "organization.create") {
		t.Errorf("the audit log of the operator = %s", listed.body)
	}
	if other := s.value(`SELECT count(*)::text FROM ` + application + `.audit_events`); other != "0" {
		t.Errorf("%s events are in a table that the application can change", other)
	}

	home, foreign := s.organization(), s.organization()
	role, member := s.role(foreign, "org:read"), s.person(home, "viewer")
	execute(t, owner,
		"CREATE TABLE "+application+".roles (LIKE public.roles)", "GRANT SELECT ON "+application+".roles TO "+application,
		"INSERT INTO "+application+".roles SELECT * FROM public.roles",
		"UPDATE "+application+".roles SET organization_id = '"+home.id+"' WHERE id = '"+role+"'",
	)
	plain.Reset()
	if _, err := plain.Exec(t.Context(), `UPDATE public.memberships SET role_id = $1 WHERE user_id = $2`, role, member.userID); err == nil || !strings.Contains(err.Error(), "belongs to another organization") {
		t.Errorf("the check of a role reads another table: %v", err)
	}
}

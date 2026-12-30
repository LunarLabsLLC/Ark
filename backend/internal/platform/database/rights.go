package database

import (
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
)

const (
	readOnly  = "SELECT"
	appending = "SELECT, INSERT"
	keeping   = "SELECT, INSERT, UPDATE"
	changing  = "SELECT, INSERT, UPDATE, DELETE"
)

var Rights = map[string]string{
	"api_keys":              keeping,
	"audit_events":          appending,
	"authenticator_apps":    changing,
	"identity_providers":    changing,
	"instance":              "SELECT, UPDATE",
	"invitations":           changing,
	"memberships":           changing,
	"organizations":         keeping,
	"passkeys":              changing,
	"project_access":        changing,
	"project_permissions":   readOnly,
	"projects":              keeping,
	"recovery_codes":        changing,
	"roles":                 changing,
	"schema_migrations":     readOnly,
	"service_accounts":      changing,
	"sessions":              changing,
	"sign_in_attempts":      changing,
	"sign_in_guesses":       changing,
	"sign_in_method_setups": changing,
	"team_members":          "SELECT, INSERT, DELETE",
	"teams":                 changing,
	"user_identities":       changing,
	"users":                 keeping,
}

func UserOf(url secret.Secret) (string, error) {
	cfg, err := configuration(url.Reveal())
	if err != nil {
		return "", err
	}
	return cfg.ConnConfig.User, nil
}

func GrantRights(ctx context.Context, tx pgx.Tx, user string) error {
	application, tables := pgx.Identifier{user}.Sanitize(), slices.Sorted(maps.Keys(Rights))
	statements := []string{
		"REVOKE CREATE ON SCHEMA public FROM PUBLIC, " + application,
		"GRANT USAGE ON SCHEMA public TO " + application,
	}
	for _, table := range tables {
		of := " ON " + pgx.Identifier{"public", table}.Sanitize()
		statements = append(statements, "REVOKE ALL"+of+" FROM PUBLIC, "+application, "GRANT "+Rights[table]+of+" TO "+application)
	}
	if _, err := tx.Exec(ctx, strings.Join(statements, ";")); err != nil {
		return fault.Wrap("grant the rights of the application", err)
	}
	return refuseTooManyRights(ctx, tx, user)
}

func CheckRights(ctx context.Context, pool *pgxpool.Pool) error {
	var migrated bool
	var user string
	if err := pool.QueryRow(ctx, `SELECT to_regclass('public.schema_migrations') IS NOT NULL, session_user::text`).Scan(&migrated, &user); err != nil {
		return fault.Wrap("look for the migrations", err)
	}
	if !migrated {
		return notMigrated()
	}
	pending, err := pending(ctx, pool)
	if err != nil {
		return err
	}
	if pending {
		return notMigrated()
	}
	return refuseTooManyRights(ctx, pool, user)
}

func refuseTooManyRights(ctx context.Context, db Querier, user string) error {
	var tooMany bool
	err := db.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM pg_class WHERE relnamespace = 'public'::regnamespace AND relname = ANY ($2) AND pg_has_role($1::name, relowner, 'MEMBER')
		) OR EXISTS (
			SELECT 1 FROM pg_roles r WHERE pg_has_role($1::name, r.oid, 'MEMBER') AND (
				has_table_privilege(r.oid, 'public.audit_events', 'DELETE, TRUNCATE')
				OR has_any_column_privilege(r.oid, 'public.audit_events', 'UPDATE')
				OR has_schema_privilege(r.oid, 'public', 'CREATE'))
		)`, user, slices.Collect(maps.Keys(Rights))).Scan(&tooMany)
	if err != nil {
		return fault.Wrap("read the rights of the database user", err)
	}
	if tooMany {
		return fault.New("the database user of ARK_DATABASE_URL_FILE can change the audit log or the tables; give the server a user of its own, without membership in other roles, and run ark-server migrate")
	}
	return nil
}

func notMigrated() error {
	return fault.New("the database does not fit this version of Ark; run ark-server migrate")
}

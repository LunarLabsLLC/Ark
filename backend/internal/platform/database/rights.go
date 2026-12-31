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

const (
	openCredential = "public.open_credential(uuid, uuid)"
	openerSuffix   = "_opener"
	longestRole    = 63
)

var Rights = map[string]string{
	"agent_enrollments": "SELECT, INSERT, UPDATE (used_at, ended_at)",
	"agent_orders":      "SELECT, INSERT, UPDATE (confirmed_at, outcome, reason, ended_at)",
	"agents": "SELECT, INSERT, UPDATE (state, key_sha256, certificate_expires_at, connection_sha256, previous_connection_sha256, confirmed_by, confirmed_at, " +
		"last_order, last_report, heartbeat, inventory, inventory_at, last_seen_at)",
	"api_keys":              keeping,
	"audit_events":          appending,
	"authenticator_apps":    changing,
	"bucket_owners":         readOnly,
	"identity_providers":    changing,
	"instance":              "SELECT, UPDATE",
	"invitations":           changing,
	"job_attempts":          "SELECT, INSERT, UPDATE (lease_until, outcome, finished_at)",
	"jobs":                  "SELECT, INSERT, UPDATE (state, finished_at)",
	"late_results":          appending,
	"memberships":           changing,
	"organizations":         keeping,
	"passkeys":              changing,
	"pbs_statement":         readOnly,
	"project_access":        changing,
	"project_permissions":   readOnly,
	"projects":              changing,
	"provider_addresses":    readOnly,
	"recovery_codes":        changing,
	"recovery_kits":         "SELECT, INSERT, UPDATE (accepted_at, account_holder, voided_at, voided_by)",
	"repositories":          "SELECT, INSERT, UPDATE (state, problem, engine_id, config, unknown_key_files, missing_key_files, key_files_checked_at)",
	"repository_keys":       appending,
	"reservations":          "SELECT, INSERT, UPDATE (stopped_how, reconciled_at, real_state, released_at)",
	"roles":                 changing,
	"schema_migrations":     readOnly,
	"service_accounts":      changing,
	"sessions":              changing,
	"sign_in_attempts":      changing,
	"sign_in_guesses":       changing,
	"sign_in_method_setups": changing,
	"storage_credentials": "INSERT, UPDATE (state, can_write, can_delete, can_delete_versions, tested_at), " +
		"SELECT (id, organization_id, storage_id, identity, state, can_write, can_delete, can_delete_versions, tested_at, expires_at, created_by, created_at)",
	"storage_tests":   "SELECT, INSERT, UPDATE (state, problem, steps, remains, abilities, ended_at)",
	"storages":        "SELECT, INSERT, UPDATE (name, address, settings, abilities, abilities_tested_at, removed_at)",
	"team_members":    "SELECT, INSERT, DELETE",
	"teams":           changing,
	"user_identities": changing,
	"users":           keeping,
	"workers":         "SELECT, INSERT, UPDATE (gone_at)",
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
	if err := giveToOpener(ctx, tx, application); err != nil {
		return err
	}
	return refuseTooManyRights(ctx, tx, user)
}

func OpenerOf(owner string) string {
	return owner[:min(len(owner), longestRole-len(openerSuffix))] + openerSuffix
}

func giveToOpener(ctx context.Context, tx pgx.Tx, application string) error {
	name, err := prepareOpener(ctx, tx)
	if err != nil {
		return err
	}
	opener := pgx.Identifier{name}.Sanitize()
	_, err = tx.Exec(ctx, strings.Join([]string{
		"GRANT USAGE, CREATE ON SCHEMA public TO " + opener,
		"ALTER FUNCTION " + openCredential + " OWNER TO " + opener,
		"REVOKE CREATE ON SCHEMA public FROM " + opener,
		"REVOKE ALL ON FUNCTION " + openCredential + " FROM PUBLIC, " + application,
		"GRANT EXECUTE ON FUNCTION " + openCredential + " TO " + application,
		"REVOKE ALL ON ALL TABLES IN SCHEMA public FROM " + opener,
		"GRANT SELECT, UPDATE (recorded_at) ON public.bucket_owners TO " + opener,
		"GRANT SELECT, UPDATE (created_at) ON public.storages, public.storage_credentials TO " + opener,
	}, ";"))
	return fault.Wrap("give open_credential to its owner", err)
}

func prepareOpener(ctx context.Context, tx pgx.Tx) (string, error) {
	var owner string
	var makesRoles, exists, strong, joined bool
	if err := tx.QueryRow(ctx, `SELECT rolname::text, rolsuper OR rolcreaterole FROM pg_roles WHERE rolname = current_user`).Scan(&owner, &makesRoles); err != nil {
		return "", fault.Wrap("read the user of the migrations", err)
	}
	opener := OpenerOf(owner)
	quoted, quotedOwner := pgx.Identifier{opener}.Sanitize(), pgx.Identifier{owner}.Sanitize()
	if err := tx.QueryRow(ctx, `
		SELECT count(*) > 0, coalesce(bool_or(rolcanlogin OR rolsuper OR rolcreaterole OR rolcreatedb OR rolbypassrls OR rolreplication), false),
			coalesce(bool_or(EXISTS (
				SELECT 1 FROM pg_auth_members m JOIN pg_roles r ON r.oid = m.member
				WHERE m.member = o.oid OR m.roleid = o.oid AND r.rolname <> $2 AND (m.inherit_option OR m.set_option OR NOT r.rolcreaterole)
			)), false)
		FROM pg_roles o WHERE rolname = $1`, opener, owner).Scan(&exists, &strong, &joined); err != nil {
		return "", fault.Wrap("look for the owner of open_credential", err)
	}
	if strong {
		return "", fault.New("the role " + quoted + " can sign in or has rights of an administrator; it may only own open_credential, so take both away")
	}
	if joined {
		return "", fault.New("the role " + quoted + " is a member of another role, or has a member beside " + quotedOwner + "; nobody else may use the rights of the owner of open_credential, so revoke these memberships")
	}
	if exists {
		return opener, nil
	}
	create := "CREATE ROLE " + quoted + " NOLOGIN; GRANT " + quoted + " TO " + quotedOwner
	if !makesRoles {
		return "", fault.New("the database has no role " + quoted + ", which has to own open_credential; run as an administrator of PostgreSQL: " + create)
	}
	_, err := tx.Exec(ctx, create)
	return opener, fault.Wrap("create the owner of open_credential", err)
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
				OR has_schema_privilege(r.oid, 'public', 'CREATE')
				OR has_column_privilege(r.oid, 'public.storage_credentials', 'sealed_secret', 'SELECT')
				OR EXISTS (
					SELECT 1 FROM unnest('{provider_addresses,bucket_owners,pbs_statement}'::text[]) record
					WHERE has_table_privilege(r.oid, 'public.' || record, 'DELETE, TRUNCATE') OR has_any_column_privilege(r.oid, 'public.' || record, 'INSERT, UPDATE')
				))
		) OR EXISTS (
			SELECT 1 FROM pg_proc WHERE oid = to_regprocedure($3) AND pg_has_role($1::name, proowner, 'MEMBER')
		)`, user, slices.Collect(maps.Keys(Rights)), openCredential).Scan(&tooMany)
	if err != nil {
		return fault.Wrap("read the rights of the database user", err)
	}
	if tooMany {
		return fault.New("the database user of ARK_DATABASE_URL_FILE can change the audit log, the tables or the record of the operator, or can read sealed credentials; give the server a user of its own, without membership in other roles, and run ark-server migrate")
	}
	return nil
}

func notMigrated() error {
	return fault.New("the database does not fit this version of Ark; run ark-server migrate")
}

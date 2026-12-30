package account

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LunarLabsLLC/Ark/backend/internal/audit"
	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/endings"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/paging"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
)

type Account struct {
	ID            string    `json:"id"`
	Email         string    `json:"email"`
	Name          string    `json:"name"`
	InstanceAdmin bool      `json:"instance_admin"`
	UsesTwoStep   bool      `json:"two_step"`
	CreatedAt     time.Time `json:"created_at"`
}

const selectAccounts = `SELECT id::text, email, name, instance_admin, uses_two_step(id), created_at FROM users `

func Read(ctx context.Context, db database.Querier, id string) (Account, error) {
	rows, err := db.Query(ctx, selectAccounts+`WHERE id = $1`, id)
	return database.One(rows, err, pgx.RowToStructByPos[Account], "account")
}

type Organization struct {
	ID   string `json:"id"`
	Slug string `json:"slug"`
	Name string `json:"name"`
}

type Listed struct {
	Account
	SignInMethods     []string       `json:"sign_in_methods"`
	LastActiveAt      *time.Time     `json:"last_active_at"`
	Organizations     []Organization `json:"organizations"`
	OrganizationCount int            `json:"organization_count"`
}

const selectListed = `
	SELECT u.id::text, u.email, u.name, u.instance_admin, uses_two_step(u.id), u.created_at, array_remove(ARRAY[
			CASE WHEN u.password_hash IS NOT NULL THEN 'password' END,
			CASE WHEN EXISTS (SELECT 1 FROM user_identities i WHERE i.user_id = u.id) THEN 'provider' END,
			CASE WHEN EXISTS (SELECT 1 FROM passkeys k WHERE k.user_id = u.id) THEN 'passkey' END
		], NULL),
		(SELECT max(s.last_seen_at) FROM sessions s WHERE s.user_id = u.id),
		(SELECT coalesce(jsonb_agg(jsonb_build_object('id', o.id, 'slug', o.slug, 'name', o.name) ORDER BY o.created_at, o.id), '[]') FROM (
			SELECT o.* FROM memberships m JOIN organizations o ON o.id = m.organization_id WHERE m.user_id = u.id ORDER BY o.created_at, o.id LIMIT 100
		) o),
		(SELECT count(*) FROM memberships m WHERE m.user_id = u.id)
	FROM users u `

func scanListed(row pgx.CollectableRow) (Listed, error) {
	var l Listed
	return l, row.Scan(&l.ID, &l.Email, &l.Name, &l.InstanceAdmin, &l.UsesTwoStep, &l.CreatedAt, &l.SignInMethods, &l.LastActiveAt, &l.Organizations, &l.OrganizationCount)
}

func List(ctx context.Context, db database.Querier, page paging.Page) (paging.List[Listed], error) {
	at, id, err := page.After()
	if err != nil {
		return paging.List[Listed]{}, err
	}
	rows, err := db.Query(ctx, selectListed+`
		WHERE $1::timestamptz IS NULL OR (u.created_at, u.id) > ($1, $2::uuid) ORDER BY u.created_at, u.id LIMIT $3`, at, id, page.Limit+1)
	if err != nil {
		return paging.List[Listed]{}, fault.Wrap("list accounts", err)
	}
	found, err := pgx.CollectRows(rows, scanListed)
	if err != nil {
		return paging.List[Listed]{}, fault.Wrap("read accounts", err)
	}
	return paging.Cut(found, page.Limit, func(l Listed) paging.TimeCursor { return paging.TimeCursor{At: l.CreatedAt, ID: l.ID} }), nil
}

func (a Account) Target() audit.Target {
	return audit.Target{Type: "account", ID: &a.ID, Name: a.Name}
}

func (a Account) Record(ctx context.Context, tx pgx.Tx, action string, details map[string]any) error {
	return audit.Record(ctx, tx, audit.Entry{
		Action: action, Actor: &audit.Actor{Type: "user", ID: &a.ID, Name: a.Name}, Target: a.Target(), Details: details,
	})
}

func Hold(ctx context.Context, tx pgx.Tx, id string) error {
	_, err := tx.Exec(ctx, `SELECT 1 FROM users WHERE id = $1 FOR SHARE`, id)
	return fault.Wrap("hold the account", err)
}

func EditOwn(ctx context.Context, pool *pgxpool.Pool, principal authz.Principal, change func(pgx.Tx, Account) error) error {
	return database.InTx(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT 1 FROM users WHERE id = $1 FOR UPDATE`, principal.UserID); err != nil {
			return fault.Wrap("lock the account", err)
		}
		return principal.WhileSignedIn(ctx, tx, func() error {
			a, err := Read(ctx, tx, principal.UserID)
			if err != nil {
				return err
			}
			return change(tx, a)
		})
	})
}

func Edit(ctx context.Context, pool *pgxpool.Pool, principal authz.Principal, action string, change func(pgx.Tx, Account) (map[string]any, error)) error {
	return EditOwn(ctx, pool, principal, func(tx pgx.Tx, a Account) error {
		details, err := change(tx, a)
		if err != nil {
			return err
		}
		return a.Record(ctx, tx, action, details)
	})
}

func EditSignIn(ctx context.Context, pool *pgxpool.Pool, principal authz.Principal, passkeyHost, action string, change func(pgx.Tx, Account) (map[string]any, error)) error {
	return Edit(ctx, pool, principal, action, func(tx pgx.Tx, a Account) (map[string]any, error) {
		details, err := change(tx, a)
		if err != nil {
			return nil, err
		}
		if err := a.keepsAWayIn(ctx, tx, passkeyHost); err != nil {
			return nil, err
		}
		return details, EndOtherSessions(ctx, tx, principal)
	})
}

func EndOtherSessions(ctx context.Context, tx pgx.Tx, principal authz.Principal) error {
	if _, err := endings.Sessions(ctx, tx, `user_id = $1 AND id <> $2`, principal.UserID, principal.SessionID); err != nil {
		return err
	}
	return endings.Attempts(ctx, tx, "", `user_id = $1`, principal.UserID)
}

func (a Account) keepsAWayIn(ctx context.Context, tx pgx.Tx, passkeyHost string) error {
	var remains bool
	if err := tx.QueryRow(ctx, `SELECT can_sign_in_without($1, NULL, $2)`, a.ID, passkeyHost).Scan(&remains); err != nil {
		return fault.Wrap("look for another way to sign in", err)
	}
	if !remains {
		return OnlyWayIn()
	}
	return nil
}

func OnlyWayIn() error {
	return problem.Conflict("last_sign_in_method", "This is your only way to sign in. Add another one first.")
}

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

func List(ctx context.Context, db database.Querier, page paging.Page) (paging.List[Account], error) {
	at, id, err := page.After()
	if err != nil {
		return paging.List[Account]{}, err
	}
	rows, err := db.Query(ctx, selectAccounts+`
		WHERE $1::timestamptz IS NULL OR (created_at, id) > ($1, $2::uuid) ORDER BY created_at, id LIMIT $3`, at, id, page.Limit+1)
	if err != nil {
		return paging.List[Account]{}, fault.Wrap("list accounts", err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Account])
	if err != nil {
		return paging.List[Account]{}, fault.Wrap("read accounts", err)
	}
	return paging.Cut(found, page.Limit, func(a Account) paging.TimeCursor { return paging.TimeCursor{At: a.CreatedAt, ID: a.ID} }), nil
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

package tenancy

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LunarLabsLLC/Ark/backend/internal/audit"
	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
)

func Administer(ctx context.Context, pool *pgxpool.Pool, grant authz.Grant, needs authz.Permission, change func(pgx.Tx, authz.Grant) error) error {
	principal, _ := authz.PrincipalFrom(ctx)
	return database.InTx(ctx, pool, func(tx pgx.Tx) error {
		if err := LockOrganization(ctx, tx, grant.OrgID); err != nil {
			return err
		}
		return principal.WhileSignedIn(ctx, tx, func() error {
			current, err := authz.Authorize(ctx, tx, principal, authz.Target{Org: grant.OrgID, Project: grant.ProjectID}, needs)
			if err != nil {
				return err
			}
			before, err := rightsOfOtherAdministrators(ctx, tx, grant.OrgID, principal.UserID)
			if err != nil {
				return err
			}
			if err := change(tx, current); err != nil {
				return err
			}
			after, err := rightsOfOtherAdministrators(ctx, tx, grant.OrgID, principal.UserID)
			if err != nil {
				return err
			}
			for right := range before {
				if !after[right] && !after[heldRight{user: right.user, permission: right.permission}] {
					return problem.Forbidden("administrator_stays", "Nobody can take rights away from another administrator. Only they can step down themselves.")
				}
			}
			return requireOwner(ctx, tx, grant.OrgID)
		})
	})
}

func LockOrganization(ctx context.Context, tx pgx.Tx, orgID string) error {
	_, err := tx.Exec(ctx, `SELECT 1 FROM organizations WHERE id = $1 FOR UPDATE`, orgID)
	return fault.Wrap("lock the organization", err)
}

type heldRight struct {
	user, project, permission string
}

func rightsOfOtherAdministrators(ctx context.Context, tx pgx.Tx, orgID, exceptUserID string) (map[heldRight]bool, error) {
	rows, err := tx.Query(ctx, `
		SELECT m.user_id::text, '' AS project, unnest(r.permissions) FROM memberships m JOIN roles r ON r.id = m.role_id
		WHERE m.organization_id = $1 AND m.user_id <> $2 AND r.permissions && $3
		UNION
		SELECT m.user_id::text, a.project_id::text, unnest(a.permissions) FROM memberships m JOIN roles r ON r.id = m.role_id
		JOIN project_permissions a ON a.organization_id = m.organization_id AND a.actor_id = m.user_id
		WHERE m.organization_id = $1 AND m.user_id <> $2 AND r.permissions && $3`, orgID, exceptUserID, authz.Administrator)
	if err != nil {
		return nil, fault.Wrap("read the rights of the administrators", err)
	}
	held := map[heldRight]bool{}
	var right heldRight
	_, err = pgx.ForEachRow(rows, []any{&right.user, &right.project, &right.permission}, func() error {
		if right.project == "" || authz.InProject.Has(authz.Permission(right.permission)) {
			held[right] = true
		}
		return nil
	})
	return held, fault.Wrap("read the rights of the administrators", err)
}

func requireOwner(ctx context.Context, tx pgx.Tx, orgID string) error {
	var owned bool
	err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM memberships m JOIN roles r ON r.id = m.role_id WHERE m.organization_id = $1 AND r.organization_id IS NULL AND r.key = $2
		)`, orgID, authz.RoleOwner).Scan(&owned)
	if err != nil {
		return fault.Wrap("look for an owner", err)
	}
	if !owned {
		return problem.Conflict("last_owner", "This organization needs an owner. Make someone else an owner first.")
	}
	return nil
}

func Record(ctx context.Context, tx pgx.Tx, grant authz.Grant, action, kind, id, name string, details map[string]any) error {
	return audit.Record(ctx, tx, audit.Entry{
		Action: action, OrgID: grant.OrgID, ProjectID: grant.ProjectID, Target: audit.Target{Type: kind, ID: &id, Name: name}, Details: details,
	})
}

package authz

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
)

type Holder struct {
	TeamID           string
	UserID           string
	ServiceAccountID string
}

func (g Grant) ReachesEveryProject() bool {
	return g.orgRole.Has(ProjectRead)
}

func (g Grant) RightsWith(projectAccess Set) Set {
	return InProject.Intersect(g.with(projectAccess).Permissions)
}

func (g Grant) In(ctx context.Context, db database.Querier, projectID string) (Grant, error) {
	var projectAccess Set
	err := db.QueryRow(ctx, `
		SELECT ARRAY(SELECT DISTINCT unnest(permissions) FROM project_permissions WHERE organization_id = $1 AND project_id = $2 AND actor_id = $3)`,
		g.OrgID, projectID, g.ActorID()).Scan(&projectAccess)
	return g.with(projectAccess), fault.Wrap("read project access", err)
}

func (g Grant) RequireAccessOf(ctx context.Context, db database.Querier, holder Holder) error {
	rows, err := db.Query(ctx, `
		SELECT r.permissions, ARRAY(
			SELECT DISTINCT unnest(o.permissions) FROM project_permissions o WHERE o.organization_id = $1 AND o.project_id = a.project_id AND o.actor_id = $5)
		FROM project_access a JOIN roles r ON r.id = a.role_id
		WHERE a.organization_id = $1 AND (a.team_id = nullif($2, '')::uuid OR a.user_id = nullif($3, '')::uuid OR a.service_account_id = nullif($4, '')::uuid
			OR a.team_id IN (SELECT t.team_id FROM team_members t WHERE t.organization_id = $1 AND t.user_id = nullif($3, '')::uuid))`,
		g.OrgID, holder.TeamID, holder.UserID, holder.ServiceAccountID, g.ActorID())
	if err != nil {
		return fault.Wrap("read project access", err)
	}
	var theirs, own Set
	_, err = pgx.ForEachRow(rows, []any{&theirs, &own}, func() error {
		return g.with(own).RequireAll(theirs.Intersect(InProject))
	})
	return err
}

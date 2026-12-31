package access

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/paging"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/validate"
	"github.com/LunarLabsLLC/Ark/backend/internal/tenancy"
)

type Project struct {
	ID          string    `json:"id"`
	Slug        string    `json:"slug"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	Permissions authz.Set `json:"permissions"`
}

const selectProjects = `
	SELECT p.id::text, p.slug, p.name, p.description, p.created_at,
		ARRAY(SELECT unnest(a.permissions) FROM project_permissions a WHERE a.organization_id = p.organization_id AND a.project_id = p.id AND a.actor_id = $2)
	FROM projects p WHERE p.organization_id = $1 `

func scanProject(grant authz.Grant) pgx.RowToFunc[Project] {
	return func(row pgx.CollectableRow) (Project, error) {
		p, err := pgx.RowToStructByPos[Project](row)
		p.Permissions = grant.RightsWith(p.Permissions)
		return p, err
	}
}

func (s *Service) Projects(ctx context.Context, grant authz.Grant, onlyProjectID string, page paging.Page) (paging.List[Project], error) {
	at, id, err := page.After()
	if err != nil {
		return paging.List[Project]{}, err
	}
	rows, err := s.pool.Query(ctx, selectProjects+`
		AND ($6 OR EXISTS (SELECT 1 FROM project_permissions a WHERE a.organization_id = $1 AND a.project_id = p.id AND a.actor_id = $2 AND $7 = ANY (a.permissions)))
		AND ($8 = '' OR p.id = nullif($8, '')::uuid)
		AND ($3::timestamptz IS NULL OR (p.created_at, p.id) > ($3, $4::uuid)) ORDER BY p.created_at, p.id LIMIT $5`,
		grant.OrgID, grant.ActorID(), at, id, page.Limit+1, grant.ReachesEveryProject(), authz.ProjectRead, onlyProjectID)
	if err != nil {
		return paging.List[Project]{}, fault.Wrap("list projects", err)
	}
	projects, err := pgx.CollectRows(rows, scanProject(grant))
	if err != nil {
		return paging.List[Project]{}, fault.Wrap("read projects", err)
	}
	return paging.Cut(projects, page.Limit, func(p Project) paging.TimeCursor { return paging.TimeCursor{At: p.CreatedAt, ID: p.ID} }), nil
}

func (s *Service) Project(ctx context.Context, grant authz.Grant) (Project, error) {
	return findProject(ctx, s.pool, grant)
}

func findProject(ctx context.Context, db database.Querier, grant authz.Grant) (Project, error) {
	rows, err := db.Query(ctx, selectProjects+`AND p.id = $3`, grant.OrgID, grant.ActorID(), grant.ProjectID)
	return database.One(rows, err, scanProject(grant), "project")
}

func (s *Service) CreateProject(ctx context.Context, grant authz.Grant, slug string, label Label) (project Project, err error) {
	var fields validate.Fields
	label.Name, label.Description, slug = fields.Name("name", label.Name), fields.Description("description", label.Description), fields.Slug("slug", slug, 2, 48)
	if err := fields.Err(); err != nil {
		return Project{}, err
	}
	err = tenancy.Administer(ctx, s.pool, grant, authz.ProjectCreate, func(tx pgx.Tx, grant authz.Grant) error {
		if err := tenancy.RequireRoom(ctx, tx, maxProjects, "projects in an organization", `projects WHERE organization_id = $1`, grant.OrgID); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, `INSERT INTO projects (organization_id, slug, name, description) VALUES ($1, $2, $3, $4) RETURNING id::text`,
			grant.OrgID, slug, label.Name, label.Description).Scan(&grant.ProjectID)
		if err != nil {
			return fault.Wrap("create the project", err)
		}
		if project, err = findProject(ctx, tx, grant); err != nil {
			return err
		}
		return tenancy.Record(ctx, tx, grant, "project.create", "project", project.ID, project.Name, map[string]any{"slug": slug})
	})
	if constraint, _ := database.UniqueViolation(err); constraint == "projects_slug_key" {
		return Project{}, problem.Conflict("slug_taken", "This short name is already in use in the organization.")
	}
	return project, err
}

func (s *Service) UpdateProject(ctx context.Context, grant authz.Grant, label Label) (after Project, err error) {
	if label, err = label.check(); err != nil {
		return Project{}, err
	}
	err = tenancy.Administer(ctx, s.pool, grant, authz.ProjectUpdate, func(tx pgx.Tx, grant authz.Grant) error {
		before, err := findProject(ctx, tx, grant)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE projects SET name = $2, description = $3 WHERE id = $1`, before.ID, label.Name, label.Description); err != nil {
			return fault.Wrap("change the project", err)
		}
		if after, err = findProject(ctx, tx, grant); err != nil {
			return err
		}
		return tenancy.Record(ctx, tx, grant, "project.update", "project", after.ID, after.Name, map[string]any{"from": before.Name})
	})
	return after, err
}

type endedKey struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	OwnerType string `json:"owner_type"`
	OwnerID   string `json:"owner_id"`
}

func (s *Service) DeleteProject(ctx context.Context, grant authz.Grant) error {
	return tenancy.Administer(ctx, s.pool, grant, authz.ProjectDelete, func(tx pgx.Tx, grant authz.Grant) error {
		project, err := findProject(ctx, tx, grant)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, selectAccess, grant.OrgID, project.ID)
		if err != nil {
			return fault.Wrap("read project access", err)
		}
		given, err := pgx.CollectRows(rows, scanAccess)
		if err != nil {
			return fault.Wrap("read project access", err)
		}
		for _, access := range given {
			if err := grant.RequireAll(access.permissions.Intersect(authz.InProject)); err != nil {
				return err
			}
		}
		rows, err = tx.Query(ctx, `
			SELECT id::text, name, CASE WHEN user_id IS NULL THEN 'service_account' ELSE 'user' END, coalesce(user_id, service_account_id)::text
			FROM api_keys WHERE project_id = $1 AND revoked_at IS NULL AND expires_at > now() ORDER BY created_at, id`, project.ID)
		if err != nil {
			return fault.Wrap("read the keys of the project", err)
		}
		keys, err := pgx.CollectRows(rows, pgx.RowToStructByPos[endedKey])
		if err != nil {
			return fault.Wrap("read the keys of the project", err)
		}
		_, err = tx.Exec(ctx, `DELETE FROM projects WHERE id = $1`, project.ID)
		if _, kept := database.ForeignKeyViolation(err); kept {
			return problem.Conflict("project_has_machines", "This project has or had a machine. Ark keeps the history of every machine.")
		}
		if err != nil {
			return fault.Wrap("delete the project", err)
		}
		return tenancy.Record(ctx, tx, grant, "project.delete", "project", project.ID, project.Name, map[string]any{
			"slug": project.Slug, "access": given, "working_keys": keys,
		})
	})
}

type HolderType string

const (
	TeamHolder           HolderType = "team"
	MemberHolder         HolderType = "member"
	ServiceAccountHolder HolderType = "service_account"
)

type Holder struct {
	Type HolderType `json:"type"`
	ID   string     `json:"id"`
	Name string     `json:"name"`
}

type ProjectAccess struct {
	ID        string          `json:"id"`
	Holder    Holder          `json:"holder"`
	Role      tenancy.RoleRef `json:"role"`
	CreatedAt time.Time       `json:"created_at"`

	permissions authz.Set
}

const selectAccess = `
	SELECT a.id::text, CASE WHEN a.team_id IS NOT NULL THEN 'team' WHEN a.user_id IS NOT NULL THEN 'member' ELSE 'service_account' END,
		coalesce(a.team_id, a.user_id, a.service_account_id)::text, coalesce(t.name, u.name, s.name), r.id::text, r.key, r.name, a.created_at, r.permissions
	FROM project_access a
	JOIN roles r ON r.id = a.role_id
	LEFT JOIN teams t ON t.id = a.team_id
	LEFT JOIN users u ON u.id = a.user_id
	LEFT JOIN service_accounts s ON s.id = a.service_account_id
	WHERE a.organization_id = $1 AND a.project_id = $2 `

func scanAccess(row pgx.CollectableRow) (ProjectAccess, error) {
	var a ProjectAccess
	return a, row.Scan(&a.ID, &a.Holder.Type, &a.Holder.ID, &a.Holder.Name, &a.Role.ID, &a.Role.Key, &a.Role.Name, &a.CreatedAt, &a.permissions)
}

func (s *Service) ProjectAccess(ctx context.Context, grant authz.Grant, page paging.Page) (paging.List[ProjectAccess], error) {
	at, id, err := page.After()
	if err != nil {
		return paging.List[ProjectAccess]{}, err
	}
	rows, err := s.pool.Query(ctx, selectAccess+`AND ($3::timestamptz IS NULL OR (a.created_at, a.id) > ($3, $4::uuid)) ORDER BY a.created_at, a.id LIMIT $5`,
		grant.OrgID, grant.ProjectID, at, id, page.Limit+1)
	if err != nil {
		return paging.List[ProjectAccess]{}, fault.Wrap("list project access", err)
	}
	list, err := pgx.CollectRows(rows, scanAccess)
	if err != nil {
		return paging.List[ProjectAccess]{}, fault.Wrap("read project access", err)
	}
	return paging.Cut(list, page.Limit, func(a ProjectAccess) paging.TimeCursor { return paging.TimeCursor{At: a.CreatedAt, ID: a.ID} }), nil
}

func findAccess(ctx context.Context, tx pgx.Tx, grant authz.Grant, accessID string) (ProjectAccess, error) {
	if !validate.UUID(accessID) {
		return ProjectAccess{}, problem.NotFound("project access")
	}
	rows, err := tx.Query(ctx, selectAccess+`AND a.id = $3`, grant.OrgID, grant.ProjectID, accessID)
	return database.One(rows, err, scanAccess, "project access")
}

func (s *Service) SetProjectAccess(ctx context.Context, grant authz.Grant, holder Holder, roleID string) (given ProjectAccess, err error) {
	column, find := "", ""
	switch holder.Type {
	case TeamHolder:
		column, find = "team_id", `SELECT id::text FROM teams WHERE organization_id = $1 AND id = $2`
	case MemberHolder:
		column, find = "user_id", `SELECT user_id::text FROM memberships WHERE organization_id = $1 AND user_id = $2`
	case ServiceAccountHolder:
		column, find = "service_account_id", `SELECT id::text FROM service_accounts WHERE organization_id = $1 AND id = $2`
	default:
		return ProjectAccess{}, problem.InvalidField("holder.type", "must be team, member or service_account")
	}
	if !validate.UUID(holder.ID) {
		return ProjectAccess{}, problem.InvalidField("holder.id", "must be an ID")
	}
	err = tenancy.Administer(ctx, s.pool, grant, authz.ProjectGrant, func(tx pgx.Tx, grant authz.Grant) error {
		role, err := roleForProject(ctx, tx, grant, roleID)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, find, grant.OrgID, holder.ID)
		holderID, err := database.One(rows, err, pgx.RowTo[string], "holder")
		if err != nil {
			return err
		}
		rows, err = tx.Query(ctx, selectAccess+`AND a.`+column+` = $3`, grant.OrgID, grant.ProjectID, holderID)
		if err != nil {
			return fault.Wrap("read project access", err)
		}
		earlier, err := pgx.CollectRows(rows, scanAccess)
		if err != nil {
			return fault.Wrap("read project access", err)
		}
		details := map[string]any{"holder_type": holder.Type, "holder_id": holderID, "role": role.Ref()}
		for _, before := range earlier {
			if err := grant.RequireAll(before.permissions.Intersect(authz.InProject)); err != nil {
				return err
			}
			details["from"] = before.Role
		}
		if len(earlier) == 0 {
			if err := tenancy.RequireRoom(ctx, tx, maxPerProject, "teams, members and service accounts with access to a project",
				`project_access WHERE project_id = $1`, grant.ProjectID); err != nil {
				return err
			}
		}
		var id string
		if err := tx.QueryRow(ctx, `
			INSERT INTO project_access (organization_id, project_id, role_id, `+column+`) VALUES ($1, $2, $3, $4)
			ON CONFLICT ON CONSTRAINT project_access_once DO UPDATE SET role_id = EXCLUDED.role_id RETURNING id::text`,
			grant.OrgID, grant.ProjectID, role.ID, holderID).Scan(&id); err != nil {
			return fault.Wrap("give project access", err)
		}
		if given, err = findAccess(ctx, tx, grant, id); err != nil {
			return err
		}
		return tenancy.Record(ctx, tx, grant, "project_access.set", "project_access", id, given.Holder.Name, details)
	})
	return given, err
}

func roleForProject(ctx context.Context, tx pgx.Tx, grant authz.Grant, roleID string) (tenancy.Role, error) {
	role, err := tenancy.FindRole(ctx, tx, grant.OrgID, roleID)
	if err != nil {
		return tenancy.Role{}, err
	}
	counted := role.Permissions.Intersect(authz.InProject)
	if role.Key == authz.RoleOwner || len(counted) == 0 {
		return tenancy.Role{}, problem.InvalidField("role_id", "is not a role for one project")
	}
	return role, grant.RequireAll(counted)
}

func (s *Service) EndProjectAccess(ctx context.Context, grant authz.Grant, accessID string) error {
	return tenancy.Administer(ctx, s.pool, grant, authz.ProjectGrant, func(tx pgx.Tx, grant authz.Grant) error {
		access, err := findAccess(ctx, tx, grant, accessID)
		if err != nil {
			return err
		}
		if err := grant.RequireAll(access.permissions.Intersect(authz.InProject)); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM project_access WHERE id = $1`, access.ID); err != nil {
			return fault.Wrap("end project access", err)
		}
		return tenancy.Record(ctx, tx, grant, "project_access.delete", "project_access", access.ID, access.Holder.Name, map[string]any{
			"holder_type": access.Holder.Type, "holder_id": access.Holder.ID, "role": access.Role,
		})
	})
}

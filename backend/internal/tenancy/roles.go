package tenancy

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/paging"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/validate"
)

const maxRoles = 50

type RoleRef struct {
	ID   string `json:"id"`
	Key  string `json:"key"`
	Name string `json:"name"`
}

type Role struct {
	ID          string    `json:"id"`
	Key         string    `json:"key"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	BuiltIn     bool      `json:"built_in"`
	Permissions authz.Set `json:"permissions"`
	Assigned    int       `json:"assigned"`
}

func (r Role) Ref() RoleRef {
	return RoleRef{ID: r.ID, Key: r.Key, Name: r.Name}
}

const selectRoles = `
	SELECT r.id::text, r.key, r.name, r.description, r.organization_id IS NULL, r.permissions,
		(SELECT count(*) FROM memberships m WHERE m.role_id = r.id AND m.organization_id = $1)
		+ (SELECT count(*) FROM invitations i WHERE i.role_id = r.id AND i.organization_id = $1 AND i.expires_at > now())
		+ (SELECT count(*) FROM service_accounts s WHERE s.role_id = r.id AND s.organization_id = $1)
		+ (SELECT count(*) FROM project_access a WHERE a.role_id = r.id AND a.organization_id = $1)
	FROM roles r WHERE (r.organization_id IS NULL OR r.organization_id = $1) `

func (s *Service) Roles(ctx context.Context, grant authz.Grant) (paging.Whole[Role], error) {
	rows, err := s.pool.Query(ctx, selectRoles+`ORDER BY r.position, r.name, r.id`, grant.OrgID)
	if err != nil {
		return paging.Whole[Role]{}, fault.Wrap("list roles", err)
	}
	roles, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Role])
	return paging.All(roles), fault.Wrap("read roles", err)
}

func FindRole(ctx context.Context, tx pgx.Tx, orgID, roleID string) (Role, error) {
	if !validate.UUID(roleID) {
		return Role{}, problem.NotFound("role")
	}
	rows, err := tx.Query(ctx, selectRoles+`AND r.id = $2`, orgID, roleID)
	return database.One(rows, err, pgx.RowToStructByPos[Role], "role")
}

func RoleToGive(ctx context.Context, tx pgx.Tx, grant authz.Grant, roleID string) (Role, error) {
	role, err := FindRole(ctx, tx, grant.OrgID, roleID)
	if err != nil {
		return Role{}, err
	}
	return role, grant.RequireAll(role.Permissions)
}

type RoleTerms struct {
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Permissions authz.Set `json:"permissions"`
}

func (t RoleTerms) check() (RoleTerms, error) {
	var fields validate.Fields
	t.Name, t.Description = fields.Name("name", t.Name), fields.Description("description", t.Description)
	if authz.IsBuiltInRoleName(t.Name) {
		fields.Add("name", "is the name of a built-in role")
	}
	if !authz.All.Covers(t.Permissions) {
		fields.Add("permissions", "has a right that does not exist")
	}
	if !t.Permissions.Has(authz.OrgRead) {
		fields.Add("permissions", "must have "+string(authz.OrgRead))
	}
	t.Permissions = authz.All.Intersect(t.Permissions)
	return t, fields.Err()
}

func (s *Service) CreateRole(ctx context.Context, grant authz.Grant, terms RoleTerms) (role Role, err error) {
	if terms, err = terms.check(); err != nil {
		return Role{}, err
	}
	err = Administer(ctx, s.pool, grant, authz.RoleManage, func(tx pgx.Tx, grant authz.Grant) error {
		if err := grant.RequireAll(terms.Permissions); err != nil {
			return err
		}
		if err := RequireRoom(ctx, tx, maxRoles, "custom roles in an organization", `roles WHERE organization_id = $1`, grant.OrgID); err != nil {
			return err
		}
		var id string
		err := tx.QueryRow(ctx, `
			INSERT INTO roles (id, organization_id, key, name, description, permissions)
			SELECT id, $1, 'custom-' || id, $2, $3, $4 FROM gen_random_uuid() id RETURNING id::text`,
			grant.OrgID, terms.Name, terms.Description, terms.Permissions).Scan(&id)
		if err != nil {
			return fault.Wrap("create the role", err)
		}
		if role, err = FindRole(ctx, tx, grant.OrgID, id); err != nil {
			return err
		}
		return Record(ctx, tx, grant, "role.create", "role", role.ID, role.Name, map[string]any{"permissions": role.Permissions})
	})
	return role, NameTaken(err)
}

func (s *Service) UpdateRole(ctx context.Context, grant authz.Grant, roleID string, terms RoleTerms) (after Role, err error) {
	if terms, err = terms.check(); err != nil {
		return Role{}, err
	}
	err = Administer(ctx, s.pool, grant, authz.RoleManage, func(tx pgx.Tx, grant authz.Grant) error {
		before, err := customRole(ctx, tx, grant, roleID)
		if err != nil {
			return err
		}
		if err := grant.RequireAll(terms.Permissions); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE roles SET name = $2, description = $3, permissions = $4 WHERE id = $1`,
			before.ID, terms.Name, terms.Description, terms.Permissions); err != nil {
			return fault.Wrap("change the role", err)
		}
		if after, err = FindRole(ctx, tx, grant.OrgID, before.ID); err != nil {
			return err
		}
		return Record(ctx, tx, grant, "role.update", "role", after.ID, after.Name, map[string]any{
			"from": before.Name, "permissions_before": before.Permissions, "permissions": after.Permissions,
		})
	})
	return after, NameTaken(err)
}

func (s *Service) DeleteRole(ctx context.Context, grant authz.Grant, roleID string) error {
	return Administer(ctx, s.pool, grant, authz.RoleManage, func(tx pgx.Tx, grant authz.Grant) error {
		role, err := customRole(ctx, tx, grant, roleID)
		if err != nil {
			return err
		}
		if role.Assigned > 0 {
			return problem.Conflict("role_in_use", "Members, invitations, service accounts or project access still use this role. Give them another one first.")
		}
		if _, err := tx.Exec(ctx, `DELETE FROM invitations WHERE role_id = $1 AND expires_at <= now()`, role.ID); err != nil {
			return fault.Wrap("delete the expired invitations of the role", err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM roles WHERE id = $1`, role.ID); err != nil {
			return fault.Wrap("delete the role", err)
		}
		return Record(ctx, tx, grant, "role.delete", "role", role.ID, role.Name, map[string]any{"permissions": role.Permissions})
	})
}

func customRole(ctx context.Context, tx pgx.Tx, grant authz.Grant, roleID string) (Role, error) {
	role, err := FindRole(ctx, tx, grant.OrgID, roleID)
	if err != nil {
		return Role{}, err
	}
	if role.BuiltIn {
		return Role{}, problem.Conflict("built_in_role", "The built-in roles cannot be changed.")
	}
	return role, grant.RequireAll(role.Permissions)
}

func NameTaken(err error) error {
	switch constraint, _ := database.UniqueViolation(err); constraint {
	case "roles_custom_name_key", "teams_name_key", "service_accounts_name_key", "storages_name_key":
		return problem.Conflict("name_taken", "This name is already in use in the organization.")
	}
	return err
}

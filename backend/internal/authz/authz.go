package authz

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/validate"
)

type Target struct {
	Org        string
	Project    string
	AnyProject bool
}

type Grant struct {
	OrgID            string
	ProjectID        string
	UserID           string
	ServiceAccountID string
	Permissions      Set
	orgRole          Set
	keyLimit         Set
}

func (g Grant) with(projectAccess Set) Grant {
	g.Permissions = g.orgRole.Union(projectAccess.Intersect(InProject))
	if g.keyLimit != nil {
		g.Permissions = g.Permissions.Intersect(g.keyLimit)
	}
	return g
}

func (g Grant) ActorID() string {
	return Principal{UserID: g.UserID, ServiceAccountID: g.ServiceAccountID}.ActorID()
}

func (g Grant) Require(anyOf ...Permission) error {
	return require(g.Permissions, anyOf)
}

func require(held Set, anyOf []Permission) error {
	if slices.ContainsFunc(anyOf, held.Has) {
		return nil
	}
	return problem.Forbidden("permission_denied", "This needs the "+strings.Join(Set(anyOf).names(), " or ")+" permission.")
}

func (g Grant) RequireAll(needed Set) error {
	if !g.Permissions.Covers(needed) {
		return Exceeds()
	}
	return nil
}

func Exceeds() error {
	return problem.Forbidden("role_exceeds_your_own", "This includes a right that you do not have yourself.")
}

func Authorize(ctx context.Context, db database.Querier, p Principal, target Target, anyOf ...Permission) (Grant, error) {
	if p.ActorID() == "" || target.Org == "" || len(anyOf) == 0 {
		return Grant{}, Unauthenticated()
	}
	grant, projectAccess, shutOut, err := resolve(ctx, db, p, target)
	if err != nil {
		return Grant{}, err
	}
	if key := p.APIKey; key != nil {
		if key.OrgID != grant.OrgID || key.ProjectID != "" && key.ProjectID != grant.ProjectID && !target.AnyProject {
			return Grant{}, notFound(target)
		}
		grant.keyLimit = key.Scopes.Intersect(Scopes)
	}
	if shutOut {
		return Grant{OrgID: grant.OrgID}, problem.Forbidden("two_step_required", "This organization requires two-step sign-in. Add a passkey or an authenticator app to your account to open it.")
	}
	if target.Project != "" && grant.ProjectID == "" {
		return Grant{}, notFound(target)
	}
	if target.AnyProject {
		grant = grant.with(nil)
		if grant.keyLimit != nil {
			return grant, require(grant.keyLimit, anyOf)
		}
		return grant, nil
	}
	grant = grant.with(projectAccess)
	if target.Project != "" && len(grant.Permissions.Intersect(InProject)) == 0 {
		return Grant{}, notFound(target)
	}
	return grant, grant.Require(anyOf...)
}

func resolve(ctx context.Context, db database.Querier, p Principal, target Target) (grant Grant, projectAccess Set, shutOut bool, err error) {
	orgID, orgSlug := reference(target.Org)
	projectID, projectSlug := reference(target.Project)
	grant.UserID, grant.ServiceAccountID = p.UserID, p.ServiceAccountID
	err = db.QueryRow(ctx, `
		SELECT o.id::text, coalesce(p.id::text, ''), r.permissions,
			ARRAY(SELECT DISTINCT unnest(a.permissions) FROM project_permissions a WHERE a.organization_id = o.id AND a.actor_id = m.actor_id AND a.project_id = p.id),
			o.two_step_required AND m.person AND NOT uses_two_step(m.actor_id)
		FROM (
			SELECT organization_id, role_id, user_id AS actor_id, true AS person FROM memberships WHERE user_id = nullif($1, '')::uuid
			UNION ALL
			SELECT organization_id, role_id, id, false FROM service_accounts WHERE id = nullif($2, '')::uuid AND disabled_at IS NULL
		) m
		JOIN organizations o ON o.id = m.organization_id
		JOIN roles r ON r.id = m.role_id AND (r.organization_id IS NULL OR r.organization_id = o.id)
		LEFT JOIN projects p ON p.organization_id = o.id AND (p.id = $5 OR p.slug = $6)
		WHERE o.id = $3 OR o.slug = $4`,
		p.UserID, p.ServiceAccountID, orgID, orgSlug, projectID, projectSlug).Scan(&grant.OrgID, &grant.ProjectID, &grant.orgRole, &projectAccess, &shutOut)
	if errors.Is(err, pgx.ErrNoRows) {
		return Grant{}, nil, false, notFound(target)
	}
	return grant, projectAccess, shutOut, fault.Wrap("resolve access", err)
}

func reference(ref string) (id pgtype.UUID, slug pgtype.Text) {
	if ref == "" || validate.UUID(ref) && id.Scan(ref) == nil {
		return id, slug
	}
	return pgtype.UUID{}, pgtype.Text{String: ref, Valid: true}
}

func notFound(target Target) error {
	if target.Project != "" {
		return problem.NotFound("project")
	}
	return problem.NotFound("organization")
}

func SyncBuiltInRoles(ctx context.Context, db database.Querier) error {
	for position, role := range BuiltInRoles {
		_, err := db.Exec(ctx, `
			INSERT INTO roles (key, name, permissions, position) VALUES ($1, $2, $3, $4)
			ON CONFLICT (organization_id, key) DO UPDATE
			SET name = EXCLUDED.name, permissions = EXCLUDED.permissions, position = EXCLUDED.position`,
			role.Key, role.Name, role.Permissions, position)
		if err != nil {
			return fault.Wrap("sync the built-in roles", err)
		}
	}
	return nil
}

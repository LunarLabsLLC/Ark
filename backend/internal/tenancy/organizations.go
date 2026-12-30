package tenancy

import (
	"context"
	"crypto/rand"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/paging"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/validate"
)

const maxOrganizations = 1000

type Service struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

type Organization struct {
	ID              string    `json:"id"`
	Slug            string    `json:"slug"`
	Name            string    `json:"name"`
	CreatedAt       time.Time `json:"created_at"`
	Role            RoleRef   `json:"role"`
	Permissions     authz.Set `json:"permissions"`
	TwoStepRequired bool      `json:"two_step_required"`
}

const selectOrganizations = `
	SELECT o.id::text, o.slug, o.name, o.created_at, r.id::text, r.key, r.name,
		CASE WHEN o.two_step_required AND NOT uses_two_step(m.user_id) THEN '{}' ELSE r.permissions END, o.two_step_required
	FROM organizations o JOIN memberships m ON m.organization_id = o.id JOIN roles r ON r.id = m.role_id `

func scanOrganization(row pgx.CollectableRow) (Organization, error) {
	var o Organization
	return o, row.Scan(&o.ID, &o.Slug, &o.Name, &o.CreatedAt, &o.Role.ID, &o.Role.Key, &o.Role.Name, &o.Permissions, &o.TwoStepRequired)
}

func (s *Service) OrganizationsOf(ctx context.Context, userID string, page paging.Page) (paging.List[Organization], error) {
	at, id, err := page.After()
	if err != nil {
		return paging.List[Organization]{}, err
	}
	rows, err := s.pool.Query(ctx, selectOrganizations+`
		WHERE m.user_id = $1 AND ($2::timestamptz IS NULL OR (o.created_at, o.id) > ($2, $3::uuid)) ORDER BY o.created_at, o.id LIMIT $4`,
		userID, at, id, page.Limit+1)
	if err != nil {
		return paging.List[Organization]{}, fault.Wrap("list organizations", err)
	}
	found, err := pgx.CollectRows(rows, scanOrganization)
	if err != nil {
		return paging.List[Organization]{}, fault.Wrap("read organizations", err)
	}
	return paging.Cut(found, page.Limit, func(o Organization) paging.TimeCursor { return paging.TimeCursor{At: o.CreatedAt, ID: o.ID} }), nil
}

func (s *Service) Organization(ctx context.Context, grant authz.Grant) (Organization, error) {
	o := Organization{Permissions: grant.Permissions}
	err := s.pool.QueryRow(ctx, `
		SELECT o.id::text, o.slug, o.name, o.created_at, r.id::text, r.key, r.name, o.two_step_required
		FROM organizations o JOIN (
			SELECT organization_id, role_id FROM memberships WHERE user_id = nullif($2, '')::uuid
			UNION ALL SELECT organization_id, role_id FROM service_accounts WHERE id = nullif($3, '')::uuid
		) m ON m.organization_id = o.id JOIN roles r ON r.id = m.role_id WHERE o.id = $1`, grant.OrgID, grant.UserID, grant.ServiceAccountID).
		Scan(&o.ID, &o.Slug, &o.Name, &o.CreatedAt, &o.Role.ID, &o.Role.Key, &o.Role.Name, &o.TwoStepRequired)
	return o, fault.Wrap("read the organization", err)
}

var notInSlug = regexp.MustCompile(`[^a-z0-9]+`)

func slugFor(name string) string {
	const longest = 40
	slug := strings.Trim(notInSlug.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if len(slug) > longest {
		slug = strings.Trim(slug[:longest], "-")
	}
	if slug == "" || validate.UUID(slug) {
		return "o-" + suffix()
	}
	return slug
}

func suffix() string { return strings.ToLower(rand.Text()[:6]) }

func (s *Service) Create(ctx context.Context, principal authz.Principal, name string) (Organization, error) {
	var fields validate.Fields
	name = fields.Name("name", name)
	if err := fields.Err(); err != nil {
		return Organization{}, err
	}
	created, err := s.create(ctx, principal, name, slugFor(name))
	if _, taken := database.UniqueViolation(err); taken {
		created, err = s.create(ctx, principal, name, slugFor(name)+"-"+suffix())
	}
	return created, err
}

func (s *Service) create(ctx context.Context, principal authz.Principal, name, slug string) (created Organization, err error) {
	if len(slug) < 2 {
		slug += "-" + suffix()
	}
	err = database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		return principal.WhileSignedIn(ctx, tx, func() error {
			if err := RequireRoomInInstance(ctx, tx, maxOrganizations, "organizations", `organizations`); err != nil {
				return err
			}
			var orgID string
			if err := tx.QueryRow(ctx, `INSERT INTO organizations (slug, name) VALUES ($1, $2) RETURNING id::text`, slug, name).Scan(&orgID); err != nil {
				return fault.Wrap("create the organization", err)
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO memberships (organization_id, user_id, role_id) SELECT $1, $2, id FROM roles WHERE organization_id IS NULL AND key = $3`,
				orgID, principal.UserID, authz.RoleOwner); err != nil {
				return fault.Wrap("make the first owner", err)
			}
			rows, err := tx.Query(ctx, selectOrganizations+`WHERE o.id = $1 AND m.user_id = $2`, orgID, principal.UserID)
			if err != nil {
				return fault.Wrap("read the organization", err)
			}
			if created, err = pgx.CollectExactlyOneRow(rows, scanOrganization); err != nil {
				return fault.Wrap("read the organization", err)
			}
			return Record(ctx, tx, authz.Grant{OrgID: orgID}, "organization.create", "organization", orgID, name, map[string]any{"slug": slug})
		})
	})
	return created, err
}

func (s *Service) Rename(ctx context.Context, grant authz.Grant, name string) (Organization, error) {
	var fields validate.Fields
	name = fields.Name("name", name)
	if err := fields.Err(); err != nil {
		return Organization{}, err
	}
	err := Administer(ctx, s.pool, grant, authz.OrgUpdate, func(tx pgx.Tx, grant authz.Grant) error {
		var before string
		if err := tx.QueryRow(ctx, `SELECT name FROM organizations WHERE id = $1`, grant.OrgID).Scan(&before); err != nil {
			return fault.Wrap("read the organization", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE organizations SET name = $2 WHERE id = $1`, grant.OrgID, name); err != nil {
			return fault.Wrap("rename the organization", err)
		}
		return Record(ctx, tx, grant, "organization.update", "organization", grant.OrgID, name, map[string]any{"from": before})
	})
	if err != nil {
		return Organization{}, err
	}
	return s.Organization(ctx, grant)
}

func (s *Service) RequireTwoStep(ctx context.Context, grant authz.Grant, required bool) (Organization, error) {
	err := Administer(ctx, s.pool, grant, authz.MemberManage, func(tx pgx.Tx, grant authz.Grant) error {
		var name string
		var without, administrators int
		if err := tx.QueryRow(ctx, `
			SELECT o.name, count(*) FILTER (WHERE NOT uses_two_step(m.user_id)), count(*) FILTER (WHERE NOT uses_two_step(m.user_id) AND r.permissions && $2)
			FROM organizations o JOIN memberships m ON m.organization_id = o.id JOIN roles r ON r.id = m.role_id WHERE o.id = $1 GROUP BY o.id`,
			grant.OrgID, authz.Administrator).Scan(&name, &without, &administrators); err != nil {
			return fault.Wrap("count the members without two-step sign-in", err)
		}
		if required && administrators > 0 {
			return problem.Conflict("administrator_without_two_step", "At least one administrator does not use two-step sign-in and would be shut out. Everyone who manages members or roles has to add a passkey or an authenticator app first.")
		}
		if _, err := tx.Exec(ctx, `UPDATE organizations SET two_step_required = $2 WHERE id = $1`, grant.OrgID, required); err != nil {
			return fault.Wrap("change whether two-step sign-in is required", err)
		}
		return Record(ctx, tx, grant, "organization.two_step_change", "organization", grant.OrgID, name, map[string]any{"required": required, "members_without": without})
	})
	if err != nil {
		return Organization{}, err
	}
	return s.Organization(ctx, grant)
}

type Summary struct {
	ID        string    `json:"id"`
	Slug      string    `json:"slug"`
	Name      string    `json:"name"`
	Owners    []string  `json:"owners"`
	Members   int       `json:"member_count"`
	CreatedAt time.Time `json:"created_at"`
}

func (s *Service) Every(ctx context.Context, page paging.Page) (paging.List[Summary], error) {
	at, id, err := page.After()
	if err != nil {
		return paging.List[Summary]{}, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT o.id::text, o.slug, o.name, ARRAY(
			SELECT u.name FROM memberships m JOIN roles r ON r.id = m.role_id JOIN users u ON u.id = m.user_id
			WHERE m.organization_id = o.id AND r.organization_id IS NULL AND r.key = $4 ORDER BY m.created_at, u.id LIMIT 10
		), (SELECT count(*) FROM memberships m WHERE m.organization_id = o.id), o.created_at
		FROM organizations o WHERE $1::timestamptz IS NULL OR (o.created_at, o.id) > ($1, $2::uuid) ORDER BY o.created_at, o.id LIMIT $3`,
		at, id, page.Limit+1, authz.RoleOwner)
	if err != nil {
		return paging.List[Summary]{}, fault.Wrap("list every organization", err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Summary])
	if err != nil {
		return paging.List[Summary]{}, fault.Wrap("read every organization", err)
	}
	return paging.Cut(found, page.Limit, func(o Summary) paging.TimeCursor { return paging.TimeCursor{At: o.CreatedAt, ID: o.ID} }), nil
}

func RequireRoomInInstance(ctx context.Context, tx pgx.Tx, most int, what, table string) error {
	if _, err := tx.Exec(ctx, `SELECT 1 FROM instance FOR UPDATE`); err != nil {
		return fault.Wrap("lock the instance", err)
	}
	return RequireRoom(ctx, tx, most, what, table)
}

func RequireRoom(ctx context.Context, tx pgx.Tx, most int, what, source string, args ...any) error {
	var used int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM `+source, args...).Scan(&used); err != nil {
		return fault.Wrap("count "+what, err)
	}
	if used >= most {
		return problem.Conflict("limit_reached", "This reaches the limit for "+what+".")
	}
	return nil
}

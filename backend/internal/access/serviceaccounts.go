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

type ServiceAccount struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Role        tenancy.RoleRef `json:"role"`
	WorkingKeys int             `json:"working_key_count"`
	LastUsedAt  *time.Time      `json:"last_used_at"`
	Disabled    bool            `json:"disabled"`
	CreatedAt   time.Time       `json:"created_at"`

	permissions authz.Set
}

type ServiceAccountTerms struct {
	Label
	RoleID   string `json:"role_id"`
	Disabled bool   `json:"disabled"`
}

const selectServiceAccounts = `
	SELECT s.id::text, s.name, s.description, r.id::text, r.key, r.name,
		(SELECT count(*) FROM api_keys k WHERE k.service_account_id = s.id AND k.revoked_at IS NULL AND k.expires_at > now()),
		(SELECT max(k.last_used_at) FROM api_keys k WHERE k.service_account_id = s.id), s.disabled_at IS NOT NULL, s.created_at, r.permissions
	FROM service_accounts s JOIN roles r ON r.id = s.role_id WHERE s.organization_id = $1 `

func scanServiceAccount(row pgx.CollectableRow) (ServiceAccount, error) {
	var a ServiceAccount
	return a, row.Scan(&a.ID, &a.Name, &a.Description, &a.Role.ID, &a.Role.Key, &a.Role.Name, &a.WorkingKeys, &a.LastUsedAt, &a.Disabled, &a.CreatedAt, &a.permissions)
}

func (s *Service) ServiceAccounts(ctx context.Context, grant authz.Grant, page paging.Page) (paging.List[ServiceAccount], error) {
	at, id, err := page.After()
	if err != nil {
		return paging.List[ServiceAccount]{}, err
	}
	rows, err := s.pool.Query(ctx, selectServiceAccounts+`
		AND ($2::timestamptz IS NULL OR (s.created_at, s.id) > ($2, $3::uuid)) ORDER BY s.created_at, s.id LIMIT $4`, grant.OrgID, at, id, page.Limit+1)
	if err != nil {
		return paging.List[ServiceAccount]{}, fault.Wrap("list service accounts", err)
	}
	accounts, err := pgx.CollectRows(rows, scanServiceAccount)
	if err != nil {
		return paging.List[ServiceAccount]{}, fault.Wrap("read service accounts", err)
	}
	return paging.Cut(accounts, page.Limit, func(a ServiceAccount) paging.TimeCursor { return paging.TimeCursor{At: a.CreatedAt, ID: a.ID} }), nil
}

func findServiceAccount(ctx context.Context, tx pgx.Tx, orgID, accountID string) (ServiceAccount, error) {
	if !validate.UUID(accountID) {
		return ServiceAccount{}, problem.NotFound("service account")
	}
	rows, err := tx.Query(ctx, selectServiceAccounts+`AND s.id = $2`, orgID, accountID)
	return database.One(rows, err, scanServiceAccount, "service account")
}

func ManagedServiceAccount(ctx context.Context, tx pgx.Tx, grant authz.Grant, accountID string) (ServiceAccount, error) {
	account, err := findServiceAccount(ctx, tx, grant.OrgID, accountID)
	if err != nil {
		return ServiceAccount{}, err
	}
	if err := grant.RequireAll(account.permissions); err != nil {
		return ServiceAccount{}, err
	}
	return account, grant.RequireAccessOf(ctx, tx, authz.Holder{ServiceAccountID: account.ID})
}

func roleForServiceAccount(ctx context.Context, tx pgx.Tx, grant authz.Grant, roleID string) (tenancy.Role, error) {
	role, err := tenancy.RoleToGive(ctx, tx, grant, roleID)
	if err == nil && role.Key == authz.RoleOwner {
		err = problem.InvalidField("role_id", "is the Owner role, which is for people")
	}
	return role, err
}

func (s *Service) CreateServiceAccount(ctx context.Context, grant authz.Grant, terms ServiceAccountTerms) (account ServiceAccount, err error) {
	if terms.Label, err = terms.check(); err != nil {
		return ServiceAccount{}, err
	}
	err = tenancy.Administer(ctx, s.pool, grant, authz.ServiceAccountManage, func(tx pgx.Tx, grant authz.Grant) error {
		role, err := roleForServiceAccount(ctx, tx, grant, terms.RoleID)
		if err != nil {
			return err
		}
		if err := tenancy.RequireRoom(ctx, tx, maxServiceAccounts, "service accounts in an organization", `service_accounts WHERE organization_id = $1`, grant.OrgID); err != nil {
			return err
		}
		var id string
		if err := tx.QueryRow(ctx, `
			INSERT INTO service_accounts (organization_id, role_id, name, description, disabled_at)
			VALUES ($1, $2, $3, $4, CASE WHEN $5 THEN now() END) RETURNING id::text`,
			grant.OrgID, role.ID, terms.Name, terms.Description, terms.Disabled).Scan(&id); err != nil {
			return fault.Wrap("create the service account", err)
		}
		if account, err = findServiceAccount(ctx, tx, grant.OrgID, id); err != nil {
			return err
		}
		return tenancy.Record(ctx, tx, grant, "service_account.create", "service_account", id, account.Name, map[string]any{"role": account.Role})
	})
	return account, tenancy.NameTaken(err)
}

func (s *Service) UpdateServiceAccount(ctx context.Context, grant authz.Grant, accountID string, terms ServiceAccountTerms) (after ServiceAccount, err error) {
	if terms.Label, err = terms.check(); err != nil {
		return ServiceAccount{}, err
	}
	err = tenancy.Administer(ctx, s.pool, grant, authz.ServiceAccountManage, func(tx pgx.Tx, grant authz.Grant) error {
		before, err := ManagedServiceAccount(ctx, tx, grant, accountID)
		if err != nil {
			return err
		}
		role, err := roleForServiceAccount(ctx, tx, grant, terms.RoleID)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE service_accounts SET name = $2, description = $3, role_id = $4, disabled_at = CASE WHEN $5 THEN coalesce(disabled_at, now()) END WHERE id = $1`,
			before.ID, terms.Name, terms.Description, role.ID, terms.Disabled); err != nil {
			return fault.Wrap("change the service account", err)
		}
		if after, err = findServiceAccount(ctx, tx, grant.OrgID, before.ID); err != nil {
			return err
		}
		return tenancy.Record(ctx, tx, grant, "service_account.update", "service_account", after.ID, after.Name, map[string]any{
			"from": before.Name, "role_before": before.Role, "role": after.Role, "disabled": after.Disabled,
		})
	})
	return after, tenancy.NameTaken(err)
}

func (s *Service) DeleteServiceAccount(ctx context.Context, grant authz.Grant, accountID string) error {
	return tenancy.Administer(ctx, s.pool, grant, authz.ServiceAccountManage, func(tx pgx.Tx, grant authz.Grant) error {
		account, err := ManagedServiceAccount(ctx, tx, grant, accountID)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM service_accounts WHERE id = $1`, account.ID); err != nil {
			return fault.Wrap("delete the service account", err)
		}
		return tenancy.Record(ctx, tx, grant, "service_account.delete", "service_account", account.ID, account.Name, map[string]any{
			"role": account.Role, "working_keys": account.WorkingKeys,
		})
	})
}

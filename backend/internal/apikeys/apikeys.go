package apikeys

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LunarLabsLLC/Ark/backend/internal/access"
	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/paging"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/token"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/validate"
	"github.com/LunarLabsLLC/Ark/backend/internal/tenancy"
)

const (
	tokenPrefix = "ark_"
	longestLife = 366 * 24 * time.Hour
	maxPerOwner = 20
)

type Key struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Prefix     string     `json:"prefix"`
	Scopes     authz.Set  `json:"scopes"`
	ProjectID  *string    `json:"project_id"`
	Owner      Owner      `json:"owner"`
	CreatedBy  string     `json:"created_by"`
	CreatedAt  time.Time  `json:"created_at"`
	ExpiresAt  time.Time  `json:"expires_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
	RevokedAt  *time.Time `json:"revoked_at"`
}

type Owner struct {
	Type string `json:"type"`
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Service struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

var ErrInvalid = errors.New("the API key is unknown, ended or revoked")

func split(full string) (prefix string, ok bool) {
	rest, found := strings.CutPrefix(full, tokenPrefix)
	id, end, complete := strings.Cut(rest, "_")
	return tokenPrefix + id, found && complete && id != "" && end != ""
}

func (s *Service) Authenticate(ctx context.Context, held secret.Secret) (authz.Principal, error) {
	full := held.Reveal()
	prefix, ok := split(full)
	if !ok {
		return authz.Principal{}, ErrInvalid
	}
	var p authz.Principal
	var key authz.APIKey
	var hash []byte
	var stale bool
	err := s.pool.QueryRow(ctx, `
		SELECT k.id::text, k.organization_id::text, coalesce(k.project_id::text, ''), k.scopes, k.secret_hash,
			coalesce(u.id::text, ''), coalesce(u.name, ''), coalesce(sa.id::text, ''), coalesce(sa.name, ''),
			k.last_used_at IS NULL OR k.last_used_at < now() - interval '1 minute'
		FROM `+source+` WHERE k.prefix = $1 AND k.revoked_at IS NULL AND k.expires_at > now() AND sa.disabled_at IS NULL`, prefix).
		Scan(&key.ID, &key.OrgID, &key.ProjectID, &key.Scopes, &hash, &p.UserID, &p.UserName, &p.ServiceAccountID, &p.ServiceAccountName, &stale)
	if errors.Is(err, pgx.ErrNoRows) {
		return authz.Principal{}, ErrInvalid
	}
	if err != nil {
		return authz.Principal{}, fault.Wrap("read the API key", err)
	}
	if subtle.ConstantTimeCompare(hash, token.Hash(full)) != 1 {
		return authz.Principal{}, ErrInvalid
	}
	if stale {
		if _, err := s.pool.Exec(ctx, `UPDATE api_keys SET last_used_at = now() WHERE id = $1`, key.ID); err != nil {
			return authz.Principal{}, fault.Wrap("touch the API key", err)
		}
	}
	p.APIKey = &key
	return p, nil
}

const source = `api_keys k LEFT JOIN users u ON u.id = k.user_id LEFT JOIN service_accounts sa ON sa.id = k.service_account_id`

const selectKeys = `
	SELECT k.id::text, k.name, k.prefix, k.scopes, k.project_id::text, CASE WHEN k.user_id IS NULL THEN 'service_account' ELSE 'user' END,
		coalesce(u.id, sa.id)::text, coalesce(u.name, sa.name), c.name, k.created_at, k.expires_at, k.last_used_at, k.revoked_at
	FROM ` + source + ` JOIN users c ON c.id = k.created_by WHERE k.organization_id = $1 `

func scanKey(row pgx.CollectableRow) (Key, error) {
	var k Key
	return k, row.Scan(&k.ID, &k.Name, &k.Prefix, &k.Scopes, &k.ProjectID, &k.Owner.Type, &k.Owner.ID, &k.Owner.Name, &k.CreatedBy, &k.CreatedAt, &k.ExpiresAt, &k.LastUsedAt, &k.RevokedAt)
}

func (s *Service) List(ctx context.Context, grant authz.Grant, page paging.Page) (paging.List[Key], error) {
	at, id, err := page.After()
	if err != nil {
		return paging.List[Key]{}, err
	}
	rows, err := s.pool.Query(ctx, selectKeys+`
		AND ($2::timestamptz IS NULL OR (k.created_at, k.id) < ($2, $3::uuid)) ORDER BY k.created_at DESC, k.id DESC LIMIT $4`,
		grant.OrgID, at, id, page.Limit+1)
	if err != nil {
		return paging.List[Key]{}, fault.Wrap("list API keys", err)
	}
	keys, err := pgx.CollectRows(rows, scanKey)
	if err != nil {
		return paging.List[Key]{}, fault.Wrap("read API keys", err)
	}
	return paging.Cut(keys, page.Limit, func(k Key) paging.TimeCursor { return paging.TimeCursor{At: k.CreatedAt, ID: k.ID} }), nil
}

type NewKey struct {
	Name      string    `json:"name"`
	Scopes    authz.Set `json:"scopes"`
	ProjectID *string   `json:"project_id"`
	ExpiresAt time.Time `json:"expires_at"`
}

func (in *NewKey) check() error {
	var fields validate.Fields
	in.Name = fields.Name("name", in.Name)
	if len(in.Scopes) == 0 || !authz.Scopes.Covers(in.Scopes) {
		fields.Add("scopes", "must have at least one scope and only scopes that a key can have")
	}
	if in.ProjectID != nil && !validate.UUID(*in.ProjectID) {
		fields.Add("project_id", "must be the ID of a project")
	}
	if now := time.Now(); !in.ExpiresAt.After(now) || in.ExpiresAt.After(now.Add(longestLife)) {
		fields.Add("expires_at", "must be in the future and at most 366 days away")
	}
	in.Scopes = authz.Scopes.Intersect(in.Scopes)
	return fields.Err()
}

func (s *Service) Create(ctx context.Context, grant authz.Grant, in NewKey) (Key, secret.Secret, error) {
	return s.create(ctx, grant, authz.APIKeyCreate, in, func(_ pgx.Tx, grant authz.Grant) (string, string, error) {
		return "user_id", grant.UserID, nil
	})
}

func (s *Service) CreateForServiceAccount(ctx context.Context, grant authz.Grant, accountID string, in NewKey) (Key, secret.Secret, error) {
	return s.create(ctx, grant, authz.ServiceAccountManage, in, func(tx pgx.Tx, grant authz.Grant) (string, string, error) {
		account, err := access.ManagedServiceAccount(ctx, tx, grant, accountID)
		return "service_account_id", account.ID, err
	})
}

func (s *Service) create(ctx context.Context, grant authz.Grant, needs authz.Permission, in NewKey, owner func(pgx.Tx, authz.Grant) (string, string, error)) (Key, secret.Secret, error) {
	if err := in.check(); err != nil {
		return Key{}, secret.Secret{}, err
	}
	prefix := tokenPrefix + strings.ToLower(rand.Text()[:12])
	full := prefix + "_" + token.New()
	var key Key
	err := tenancy.Administer(ctx, s.pool, grant, needs, func(tx pgx.Tx, grant authz.Grant) error {
		column, ownerID, err := owner(tx, grant)
		if err != nil {
			return err
		}
		within := grant
		if in.ProjectID != nil {
			var known bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM projects WHERE organization_id = $1 AND id = $2)`, grant.OrgID, *in.ProjectID).Scan(&known); err != nil {
				return fault.Wrap("find the project", err)
			}
			if !known {
				return problem.NotFound("project")
			}
			if within, err = grant.In(ctx, tx, *in.ProjectID); err != nil {
				return err
			}
		}
		if err := within.RequireAll(in.Scopes); err != nil {
			return err
		}
		if err := tenancy.RequireRoom(ctx, tx, maxPerOwner, "working keys of one owner",
			`api_keys WHERE organization_id = $1 AND `+column+` = $2 AND revoked_at IS NULL AND expires_at > now()`, grant.OrgID, ownerID); err != nil {
			return err
		}
		var id string
		if err := tx.QueryRow(ctx, `
			INSERT INTO api_keys (organization_id, project_id, `+column+`, name, prefix, secret_hash, scopes, created_by, expires_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id::text`,
			grant.OrgID, in.ProjectID, ownerID, in.Name, prefix, token.Hash(full), in.Scopes, grant.UserID, in.ExpiresAt).Scan(&id); err != nil {
			return fault.Wrap("create the API key", err)
		}
		if key, err = findKey(ctx, tx, grant.OrgID, id); err != nil {
			return err
		}
		return tenancy.Record(ctx, tx, grant, "api_key.create", "api_key", id, key.Name, map[string]any{
			"scopes": key.Scopes, "expires_at": key.ExpiresAt, "project_id": key.ProjectID, "owner_type": key.Owner.Type, "owner_id": key.Owner.ID,
		})
	})
	if err != nil {
		return Key{}, secret.Secret{}, err
	}
	return key, secret.New(full), nil
}

func findKey(ctx context.Context, tx pgx.Tx, orgID, keyID string) (Key, error) {
	if !validate.UUID(keyID) {
		return Key{}, problem.NotFound("API key")
	}
	rows, err := tx.Query(ctx, selectKeys+`AND k.id = $2`, orgID, keyID)
	return database.One(rows, err, scanKey, "API key")
}

func (s *Service) Revoke(ctx context.Context, grant authz.Grant, keyID string) error {
	return tenancy.Administer(ctx, s.pool, grant, authz.OrgRead, func(tx pgx.Tx, grant authz.Grant) error {
		key, err := findKey(ctx, tx, grant.OrgID, keyID)
		if err != nil {
			return err
		}
		if key.Owner.ID != grant.UserID {
			if err := grant.Require(authz.APIKeyRevoke); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE api_keys SET revoked_at = coalesce(revoked_at, now()) WHERE id = $1`, key.ID); err != nil {
			return fault.Wrap("revoke the API key", err)
		}
		return tenancy.Record(ctx, tx, grant, "api_key.revoke", "api_key", key.ID, key.Name, map[string]any{"owner_type": key.Owner.Type, "owner_id": key.Owner.ID})
	})
}

package storages

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/paging"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/sealing"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/validate"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/credential"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/probe"
)

const maxStorages = 100

type Service struct {
	pool  *pgxpool.Pool
	vault *sealing.Vault
	*probe.Service
}

func New(pool *pgxpool.Pool, vault *sealing.Vault, tests *probe.Service) *Service {
	return &Service{pool: pool, vault: vault, Service: tests}
}

type Storage struct {
	ID          string                `json:"id"`
	Name        string                `json:"name"`
	Provider    string                `json:"provider"`
	Address     string                `json:"address"`
	Bucket      string                `json:"bucket"`
	Prefix      string                `json:"prefix"`
	Region      string                `json:"region"`
	Addressing  string                `json:"addressing"`
	State       string                `json:"state"`
	Abilities   probe.Abilities       `json:"abilities"`
	TestedAt    *time.Time            `json:"tested_at"`
	Reader      credential.Credential `json:"reader"`
	Maintenance credential.Credential `json:"maintenance"`
	LastTest    *probe.Test           `json:"last_test"`
	CreatedBy   string                `json:"created_by"`
	CreatedAt   time.Time             `json:"created_at"`
	RemovedAt   *time.Time            `json:"removed_at"`
}

const inForce = `(SELECT ` + credential.AsJSON + ` FROM storage_credentials c WHERE c.storage_id = s.id AND c.identity = `
const newestInForce = ` ORDER BY c.state = 'current' DESC, c.created_at DESC, c.id DESC LIMIT 1)`

const selectStorages = `
	SELECT s.id::text, s.name, s.provider, s.address, b.bucket, s.prefix, s.settings ->> 'region', s.settings ->> 'addressing',
		CASE
			WHEN s.removed_at IS NOT NULL THEN 'removed'
			WHEN b.conflict_since IS NOT NULL THEN 'stopped'
			WHEN last.state = 'running' THEN 'testing'
			WHEN last.state = 'passed' AND s.abilities_tested_at IS NOT NULL THEN 'tested'
			WHEN last.state = 'failed' THEN 'test_failed'
			WHEN last.state = 'unknown' THEN 'test_unknown'
			ELSE 'not_tested'
		END,
		s.abilities, s.abilities_tested_at, ` + inForce + `'reader'` + newestInForce + `, ` + inForce + `'maintenance'` + newestInForce + `,
		(SELECT ` + probe.AsJSON + ` FROM storage_tests t WHERE t.id = last.id), u.name, s.created_at, s.removed_at
	FROM storages s JOIN bucket_owners b ON b.id = s.bucket_owner_id JOIN users u ON u.id = s.created_by
	LEFT JOIN LATERAL (
		SELECT t.id, t.state FROM storage_tests t WHERE t.storage_id = s.id AND t.address = s.address ORDER BY t.started_at DESC, t.id DESC LIMIT 1
	) last ON true
	WHERE s.organization_id = $1 `

func scan(row pgx.CollectableRow) (Storage, error) {
	var s Storage
	return s, row.Scan(&s.ID, &s.Name, &s.Provider, &s.Address, &s.Bucket, &s.Prefix, &s.Region, &s.Addressing, &s.State, &s.Abilities, &s.TestedAt,
		&s.Reader, &s.Maintenance, &s.LastTest, &s.CreatedBy, &s.CreatedAt, &s.RemovedAt)
}

func (s *Service) List(ctx context.Context, grant authz.Grant, removed bool, page paging.Page) (paging.List[Storage], error) {
	at, id, err := page.After()
	if err != nil {
		return paging.List[Storage]{}, err
	}
	rows, err := s.pool.Query(ctx, selectStorages+`
		AND (s.removed_at IS NOT NULL) = $2 AND ($3::timestamptz IS NULL OR (s.created_at, s.id) > ($3, $4::uuid)) ORDER BY s.created_at, s.id LIMIT $5`,
		grant.OrgID, removed, at, id, page.Limit+1)
	if err != nil {
		return paging.List[Storage]{}, fault.Wrap("list the storages", err)
	}
	found, err := pgx.CollectRows(rows, scan)
	if err != nil {
		return paging.List[Storage]{}, fault.Wrap("read the storages", err)
	}
	return paging.Cut(found, page.Limit, func(s Storage) paging.TimeCursor { return paging.TimeCursor{At: s.CreatedAt, ID: s.ID} }), nil
}

func (s *Service) Find(ctx context.Context, grant authz.Grant, id string) (Storage, error) {
	return find(ctx, s.pool, grant, id)
}

func find(ctx context.Context, db database.Querier, grant authz.Grant, id string) (Storage, error) {
	if !validate.UUID(id) {
		return Storage{}, problem.NotFound("storage")
	}
	rows, err := db.Query(ctx, selectStorages+`AND s.id = $2`, grant.OrgID, id)
	return database.One(rows, err, scan, "storage")
}

func (s *Service) Credentials(ctx context.Context, grant authz.Grant, id string, page paging.Page) (paging.List[credential.Credential], error) {
	if _, err := s.Find(ctx, grant, id); err != nil {
		return paging.List[credential.Credential]{}, err
	}
	return credential.List(ctx, s.pool, id, page)
}

func (s *Service) Tests(ctx context.Context, grant authz.Grant, id string, page paging.Page) (paging.List[probe.Test], error) {
	if _, err := s.Find(ctx, grant, id); err != nil {
		return paging.List[probe.Test]{}, err
	}
	return probe.List(ctx, s.pool, id, page)
}

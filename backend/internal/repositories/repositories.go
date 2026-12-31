package repositories

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LunarLabsLLC/Ark/backend/internal/audit"
	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/jobs/queue"
	"github.com/LunarLabsLLC/Ark/backend/internal/jobs/worker"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/paging"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/sealing"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/token"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/validate"
	"github.com/LunarLabsLLC/Ark/backend/internal/repositories/gate"
	"github.com/LunarLabsLLC/Ark/backend/internal/repositories/kit"
	"github.com/LunarLabsLLC/Ark/backend/internal/runner"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/s3"
	"github.com/LunarLabsLLC/Ark/backend/internal/tenancy"
	"github.com/LunarLabsLLC/Ark/packages/engine"
)

const (
	maxRepositories = 100

	ready     = "ready"
	failed    = "failed"
	cancelled = "cancelled"
	unknown   = "unknown"

	created = "repository.create"
	checked = "repository.check_key_files"
)

type KeyFile struct {
	Name string `json:"name"`
	Role string `json:"role"`
}

type Repository struct {
	ID                string     `json:"id"`
	Name              string     `json:"name"`
	State             string     `json:"state"`
	Problem           *string    `json:"problem"`
	StorageID         string     `json:"storage_id"`
	Storage           string     `json:"storage"`
	Location          string     `json:"location"`
	Engine            string     `json:"engine"`
	FormatVersion     int        `json:"format_version"`
	RepositoryID      *string    `json:"repository_id"`
	Generation        int        `json:"generation"`
	KeyFiles          []KeyFile  `json:"key_files"`
	UnknownKeyFiles   []string   `json:"unknown_key_files"`
	MissingKeyFiles   []string   `json:"missing_key_files"`
	KeyFilesCheckedAt *time.Time `json:"key_files_checked_at"`
	CreatedBy         string     `json:"created_by"`
	CreatedAt         time.Time  `json:"created_at"`
}

const selectRepositories = `
	SELECT r.id::text, r.name, r.state, r.problem, s.id::text, s.name, s.address || '/' || b.bucket || '/' || s.prefix || r.name || '/', r.engine, r.format_version,
		r.engine_id, k.generation,
		(SELECT coalesce(jsonb_agg(jsonb_build_object('name', f.key_file, 'role', f.role) ORDER BY f.role), '[]') FROM repository_keys f WHERE f.repository_id = r.id),
		r.unknown_key_files, r.missing_key_files, r.key_files_checked_at, u.name, r.created_at
	FROM repositories r JOIN storages s ON s.id = r.storage_id JOIN bucket_owners b ON b.id = s.bucket_owner_id
	JOIN recovery_kits k ON k.id = r.recovery_kit_id JOIN users u ON u.id = r.created_by
	WHERE r.organization_id = $1 `

type Service struct {
	pool   *pgxpool.Pool
	vault  *sealing.Vault
	client *s3.Client
	kits   *kit.Service
	gate   gate.Gate
	start  func(context.Context, runner.Job) engine.Result
	bell   worker.Bell
	log    *slog.Logger
}

func New(pool *pgxpool.Pool, vault *sealing.Vault, client *s3.Client, kits *kit.Service, gate gate.Gate, start func(context.Context, runner.Job) engine.Result,
	bell worker.Bell, log *slog.Logger) *Service {
	return &Service{pool: pool, vault: vault, client: client, kits: kits, gate: gate, start: start, bell: bell, log: log}
}

func sealedAt(id string) sealing.Place {
	return sealing.Place{Table: "repositories", Column: "sealed_password", Row: id}
}

func (s *Service) List(ctx context.Context, grant authz.Grant, page paging.Page) (paging.List[Repository], error) {
	at, id, err := page.After()
	if err != nil {
		return paging.List[Repository]{}, err
	}
	rows, err := s.pool.Query(ctx, selectRepositories+`
		AND ($2::timestamptz IS NULL OR (r.created_at, r.id) > ($2, $3::uuid)) ORDER BY r.created_at, r.id LIMIT $4`, grant.OrgID, at, id, page.Limit+1)
	if err != nil {
		return paging.List[Repository]{}, fault.Wrap("list the repositories", err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Repository])
	if err != nil {
		return paging.List[Repository]{}, fault.Wrap("read the repositories", err)
	}
	return paging.Cut(found, page.Limit, func(r Repository) paging.TimeCursor { return paging.TimeCursor{At: r.CreatedAt, ID: r.ID} }), nil
}

func (s *Service) Find(ctx context.Context, grant authz.Grant, id string) (Repository, error) {
	return find(ctx, s.pool, grant.OrgID, id)
}

func find(ctx context.Context, db database.Querier, orgID, id string) (Repository, error) {
	if !validate.UUID(id) {
		return Repository{}, problem.NotFound("repository")
	}
	rows, err := db.Query(ctx, selectRepositories+`AND r.id = $2`, orgID, id)
	return database.One(rows, err, pgx.RowToStructByPos[Repository], "repository")
}

type Order struct {
	Name      string `json:"name"`
	StorageID string `json:"storage_id"`
}

func (s *Service) Create(ctx context.Context, grant authz.Grant, in Order) (ordered Repository, err error) {
	var fields validate.Fields
	in.Name = fields.Slug("name", in.Name, 2, 63)
	if !validate.UUID(in.StorageID) {
		fields.Add("storage_id", "must be the ID of a storage")
	}
	if err := fields.Err(); err != nil {
		return Repository{}, err
	}
	err = tenancy.Administer(ctx, s.pool, grant, authz.RepositoryManage, func(tx pgx.Tx, grant authz.Grant) error {
		at, err := placeOf(ctx, tx, grant.OrgID, in.StorageID, in.Name)
		if err != nil {
			return err
		}
		if err := errors.Join(s.gate.Check(at.Provider), at.check()); err != nil {
			return err
		}
		held, err := kit.Find(ctx, tx, grant.OrgID)
		if errors.Is(err, problem.NotFound("")) || err == nil && held.AcceptedAt == nil {
			return problem.Conflict("kit_not_accepted", "A repository needs a recovery kit that its custodian has accepted.")
		}
		if err != nil {
			return err
		}
		if err := tenancy.RequireRoom(ctx, tx, maxRepositories, "repositories in an organization", `repositories WHERE organization_id = $1 AND state <> 'cancelled'`, grant.OrgID); err != nil {
			return err
		}
		id := uuid.NewString()
		_, err = tx.Exec(ctx, `
			INSERT INTO repositories (id, organization_id, storage_id, recovery_kit_id, name, engine, sealed_password, created_by) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
			id, grant.OrgID, in.StorageID, held.ID, in.Name, "restic "+engine.Version, s.vault.Seal(sealedAt(id), secret.New(token.New())), grant.UserID)
		if constraint, _ := database.UniqueViolation(err); constraint == "repositories_place_key" {
			return problem.Conflict("place_taken", "This name is taken in this storage, also when its creation failed. Choose another one.")
		}
		if err != nil {
			return fault.Wrap("reserve the place of the repository", err)
		}
		if ordered, err = find(ctx, tx, grant.OrgID, id); err != nil {
			return err
		}
		return s.order(ctx, tx, grant, queue.CreateRepository, created, at.owner, ordered)
	})
	if err != nil {
		return Repository{}, err
	}
	s.bell.Ring()
	return ordered, nil
}

func (s *Service) order(ctx context.Context, tx pgx.Tx, grant authz.Grant, kind, action, place string, about Repository) error {
	intent, err := audit.Intend(ctx, tx, audit.Entry{
		Action: action, OrgID: grant.OrgID, Target: audit.Target{Type: "repository", ID: &about.ID, Name: about.Name},
		Details: map[string]any{"storage": about.StorageID, "location": about.Location, "generation": about.Generation},
	})
	if err != nil {
		return err
	}
	return queue.Add(ctx, tx, queue.Order{Kind: kind, Priority: queue.ForChecks, OrgID: grant.OrgID, Place: place, RepositoryID: &about.ID, IntentID: intent})
}

func (s *Service) CheckKeyFiles(ctx context.Context, grant authz.Grant, id string) (about Repository, err error) {
	err = tenancy.Administer(ctx, s.pool, grant, authz.RepositoryManage, func(tx pgx.Tx, grant authz.Grant) error {
		if about, err = find(ctx, tx, grant.OrgID, id); err != nil {
			return err
		}
		if about.State != ready {
			return problem.Conflict("repository_not_ready", "Only a repository that is ready has key files to compare.")
		}
		at, err := placeOf(ctx, tx, grant.OrgID, about.StorageID, about.Name)
		if err != nil {
			return err
		}
		err = s.order(ctx, tx, grant, queue.CheckKeyFiles, checked, at.owner, about)
		if constraint, _ := database.UniqueViolation(err); constraint == "jobs_one_check" {
			return problem.Conflict("check_running", "A check of these key files is waiting or running.")
		}
		return err
	})
	if err != nil {
		return Repository{}, err
	}
	s.bell.Ring()
	return about, nil
}

package probe

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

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
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/reqctx"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/sealing"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/validate"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/credential"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/s3"
	"github.com/LunarLabsLLC/Ark/backend/internal/tenancy"
)

const (
	mostRunning    = 20
	mostInAnHour   = 10
	longestTest    = 2 * time.Minute
	longestRequest = 10 * time.Second
	longestEnding  = 10 * time.Second
	betweenReports = 5 * time.Second

	passed  = "passed"
	failed  = "failed"
	stopped = "stopped"
	unknown = "unknown"

	ordered = "storage.test"
	ended   = "storage.test_result"
)

type Step struct {
	Name    string  `json:"step"`
	Outcome *string `json:"outcome"`
}

type Left struct {
	Kind string  `json:"kind"`
	ID   *string `json:"id"`
}

type Abilities struct {
	Versioning *bool `json:"versioning"`
	Multipart  *bool `json:"multipart"`
	ObjectLock *bool `json:"object_lock"`
	Expiration *bool `json:"expiration"`
}

type Test struct {
	ID        string     `json:"id"`
	State     string     `json:"state"`
	Problem   *string    `json:"problem"`
	Address   string     `json:"address"`
	Object    string     `json:"object"`
	Steps     []Step     `json:"steps"`
	Left      []Left     `json:"left"`
	Abilities Abilities  `json:"abilities"`
	StartedBy string     `json:"started_by"`
	StartedAt time.Time  `json:"started_at"`
	EndedAt   *time.Time `json:"ended_at"`
}

const AsJSON = `jsonb_build_object('id', t.id, 'state', t.state, 'problem', t.problem, 'address', t.address, 'object', t.object, 'steps', t.steps, 'left', t.remains,
	'abilities', t.abilities, 'started_by', (SELECT u.name FROM users u WHERE u.id = t.started_by), 'started_at', t.started_at, 'ended_at', t.ended_at)`

type Service struct {
	pool   *pgxpool.Pool
	vault  *sealing.Vault
	client *s3.Client
	bell   worker.Bell
	log    *slog.Logger
}

func New(pool *pgxpool.Pool, vault *sealing.Vault, client *s3.Client, bell worker.Bell, log *slog.Logger) *Service {
	return &Service{pool: pool, vault: vault, client: client, bell: bell, log: log}
}

type order struct {
	name    string
	place   string
	address string
	object  string
	keys    map[string]string
}

func List(ctx context.Context, db database.Querier, storageID string, page paging.Page) (paging.List[Test], error) {
	at, id, err := page.After()
	if err != nil {
		return paging.List[Test]{}, err
	}
	rows, err := db.Query(ctx, `
		SELECT `+AsJSON+` FROM storage_tests t WHERE t.storage_id = $1 AND ($2::timestamptz IS NULL OR (t.started_at, t.id) < ($2, $3::uuid))
		ORDER BY t.started_at DESC, t.id DESC LIMIT $4`, storageID, at, id, page.Limit+1)
	if err != nil {
		return paging.List[Test]{}, fault.Wrap("list the tests of a storage", err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowTo[Test])
	if err != nil {
		return paging.List[Test]{}, fault.Wrap("read the tests of a storage", err)
	}
	return paging.Cut(found, page.Limit, func(t Test) paging.TimeCursor { return paging.TimeCursor{At: t.StartedAt, ID: t.ID} }), nil
}

func Idle(ctx context.Context, tx pgx.Tx, storageID string) error {
	var busy bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM storage_tests WHERE storage_id = $1 AND state = 'running')`, storageID).Scan(&busy); err != nil {
		return fault.Wrap("look for a running test", err)
	}
	if busy {
		return problem.Conflict("test_running", "A test of this storage is running. Wait until it has ended.")
	}
	return nil
}

func (s *Service) Order(ctx context.Context, grant authz.Grant, storageID string) (test Test, err error) {
	if !validate.UUID(storageID) {
		return Test{}, problem.NotFound("storage")
	}
	err = tenancy.Administer(ctx, s.pool, grant, authz.RepositoryManage, func(tx pgx.Tx, grant authz.Grant) error {
		wanted, err := find(ctx, tx, grant.OrgID, storageID)
		if err != nil {
			return err
		}
		if err := Idle(ctx, tx, storageID); err != nil {
			return err
		}
		if err := requireRoom(ctx, tx, grant.OrgID); err != nil {
			return err
		}
		info := reqctx.From(ctx)
		rows, err := tx.Query(ctx, `
			INSERT INTO storage_tests AS t (organization_id, storage_id, reader_id, maintenance_id, address, object, started_by, request_id, ip)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING `+AsJSON, grant.OrgID, storageID, wanted.keys[credential.Reader], wanted.keys[credential.Maintenance],
			wanted.address, wanted.object, grant.UserID, info.RequestID, info.IP())
		if test, err = database.One(rows, err, pgx.RowTo[Test], "test"); err != nil {
			return err
		}
		intent, err := audit.Intend(ctx, tx, audit.Entry{
			Action: ordered, OrgID: grant.OrgID, Target: audit.Target{Type: "storage", ID: &storageID, Name: wanted.name},
			Details: map[string]any{"test": test.ID, "object": test.Object},
		})
		if err != nil {
			return err
		}
		return queue.Add(ctx, tx, queue.Order{
			Kind: queue.StorageTest, Priority: queue.ForChecks, OrgID: grant.OrgID, Place: wanted.place, TestID: &test.ID, IntentID: intent,
		})
	})
	if err != nil {
		return Test{}, err
	}
	s.bell.Ring()
	return test, nil
}

func find(ctx context.Context, tx pgx.Tx, orgID, storageID string) (o order, err error) {
	var prefix string
	var removed, conflict bool
	err = tx.QueryRow(ctx, `
		SELECT s.name, s.address, b.id::text, s.prefix, s.removed_at IS NOT NULL, b.conflict_since IS NOT NULL
		FROM storages s JOIN bucket_owners b ON b.id = s.bucket_owner_id WHERE s.id = $1 AND s.organization_id = $2`, storageID, orgID).
		Scan(&o.name, &o.address, &o.place, &prefix, &removed, &conflict)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return o, problem.NotFound("storage")
	case err != nil:
		return o, fault.Wrap("read the storage", err)
	case removed:
		return o, Removed()
	case conflict:
		return o, Stopped()
	}
	o.object = prefix + "ark-test-" + strings.ToLower(rand.Text()) + "/object"
	rows, err := tx.Query(ctx, `
		SELECT DISTINCT ON (identity) identity, id::text, coalesce(expires_at <= clock_timestamp(), false) FROM storage_credentials
		WHERE storage_id = $1 AND state IN ('untested', 'current') ORDER BY identity, state DESC`, storageID)
	if err != nil {
		return o, fault.Wrap("choose the credentials to test", err)
	}
	o.keys = map[string]string{}
	var identity, id string
	var over, anyOver bool
	if _, err := pgx.ForEachRow(rows, []any{&identity, &id, &over}, func() error {
		o.keys[identity], anyOver = id, anyOver || over
		return nil
	}); err != nil {
		return o, fault.Wrap("choose the credentials to test", err)
	}
	if len(o.keys) < 2 {
		return o, problem.Conflict("credential_missing", "The last test refused a credential of this storage. Enter a new one first.")
	}
	if anyOver {
		return o, problem.Conflict("credential_ended", "A credential of this storage has ended. Enter a new one first.")
	}
	return o, nil
}

func Removed() error {
	return problem.Conflict("storage_removed", "This storage was removed.")
}

func Stopped() error {
	return problem.Conflict("storage_stopped", "Ark has stopped every request to this bucket until the operator decides.")
}

func requireRoom(ctx context.Context, tx pgx.Tx, orgID string) error {
	var now, inAnHour int
	var free time.Duration
	if err := tx.QueryRow(ctx, `
		SELECT (SELECT count(*) FROM storage_tests WHERE state = 'running'), count(*), coalesce(min(started_at) + interval '1 hour' - now(), interval '0')
		FROM (SELECT started_at FROM storage_tests WHERE organization_id = $1 AND started_at > now() - interval '1 hour' ORDER BY started_at DESC LIMIT $2) latest`,
		orgID, mostInAnHour).Scan(&now, &inAnHour, &free); err != nil {
		return fault.Wrap("count the storage tests", err)
	}
	if now >= mostRunning {
		free = time.Minute
	} else if inAnHour < mostInAnHour {
		return nil
	}
	return &problem.Error{Status: http.StatusTooManyRequests, Code: "too_many_storage_tests", Detail: "Too many storage tests. Retry-After says when the next one can run.", Wait: free}
}

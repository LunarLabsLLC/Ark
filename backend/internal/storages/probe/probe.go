package probe

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LunarLabsLLC/Ark/backend/internal/audit"
	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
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
	AtOnce    = 2
	LostAfter = 30 * time.Minute

	mostRunning    = 20
	mostInAnHour   = 10
	longestTest    = 2 * time.Minute
	longestRequest = 10 * time.Second
	longestEnding  = 10 * time.Second

	passed  = "passed"
	failed  = "failed"
	stopped = "stopped"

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
	log    *slog.Logger
	orders chan order
}

func New(pool *pgxpool.Pool, vault *sealing.Vault, client *s3.Client, log *slog.Logger) *Service {
	return &Service{pool: pool, vault: vault, client: client, log: log, orders: make(chan order, 2*mostRunning)}
}

type order struct {
	id        string
	storageID string
	name      string
	provider  string
	place     s3.Place
	object    string
	keys      map[string]string
	grant     authz.Grant
	principal authz.Principal
	info      reqctx.Info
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
	placed := order{storageID: storageID, info: reqctx.From(ctx)}
	placed.principal, _ = authz.PrincipalFrom(ctx)
	err = tenancy.Administer(ctx, s.pool, grant, authz.RepositoryManage, func(tx pgx.Tx, grant authz.Grant) error {
		placed.grant = grant
		if err := placed.find(ctx, tx); err != nil {
			return err
		}
		if err := Idle(ctx, tx, storageID); err != nil {
			return err
		}
		if err := requireRoom(ctx, tx, grant.OrgID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO storage_tests (organization_id, storage_id, reader_id, maintenance_id, address, object, started_by, request_id, ip)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id::text`, grant.OrgID, storageID, placed.keys[credential.Reader], placed.keys[credential.Maintenance],
			placed.place.Address, placed.object, grant.UserID, placed.info.RequestID, placed.info.IP()).Scan(&placed.id); err != nil {
			return fault.Wrap("order the test", err)
		}
		rows, err := tx.Query(ctx, `SELECT `+AsJSON+` FROM storage_tests t WHERE t.id = $1`, placed.id)
		if test, err = database.One(rows, err, pgx.RowTo[Test], "test"); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{
			Action: ordered, Outcome: audit.Intent, OrgID: grant.OrgID, Target: audit.Target{Type: "storage", ID: &storageID, Name: placed.name},
			Details: map[string]any{"test": placed.id, "object": placed.object},
		})
	})
	if err != nil {
		return Test{}, err
	}
	select {
	case s.orders <- placed:
	default:
		s.log.ErrorContext(ctx, "a storage test found no place to wait and will end as unknown", "test", placed.id)
	}
	return test, nil
}

func (o *order) find(ctx context.Context, tx pgx.Tx) error {
	var prefix string
	var removed, conflict bool
	err := tx.QueryRow(ctx, `
		SELECT s.name, s.provider, s.address, b.bucket, s.prefix, s.settings ->> 'region', s.settings ->> 'addressing', s.removed_at IS NOT NULL, b.conflict_since IS NOT NULL
		FROM storages s JOIN bucket_owners b ON b.id = s.bucket_owner_id WHERE s.id = $1 AND s.organization_id = $2`, o.storageID, o.grant.OrgID).
		Scan(&o.name, &o.provider, &o.place.Address, &o.place.Bucket, &prefix, &o.place.Region, &o.place.Addressing, &removed, &conflict)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return problem.NotFound("storage")
	case err != nil:
		return fault.Wrap("read the storage", err)
	case removed:
		return Removed()
	case conflict:
		return Stopped()
	}
	o.object = prefix + "ark-test-" + strings.ToLower(rand.Text()) + "/object"
	rows, err := tx.Query(ctx, `
		SELECT DISTINCT ON (identity) identity, id::text, coalesce(expires_at <= clock_timestamp(), false) FROM storage_credentials
		WHERE storage_id = $1 AND state IN ('untested', 'current') ORDER BY identity, state DESC`, o.storageID)
	if err != nil {
		return fault.Wrap("choose the credentials to test", err)
	}
	o.keys = map[string]string{}
	var identity, id string
	var over, anyOver bool
	if _, err := pgx.ForEachRow(rows, []any{&identity, &id, &over}, func() error {
		o.keys[identity], anyOver = id, anyOver || over
		return nil
	}); err != nil {
		return fault.Wrap("choose the credentials to test", err)
	}
	if len(o.keys) < 2 {
		return problem.Conflict("credential_missing", "The last test refused a credential of this storage. Enter a new one first.")
	}
	if anyOver {
		return problem.Conflict("credential_ended", "A credential of this storage has ended. Enter a new one first.")
	}
	return nil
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

func (s *Service) Work(ctx context.Context) {
	for {
		select {
		case next := <-s.orders:
			s.run(ctx, next)
			continue
		default:
		}
		select {
		case next := <-s.orders:
			s.run(ctx, next)
		case <-ctx.Done():
			return
		}
	}
}

func (s *Service) EndLost(ctx context.Context, after time.Duration) error {
	return database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			UPDATE storage_tests t SET state = 'unknown', ended_at = clock_timestamp() FROM storages s
			WHERE s.id = t.storage_id AND t.state = 'running' AND t.started_at <= clock_timestamp() - $1::interval
			RETURNING t.organization_id::text, s.id::text, s.name, t.request_id, t.ip, `+AsJSON, after)
		if err != nil {
			return fault.Wrap("end the lost storage tests", err)
		}
		type lost struct {
			orgID, storageID, name, requestID string
			ip                                *netip.Addr
			test                              Test
		}
		found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (l lost, err error) {
			return l, row.Scan(&l.orgID, &l.storageID, &l.name, &l.requestID, &l.ip, &l.test)
		})
		if err != nil {
			return fault.Wrap("read the lost storage tests", err)
		}
		for _, l := range found {
			began := reqctx.Info{RequestID: l.requestID}
			if l.ip != nil {
				began.ClientIP = *l.ip
			}
			if err := audit.Record(authz.WithPrincipal(reqctx.With(ctx, began), authz.Principal{}), tx, audit.Entry{
				Action: ended, Outcome: audit.Unknown, OrgID: l.orgID, Target: audit.Target{Type: "storage", ID: &l.storageID, Name: l.name}, Details: l.test.details(),
			}); err != nil {
				return err
			}
		}
		return nil
	})
}

func (t Test) details() map[string]any {
	return map[string]any{"test": t.ID, "state": t.State, "problem": t.Problem, "object": t.Object, "left": t.Left}
}

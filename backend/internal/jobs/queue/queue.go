package queue

import (
	"context"
	"net/netip"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LunarLabsLLC/Ark/backend/internal/audit"
	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/reqctx"
)

const (
	StorageTest      = "storage_test"
	CreateRepository = "create_repository"
	CheckKeyFiles    = "check_key_files"

	ForRestores = 100
	ForChecks   = 10

	Lease       = 2 * time.Minute
	LongestWait = 30 * time.Minute

	AtOnceForOrganization = 2
)

type Program interface {
	Needs() authz.Permission
	Run(ctx context.Context, attempt *Attempt)
	End(ctx context.Context, tx pgx.Tx, job Job, ending Ending) error
	Left(ctx context.Context, tx pgx.Tx, job Job) (any, error)
}

type Programs map[string]Program

type Ending struct {
	State   string
	Refused string
}

type Queue struct {
	pool     *pgxpool.Pool
	programs Programs
}

func New(pool *pgxpool.Pool, programs Programs) *Queue {
	return &Queue{pool: pool, programs: programs}
}

type Order struct {
	Kind         string
	Priority     int
	OrgID        string
	Place        string
	TestID       *string
	RepositoryID *string
	IntentID     string
}

func Add(ctx context.Context, tx pgx.Tx, o Order) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO jobs (kind, priority, organization_id, place, storage_test_id, repository_id, intent_id, not_after) VALUES ($1, $2, $3, $4, $5, $6, $7, now() + $8::interval)`,
		o.Kind, o.Priority, o.OrgID, o.Place, o.TestID, o.RepositoryID, o.IntentID, LongestWait)
	return fault.Wrap("put the job into the queue", err)
}

type Job struct {
	ID        string
	Kind      string
	OrgID     string
	Place     string
	About     string
	Target    audit.Target
	OrderedBy authz.Principal
	Request   reqctx.Info
}

const columns = `j.id::text, j.kind, j.organization_id::text, j.place, coalesce(j.storage_test_id, j.repository_id)::text, e.target_type, e.target_id::text, e.target_name,
	coalesce(e.actor_id::text, ''), e.actor_name, coalesce(e.session_id::text, ''), e.request_id, e.ip`

const itsIntent = `e.id = j.intent_id AND e.organization_id = j.organization_id AND e.result = 'intent'`

func (j *Job) read(row pgx.CollectableRow, more ...any) error {
	var ip *netip.Addr
	err := row.Scan(append([]any{
		&j.ID, &j.Kind, &j.OrgID, &j.Place, &j.About, &j.Target.Type, &j.Target.ID, &j.Target.Name,
		&j.OrderedBy.UserID, &j.OrderedBy.UserName, &j.OrderedBy.SessionID, &j.Request.RequestID, &ip,
	}, more...)...)
	j.OrderedBy.NeedsRecentSignIn = true
	if ip != nil {
		j.Request.ClientIP = *ip
	}
	return err
}

func scan(row pgx.CollectableRow) (j Job, err error) { return j, j.read(row) }

func (j Job) by(ctx context.Context, principal authz.Principal) context.Context {
	return authz.WithPrincipal(reqctx.With(ctx, j.Request), principal)
}

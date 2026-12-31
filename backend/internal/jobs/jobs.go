package jobs

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LunarLabsLLC/Ark/backend/internal/audit"
	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/paging"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/validate"
)

type Attempt struct {
	StartedAt  time.Time  `json:"started_at"`
	LeaseUntil time.Time  `json:"lease_until"`
	FinishedAt *time.Time `json:"finished_at"`
	Outcome    *string    `json:"outcome"`
}

type LateResult struct {
	Outcome    string    `json:"outcome"`
	ReceivedAt time.Time `json:"received_at"`
}

type Job struct {
	ID            string       `json:"id"`
	Kind          string       `json:"kind"`
	State         string       `json:"state"`
	Target        audit.Target `json:"target"`
	TestID        *string      `json:"test_id"`
	RepositoryID  *string      `json:"repository_id"`
	OrderedBy     string       `json:"ordered_by"`
	CreatedAt     time.Time    `json:"created_at"`
	NotAfter      time.Time    `json:"not_after"`
	FinishedAt    *time.Time   `json:"finished_at"`
	Attempt       *Attempt     `json:"attempt"`
	PlaceReserved bool         `json:"place_reserved"`
	LateResult    *LateResult  `json:"late_result"`
}

const selectJobs = `
	SELECT j.id::text, j.kind, j.state, e.target_type, e.target_id::text, e.target_name, j.storage_test_id::text, j.repository_id::text, e.actor_name, j.created_at, j.not_after, j.finished_at,
		CASE WHEN a.id IS NOT NULL THEN jsonb_build_object('started_at', a.started_at, 'lease_until', a.lease_until, 'finished_at', a.finished_at, 'outcome', a.outcome) END,
		EXISTS (SELECT 1 FROM reservations r WHERE r.attempt_id = a.id AND r.released_at IS NULL),
		CASE WHEN l.attempt_id IS NOT NULL THEN jsonb_build_object('outcome', l.outcome, 'received_at', l.received_at) END
	FROM jobs j JOIN audit_events e ON e.id = j.intent_id LEFT JOIN job_attempts a ON a.job_id = j.id LEFT JOIN late_results l ON l.attempt_id = a.id
	WHERE j.organization_id = $1 `

func scan(row pgx.CollectableRow) (Job, error) {
	var j Job
	return j, row.Scan(&j.ID, &j.Kind, &j.State, &j.Target.Type, &j.Target.ID, &j.Target.Name, &j.TestID, &j.RepositoryID, &j.OrderedBy, &j.CreatedAt, &j.NotAfter, &j.FinishedAt,
		&j.Attempt, &j.PlaceReserved, &j.LateResult)
}

func List(ctx context.Context, pool *pgxpool.Pool, grant authz.Grant, onlyOpen bool, page paging.Page) (paging.List[Job], error) {
	at, id, err := page.After()
	if err != nil {
		return paging.List[Job]{}, err
	}
	rows, err := pool.Query(ctx, selectJobs+`
		AND (NOT $2 OR j.finished_at IS NULL) AND ($3::timestamptz IS NULL OR (j.created_at, j.id) < ($3, $4::uuid)) ORDER BY j.created_at DESC, j.id DESC LIMIT $5`,
		grant.OrgID, onlyOpen, at, id, page.Limit+1)
	if err != nil {
		return paging.List[Job]{}, fault.Wrap("list the jobs", err)
	}
	found, err := pgx.CollectRows(rows, scan)
	if err != nil {
		return paging.List[Job]{}, fault.Wrap("read the jobs", err)
	}
	return paging.Cut(found, page.Limit, func(j Job) paging.TimeCursor { return paging.TimeCursor{At: j.CreatedAt, ID: j.ID} }), nil
}

func Find(ctx context.Context, pool *pgxpool.Pool, grant authz.Grant, id string) (Job, error) {
	if !validate.UUID(id) {
		return Job{}, problem.NotFound("job")
	}
	rows, err := pool.Query(ctx, selectJobs+`AND j.id = $2`, grant.OrgID, id)
	return database.One(rows, err, scan, "job")
}

package queue

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/tenancy"
)

var ErrGone = fault.New("another server has recorded this one as ended, so it takes no more jobs; give each ark-server a data directory of its own, on a file system with locks")

const free = `(SELECT count(*) FROM jobs o WHERE o.organization_id = j.organization_id AND o.state = 'running') < $1
	AND NOT EXISTS (SELECT 1 FROM reservations r WHERE r.place = j.place AND r.released_at IS NULL)`

func (q *Queue) Take(ctx context.Context, workerID string, leastPriority int) (attempt *Attempt, err error) {
	id := uuid.NewString()
	for refused := true; refused && err == nil; {
		err = database.InTx(ctx, q.pool, func(tx pgx.Tx) (err error) {
			attempt, refused, err = q.take(ctx, tx, id, workerID, leastPriority)
			return err
		})
	}
	return attempt, err
}

func (q *Queue) take(ctx context.Context, tx pgx.Tx, id, workerID string, leastPriority int) (attempt *Attempt, refused bool, err error) {
	job, found, err := next(ctx, tx, leastPriority)
	if err != nil || !found {
		return nil, false, err
	}
	var here bool
	err = tx.QueryRow(ctx, `SELECT true FROM workers WHERE id = $1 AND gone_at IS NULL FOR SHARE`, workerID).Scan(&here)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, ErrGone
	}
	if err != nil {
		return nil, false, fault.Wrap("look for the worker", err)
	}
	if err := tenancy.LockOrganization(ctx, tx, job.OrgID); err != nil {
		return nil, false, err
	}
	if err := tx.QueryRow(ctx, `SELECT `+free+` FROM jobs j WHERE j.id = $2`, AtOnceForOrganization, job.ID).Scan(&found); err != nil {
		return nil, false, fault.Wrap("look for room for the job", err)
	}
	if !found {
		return nil, false, nil
	}
	ctx = job.by(ctx, job.OrderedBy)
	err = job.OrderedBy.WhileSignedIn(ctx, tx, func() error {
		_, err := authz.Authorize(ctx, tx, job.OrderedBy, authz.Target{Org: job.OrgID}, q.programs[job.Kind].Needs())
		return err
	})
	if refusal, known := errors.AsType[*problem.Error](err); known {
		if _, err := tx.Exec(ctx, `UPDATE jobs SET state = 'cancelled', finished_at = clock_timestamp() WHERE id = $1`, job.ID); err != nil {
			return nil, false, fault.Wrap("refuse the job", err)
		}
		return nil, true, q.programs[job.Kind].End(ctx, tx, job, Ending{State: "cancelled", Refused: refusal.Code})
	}
	if err != nil {
		return nil, false, err
	}
	attempt = &Attempt{Job: job, id: id}
	return attempt, false, attempt.begin(ctx, tx, workerID)
}

func next(ctx context.Context, tx pgx.Tx, leastPriority int) (job Job, found bool, err error) {
	rows, err := tx.Query(ctx, `
		SELECT `+columns+` FROM jobs j JOIN audit_events e ON `+itsIntent+`
		WHERE j.state = 'queued' AND j.priority >= $2 AND j.not_after > clock_timestamp() AND `+free+`
		ORDER BY j.priority DESC, j.created_at, j.id LIMIT 1 FOR UPDATE OF j SKIP LOCKED`, AtOnceForOrganization, leastPriority)
	if err == nil {
		job, err = pgx.CollectExactlyOneRow(rows, scan)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return Job{}, false, nil
	}
	return job, err == nil, fault.Wrap("choose the next job", err)
}

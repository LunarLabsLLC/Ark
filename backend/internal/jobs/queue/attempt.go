package queue

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
)

type Attempt struct {
	Job
	id string
}

const held = `id = $1 AND outcome IS NULL AND lease_until > clock_timestamp()`

var errLost = fault.New("the lease of the job has ended")

func (a *Attempt) Context(ctx context.Context) context.Context {
	return a.by(ctx, a.OrderedBy)
}

func (a *Attempt) begin(ctx context.Context, tx pgx.Tx, workerID string) error {
	if _, err := tx.Exec(ctx, `UPDATE jobs SET state = 'running' WHERE id = $1`, a.ID); err != nil {
		return fault.Wrap("start the job", err)
	}
	return fault.Wrap("start the attempt", tx.QueryRow(ctx, `
		WITH attempt AS (
			INSERT INTO job_attempts (job_id, organization_id, worker_id, lease_until) VALUES ($1, $2, $3, clock_timestamp() + $4::interval) RETURNING id, organization_id
		)
		INSERT INTO reservations (organization_id, place, mode, attempt_id) SELECT organization_id, $5, 'exclusive', id FROM attempt RETURNING attempt_id::text`,
		a.ID, a.OrgID, workerID, Lease, a.Place).Scan(&a.id))
}

func (a *Attempt) Renew(ctx context.Context, tx pgx.Tx) error {
	renewed, err := tx.Exec(ctx, `UPDATE job_attempts SET lease_until = clock_timestamp() + $2::interval WHERE `+held, a.id, Lease)
	if err != nil {
		return fault.Wrap("renew the lease of the job", err)
	}
	if renewed.RowsAffected() == 0 {
		return errLost
	}
	return nil
}

func (a *Attempt) Held(ctx context.Context, tx pgx.Tx) error {
	var still bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM job_attempts WHERE `+held+`)`, a.id).Scan(&still); err != nil {
		return fault.Wrap("read the lease of the job", err)
	}
	if !still {
		return errLost
	}
	return nil
}

func (a *Attempt) Finish(ctx context.Context, tx pgx.Tx, outcome string, realState any) (late bool, err error) {
	ended, err := tx.Exec(ctx, `UPDATE job_attempts SET outcome = $2, finished_at = clock_timestamp() WHERE `+held, a.id, outcome)
	if err != nil {
		return false, fault.Wrap("end the attempt", err)
	}
	late = ended.RowsAffected() == 0
	if late {
		_, err = tx.Exec(ctx, `INSERT INTO late_results (attempt_id, outcome, fields) VALUES ($1, $2, $3) ON CONFLICT (attempt_id) DO NOTHING`, a.id, outcome, realState)
	} else {
		_, err = tx.Exec(ctx, `UPDATE jobs SET state = $2, finished_at = clock_timestamp() WHERE id = $1`, a.ID, outcome)
	}
	if err != nil {
		return late, fault.Wrap("store the result of the job", err)
	}
	return late, release(ctx, tx, a.id, "reported", realState)
}

func release(ctx context.Context, tx pgx.Tx, attemptID, stoppedHow string, realState any) error {
	_, err := tx.Exec(ctx, `
		UPDATE reservations SET stopped_how = $2, reconciled_at = clock_timestamp(), real_state = $3, released_at = clock_timestamp()
		WHERE attempt_id = $1 AND released_at IS NULL`, attemptID, stoppedHow, realState)
	return fault.Wrap("give the place back", err)
}

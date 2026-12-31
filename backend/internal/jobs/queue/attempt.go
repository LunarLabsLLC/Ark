package queue

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/tenancy"
)

type Attempt struct {
	Job
	id string
}

type Receipt int

const (
	InTime Receipt = iota
	Late
	Repeated
)

const held = `id = $1 AND outcome IS NULL AND lease_until > clock_timestamp()`

var errLost = fault.New("the lease of the job has ended")

func (a *Attempt) Context(ctx context.Context) context.Context {
	return a.by(ctx, a.OrderedBy)
}

func (a *Attempt) begin(ctx context.Context, tx pgx.Tx, workerID string) error {
	if _, err := tx.Exec(ctx, `UPDATE jobs SET state = 'running' WHERE id = $1`, a.ID); err != nil {
		return fault.Wrap("start the job", err)
	}
	_, err := tx.Exec(ctx, `
		WITH attempt AS (
			INSERT INTO job_attempts (id, job_id, organization_id, worker_id, lease_until) VALUES ($1, $2, $3, $4, clock_timestamp() + $5::interval) RETURNING id, organization_id
		)
		INSERT INTO reservations (organization_id, place, mode, attempt_id) SELECT organization_id, $6, 'exclusive', id FROM attempt`,
		a.id, a.ID, a.OrgID, workerID, Lease, a.Place)
	return fault.Wrap("start the attempt", err)
}

func (q *Queue) Began(ctx context.Context, a *Attempt) (began bool, err error) {
	err = database.InTx(ctx, q.pool, func(tx pgx.Tx) error {
		if err := tenancy.LockOrganization(ctx, tx, a.OrgID); err != nil {
			return err
		}
		return fault.Wrap("look for the attempt", tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM job_attempts WHERE id = $1)`, a.id).Scan(&began))
	})
	return began, err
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

func (a *Attempt) Finish(ctx context.Context, tx pgx.Tx, outcome string, realState any) (Receipt, error) {
	ended, err := tx.Exec(ctx, `UPDATE job_attempts SET outcome = $2, finished_at = clock_timestamp() WHERE `+held, a.id, outcome)
	if err != nil {
		return 0, fault.Wrap("end the attempt", err)
	}
	if ended.RowsAffected() > 0 {
		if _, err := tx.Exec(ctx, `UPDATE jobs SET state = $2, finished_at = clock_timestamp() WHERE id = $1`, a.ID, outcome); err != nil {
			return 0, fault.Wrap("store the result of the job", err)
		}
		return InTime, release(ctx, tx, a.id, "reported", realState)
	}
	kept, err := tx.Exec(ctx, `
		INSERT INTO late_results (attempt_id, outcome, fields) SELECT id, $2, $3 FROM job_attempts WHERE id = $1 AND coalesce(outcome, 'lost') = 'lost'
		ON CONFLICT (attempt_id) DO NOTHING`, a.id, outcome, realState)
	if err != nil {
		return 0, fault.Wrap("store the late result of the job", err)
	}
	if kept.RowsAffected() == 0 {
		return Repeated, nil
	}
	return Late, release(ctx, tx, a.id, "reported", realState)
}

func release(ctx context.Context, tx pgx.Tx, attemptID, stoppedHow string, realState any) error {
	_, err := tx.Exec(ctx, `
		UPDATE reservations SET stopped_how = $2, reconciled_at = clock_timestamp(), real_state = $3, released_at = clock_timestamp()
		WHERE attempt_id = $1 AND released_at IS NULL`, attemptID, stoppedHow, realState)
	return fault.Wrap("give the place back", err)
}

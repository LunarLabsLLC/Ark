package queue

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
)

func (q *Queue) EndLost(ctx context.Context) error {
	return q.end(ctx, "unknown", `
		WITH lost AS (
			UPDATE job_attempts SET outcome = 'lost', finished_at = clock_timestamp() WHERE outcome IS NULL AND lease_until <= clock_timestamp() RETURNING job_id
		)
		UPDATE jobs j SET state = 'unknown' FROM lost, audit_events e WHERE j.id = lost.job_id AND `+itsIntent+` RETURNING `+columns)
}

func (q *Queue) EndExpired(ctx context.Context) error {
	return q.end(ctx, "expired", `
		WITH late AS (
			SELECT id FROM jobs WHERE state = 'queued' AND not_after <= clock_timestamp() FOR UPDATE SKIP LOCKED
		)
		UPDATE jobs j SET state = 'expired', finished_at = clock_timestamp() FROM late, audit_events e WHERE j.id = late.id AND `+itsIntent+` RETURNING `+columns)
}

func (q *Queue) end(ctx context.Context, state, statement string) error {
	return database.InTx(ctx, q.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, statement)
		if err != nil {
			return fault.Wrap("end the jobs that are "+state, err)
		}
		ended, err := pgx.CollectRows(rows, scan)
		if err != nil {
			return fault.Wrap("read the jobs that are "+state, err)
		}
		for _, job := range ended {
			if err := q.programs[job.Kind].End(job.by(ctx, authz.Principal{}), tx, job, Ending{State: state}); err != nil {
				return err
			}
		}
		return nil
	})
}

func (q *Queue) ReleaseGone(ctx context.Context) error {
	return database.InTx(ctx, q.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT `+columns+`, a.id::text FROM reservations r JOIN job_attempts a ON a.id = r.attempt_id JOIN workers w ON w.id = a.worker_id
			JOIN jobs j ON j.id = a.job_id JOIN audit_events e ON `+itsIntent+`
			WHERE r.released_at IS NULL AND a.outcome = 'lost' AND w.gone_at IS NOT NULL FOR UPDATE OF r SKIP LOCKED`)
		if err != nil {
			return fault.Wrap("look for the places of servers that are gone", err)
		}
		left, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (a Attempt, err error) { return a, a.read(row, &a.id) })
		if err != nil {
			return fault.Wrap("read the places of servers that are gone", err)
		}
		for _, attempt := range left {
			realState, err := q.programs[attempt.Kind].Left(ctx, tx, attempt.Job)
			if err != nil {
				return err
			}
			if err := release(ctx, tx, attempt.id, "process_gone", realState); err != nil {
				return err
			}
		}
		return nil
	})
}

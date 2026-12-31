package probe

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"github.com/LunarLabsLLC/Ark/backend/internal/audit"
	"github.com/LunarLabsLLC/Ark/backend/internal/jobs/queue"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
)

func (s *Service) End(ctx context.Context, tx pgx.Tx, job queue.Job, ending queue.Ending) error {
	state, problem := stopped, "right_ended"
	switch ending.State {
	case "expired":
		problem = "expired"
	case "unknown":
		state, problem = unknown, ""
	}
	rows, err := tx.Query(ctx, `
		UPDATE storage_tests t SET state = $2, problem = nullif($3, ''), ended_at = clock_timestamp() WHERE t.id = $1 RETURNING `+AsJSON, job.TestID, state, problem)
	test, err := database.One(rows, err, pgx.RowTo[Test], "test")
	if err != nil {
		return err
	}
	return test.record(ctx, tx, job, ending.Refused)
}

func (s *Service) Left(ctx context.Context, tx pgx.Tx, job queue.Job) (any, error) {
	var steps, left []byte
	err := tx.QueryRow(ctx, `SELECT steps, remains FROM storage_tests WHERE id = $1`, job.TestID).Scan(&steps, &left)
	return map[string]any{"steps": json.RawMessage(steps), "left": json.RawMessage(left)}, fault.Wrap("read what the test has left", err)
}

func (t Test) record(ctx context.Context, tx pgx.Tx, job queue.Job, refused string) error {
	outcome := audit.Failed
	switch t.State {
	case passed:
		outcome = ""
	case unknown:
		outcome = audit.Unknown
	}
	return audit.Record(ctx, tx, audit.Entry{
		Action: ended, Outcome: outcome, Refused: refused, OrgID: job.OrgID, Target: job.Target,
		Details: map[string]any{"test": t.ID, "state": t.State, "problem": t.Problem, "object": t.Object, "left": t.Left},
	})
}

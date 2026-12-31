package probe

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/jobs/queue"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/credential"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/s3"
	"github.com/LunarLabsLLC/Ark/backend/internal/tenancy"
)

type run struct {
	*Service
	*queue.Attempt
	provider  string
	place     s3.Place
	storageID string
	keys      map[string]string
	test      Test
	first     string
}

type verdict struct {
	state    string
	problem  string
	identity string
	fact     string
}

var outcomes = map[string]string{passed: "succeeded", failed: "failed", stopped: "cancelled"}

var (
	errClosed      = errors.New("the credential cannot be opened")
	errInterrupted = errors.New("the test was cut off")
	errNoAnswer    = errors.New("the storage gave no answer")
)

func (s *Service) Needs() authz.Permission { return authz.RepositoryManage }

func (s *Service) Run(ctx context.Context, attempt *queue.Attempt) {
	running := attempt.Context(ctx)
	limited, cancel := context.WithTimeout(running, longestTest)
	defer cancel()
	r := &run{Service: s, Attempt: attempt, storageID: *attempt.Target.ID, test: Test{ID: attempt.TestID, Steps: []Step{}, Left: []Left{}}}
	result := r.begin(limited)
	if result.state == "" {
		result = r.walk(limited)
	}
	for !r.report(running, result) {
		select {
		case <-ctx.Done():
			return
		case <-time.After(betweenReports):
		}
	}
}

func (r *run) begin(ctx context.Context) verdict {
	var reader, maintenance string
	err := r.pool.QueryRow(ctx, `
		SELECT s.provider, t.address, b.bucket, s.settings ->> 'region', s.settings ->> 'addressing', t.object, t.reader_id::text, t.maintenance_id::text
		FROM storage_tests t JOIN storages s ON s.id = t.storage_id JOIN bucket_owners b ON b.id = s.bucket_owner_id WHERE t.id = $1`, r.TestID).
		Scan(&r.provider, &r.place.Address, &r.place.Bucket, &r.place.Region, &r.place.Addressing, &r.test.Object, &reader, &maintenance)
	if err != nil {
		return r.interrupted(fault.Wrap("read the storage of the test", err))
	}
	r.keys = map[string]string{credential.Reader: reader, credential.Maintenance: maintenance}
	return verdict{}
}

func (r *run) report(ctx context.Context, result verdict) (stored bool) {
	ending, cancel := context.WithTimeout(context.WithoutCancel(ctx), longestEnding)
	defer cancel()
	err := r.end(ending, result)
	if err != nil {
		r.log.ErrorContext(ending, "the result of a storage test is not stored yet", "test", r.TestID, "request_id", r.Request.RequestID, "cause", fault.Describe(err))
	}
	return err == nil
}

func (r *run) interrupted(err error) verdict {
	r.log.Warn("a storage test was cut off", "test", r.TestID, "request_id", r.Request.RequestID, "cause", fault.Describe(err))
	return verdict{state: stopped, problem: "interrupted"}
}

func (r *run) walk(ctx context.Context) verdict {
	for _, next := range steps {
		r.test.Steps = append(r.test.Steps, Step{Name: next.name})
		outcome, result := next.do(r, ctx)
		if outcome != "" {
			r.test.Steps[len(r.test.Steps)-1].Outcome = &outcome
		}
		if result.state != "" {
			return result
		}
	}
	return verdict{state: passed}
}

func (r *run) save(ctx context.Context) error {
	return database.InTx(ctx, r.pool, func(tx pgx.Tx) error {
		if err := r.Renew(ctx, tx); err != nil {
			return err
		}
		saved, err := tx.Exec(ctx, `UPDATE storage_tests SET steps = $2, remains = $3, abilities = $4 WHERE id = $1 AND state = 'running'`,
			r.TestID, r.test.Steps, r.test.Left, r.test.Abilities)
		if err != nil {
			return fault.Wrap("store the progress of a storage test", err)
		}
		if saved.RowsAffected() == 0 {
			return fault.New("the test has ended already")
		}
		return nil
	})
}

func (r *run) ask(ctx context.Context, identity string, request s3.Request) (answer s3.Answer, err error) {
	if err := r.save(ctx); err != nil {
		return answer, errors.Join(errInterrupted, err)
	}
	request.Object = r.test.Object
	var sent error
	err = database.Once(ctx, r.pool, func(tx pgx.Tx) error {
		key, opened, err := credential.Open(ctx, tx, r.vault, r.OrgID, r.keys[identity])
		if err != nil {
			return err
		}
		if !opened {
			return errClosed
		}
		if err := r.Held(ctx, tx); err != nil {
			return err
		}
		short, cancel := context.WithTimeout(ctx, longestRequest)
		defer cancel()
		answer, sent = r.client.Send(short, r.place, key, request)
		return nil
	})
	switch {
	case errors.Is(err, errClosed):
		return answer, err
	case ctx.Err() != nil:
		return answer, errors.Join(errInterrupted, ctx.Err())
	case sent != nil:
		r.tell(identity, "cause", fault.Describe(sent))
		return answer, errNoAnswer
	case err != nil:
		return answer, errors.Join(errInterrupted, err)
	case !answer.Done():
		r.tell(identity, "status", answer.Status, "code", answer.Code)
	}
	return answer, nil
}

func (r *run) tell(identity string, reason ...any) {
	r.log.Info("a storage did not do what its test asked", append([]any{
		"test", r.TestID, "request_id", r.Request.RequestID, "step", r.test.Steps[len(r.test.Steps)-1].Name, "identity", identity,
	}, reason...)...)
}

func (r *run) end(ctx context.Context, result verdict) error {
	return database.InTx(ctx, r.pool, func(tx pgx.Tx) error {
		if err := tenancy.LockOrganization(ctx, tx, r.OrgID); err != nil {
			return err
		}
		receipt, err := r.Finish(ctx, tx, outcomes[result.state], map[string]any{"problem": result.problem, "steps": r.test.Steps, "left": r.test.Left})
		if err != nil || receipt == queue.Repeated {
			return err
		}
		if receipt == queue.Late {
			r.log.WarnContext(ctx, "the result of a storage test came after its lease and changes nothing", "test", r.TestID, "request_id", r.Request.RequestID)
			return nil
		}
		rows, err := tx.Query(ctx, `
			UPDATE storage_tests t SET state = $2, problem = nullif($3, ''), steps = $4, remains = $5, abilities = $6, ended_at = clock_timestamp()
			WHERE t.id = $1 RETURNING `+AsJSON, r.TestID, result.state, result.problem, r.test.Steps, r.test.Left, r.test.Abilities)
		test, err := database.One(rows, err, pgx.RowTo[Test], "test")
		if err != nil {
			return err
		}
		if err := r.judge(ctx, tx, result); err != nil {
			return err
		}
		return test.record(ctx, tx, r.Job, "")
	})
}

func (r *run) judge(ctx context.Context, tx pgx.Tx, result verdict) error {
	tested := []string{r.keys[credential.Reader], r.keys[credential.Maintenance]}
	switch {
	case result.state == passed:
		if _, err := tx.Exec(ctx, `UPDATE storage_credentials SET state = 'previous' WHERE storage_id = $1 AND state = 'current' AND id <> ALL ($2)`, r.storageID, tested); err != nil {
			return fault.Wrap("replace the credentials", err)
		}
		if _, err := tx.Exec(ctx, `
			UPDATE storage_credentials SET state = 'current', tested_at = clock_timestamp(), can_write = identity = 'maintenance', can_delete = identity = 'maintenance',
				can_delete_versions = false WHERE id = ANY ($1)`, tested); err != nil {
			return fault.Wrap("use the tested credentials", err)
		}
		_, err := tx.Exec(ctx, `UPDATE storages SET abilities = $2, abilities_tested_at = clock_timestamp() WHERE id = $1 AND removed_at IS NULL`, r.storageID, r.test.Abilities)
		return fault.Wrap("store the abilities of the storage", err)
	case result.fact != "":
		_, err := tx.Exec(ctx, `
			UPDATE storage_credentials SET state = 'failed', tested_at = clock_timestamp(), can_write = CASE $2 WHEN 'can_write' THEN true END,
				can_delete = CASE $2 WHEN 'can_delete' THEN true END, can_delete_versions = CASE $2 WHEN 'can_delete_versions' THEN true END WHERE id = $1`,
			r.keys[result.identity], result.fact)
		return fault.Wrap("refuse the credential", err)
	case result.identity != "":
		_, err := tx.Exec(ctx, `
			UPDATE storage_credentials SET state = 'untested', tested_at = NULL, can_write = NULL, can_delete = NULL, can_delete_versions = NULL
			WHERE id = $1 AND state = 'current'`, r.keys[result.identity])
		return fault.Wrap("take the test back from the credential", err)
	case result.state == failed && !proves(result.problem):
		return nil
	case result.state == failed:
		return credential.Distrust(ctx, tx, r.storageID, credential.Reader, credential.Maintenance)
	}
	return nil
}

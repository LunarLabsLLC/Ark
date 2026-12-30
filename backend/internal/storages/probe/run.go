package probe

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/LunarLabsLLC/Ark/backend/internal/audit"
	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/reqctx"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/credential"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/s3"
	"github.com/LunarLabsLLC/Ark/backend/internal/tenancy"
)

type run struct {
	*Service
	order
	test  Test
	first string
}

type verdict struct {
	state    string
	problem  string
	identity string
	fact     string
	refused  string
}

var (
	errClosed      = errors.New("the credential cannot be opened")
	errInterrupted = errors.New("the test was cut off")
	errNoAnswer    = errors.New("the storage gave no answer")
)

func (s *Service) run(ctx context.Context, o order) {
	ctx = authz.WithPrincipal(reqctx.With(ctx, o.info), o.principal)
	limited, cancel := context.WithTimeout(ctx, longestTest)
	defer cancel()
	r := &run{Service: s, order: o, test: Test{ID: o.id, Object: o.object, Steps: []Step{}, Left: []Left{}}}
	result := r.begin(limited)
	if result.state == "" {
		result = r.walk(limited)
	}
	ending, finish := context.WithTimeout(context.WithoutCancel(ctx), longestEnding)
	defer finish()
	if err := r.end(ending, result); err != nil {
		s.log.ErrorContext(ending, "the result of a storage test is lost, so it will end as unknown", "test", o.id, "request_id", o.info.RequestID, "cause", fault.Describe(err))
	}
}

func (r *run) begin(ctx context.Context) verdict {
	err := tenancy.Administer(ctx, r.pool, r.grant, authz.RepositoryManage, func(pgx.Tx, authz.Grant) error { return nil })
	if refusal, known := errors.AsType[*problem.Error](err); known {
		return verdict{state: stopped, problem: "right_ended", refused: refusal.Code}
	}
	if err != nil {
		return r.interrupted(err)
	}
	return verdict{}
}

func (r *run) interrupted(err error) verdict {
	r.log.Warn("a storage test was cut off", "test", r.id, "request_id", r.info.RequestID, "cause", fault.Describe(err))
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
		saved, err := tx.Exec(ctx, `UPDATE storage_tests SET steps = $2, remains = $3, abilities = $4 WHERE id = $1 AND state = 'running'`,
			r.id, r.test.Steps, r.test.Left, r.test.Abilities)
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
	request.Object = r.object
	var sent error
	err = database.Once(ctx, r.pool, func(tx pgx.Tx) error {
		key, opened, err := credential.Open(ctx, tx, r.vault, r.grant.OrgID, r.keys[identity])
		if err != nil {
			return err
		}
		if !opened {
			return errClosed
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
		"test", r.id, "request_id", r.info.RequestID, "step", r.test.Steps[len(r.test.Steps)-1].Name, "identity", identity,
	}, reason...)...)
}

func (r *run) end(ctx context.Context, result verdict) error {
	return database.InTx(ctx, r.pool, func(tx pgx.Tx) error {
		if err := tenancy.LockOrganization(ctx, tx, r.grant.OrgID); err != nil {
			return err
		}
		closed, err := tx.Exec(ctx, `
			UPDATE storage_tests SET state = $2, problem = nullif($3, ''), steps = $4, remains = $5, abilities = $6, ended_at = clock_timestamp()
			WHERE id = $1 AND state = 'running'`, r.id, result.state, result.problem, r.test.Steps, r.test.Left, r.test.Abilities)
		if err != nil {
			return fault.Wrap("end the storage test", err)
		}
		if closed.RowsAffected() == 0 {
			return nil
		}
		if err := r.judge(ctx, tx, result); err != nil {
			return err
		}
		outcome := ""
		if result.state != passed {
			outcome = audit.Failed
		}
		r.test.State = result.state
		if result.problem != "" {
			r.test.Problem = &result.problem
		}
		return audit.Record(ctx, tx, audit.Entry{
			Action: ended, Outcome: outcome, Refused: result.refused, OrgID: r.grant.OrgID, Target: audit.Target{Type: "storage", ID: &r.storageID, Name: r.name}, Details: r.test.details(),
		})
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

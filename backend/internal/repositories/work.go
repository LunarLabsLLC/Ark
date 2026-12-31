package repositories

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LunarLabsLLC/Ark/backend/internal/audit"
	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/jobs/queue"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/credential"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/s3"
	"github.com/LunarLabsLLC/Ark/backend/internal/tenancy"
)

const (
	longestWork    = 90 * time.Second
	longestRequest = 10 * time.Second
	longestEnding  = 10 * time.Second
	betweenReports = 5 * time.Second
)

var outcomes = map[string]string{ready: "succeeded", failed: "failed", cancelled: "cancelled"}

type work struct {
	*Service
	*queue.Attempt
	about   Repository
	at      place
	state   string
	problem string
}

type trouble string

func (t trouble) Error() string { return string(t) }

func (s *Service) Programs() queue.Programs {
	return queue.Programs{queue.CreateRepository: creation{s}, queue.CheckKeyFiles: keyCheck{s}}
}

func (s *Service) Needs() authz.Permission { return authz.RepositoryManage }

func (s *Service) run(ctx context.Context, attempt *queue.Attempt, do func(context.Context, *work) error, end func(context.Context, pgx.Tx, *work) error) {
	running := attempt.Context(ctx)
	limited, cancel := context.WithTimeout(running, longestWork)
	defer cancel()
	w := &work{Service: s, Attempt: attempt, state: cancelled}
	err := w.begin(limited)
	if err == nil {
		err = do(limited, w)
	}
	if err == nil {
		w.state = ready
	} else {
		w.explain(err)
	}
	for !w.report(running, end) {
		select {
		case <-ctx.Done():
			return
		case <-time.After(betweenReports):
		}
	}
}

func (w *work) begin(ctx context.Context) (err error) {
	if w.about, err = find(ctx, w.pool, w.OrgID, w.About); err != nil {
		return err
	}
	if w.at, err = placeOf(ctx, w.pool, w.OrgID, w.about.StorageID, w.about.Name); err != nil {
		return err
	}
	if w.at.reader == nil || w.at.maintenance == nil {
		return trouble("credential_missing")
	}
	return database.InTx(ctx, w.pool, func(tx pgx.Tx) error { return w.Renew(ctx, tx) })
}

func (w *work) explain(err error) {
	known, isTrouble := errors.AsType[trouble](err)
	refusal, isRefusal := errors.AsType[*problem.Error](err)
	switch {
	case isTrouble:
		w.problem = string(known)
	case isRefusal:
		w.problem = refusal.Code
	case errors.Is(err, credential.ErrClosed):
		w.problem = "credential_missing"
	default:
		w.problem = "interrupted"
	}
	w.log.Warn("the work on a repository did not succeed", "repository", w.About, "kind", w.Kind, "request_id", w.Request.RequestID, "problem", w.problem, "cause", fault.Describe(err))
}

func (w *work) report(ctx context.Context, end func(context.Context, pgx.Tx, *work) error) bool {
	ending, cancel := context.WithTimeout(context.WithoutCancel(ctx), longestEnding)
	defer cancel()
	err := database.InTx(ending, w.pool, func(tx pgx.Tx) error {
		if err := tenancy.LockOrganization(ending, tx, w.OrgID); err != nil {
			return err
		}
		receipt, err := w.Finish(ending, tx, outcomes[w.state], map[string]any{"state": w.state, "problem": w.problem})
		if err != nil || receipt == queue.Repeated {
			return err
		}
		if receipt == queue.Late {
			w.log.WarnContext(ending, "the result of the work on a repository came after its lease and changes nothing", "repository", w.About, "request_id", w.Request.RequestID)
			return nil
		}
		return end(ending, tx, w)
	})
	if err != nil {
		w.log.ErrorContext(ending, "the result of the work on a repository is not stored yet", "repository", w.About, "request_id", w.Request.RequestID, "cause", fault.Describe(err))
	}
	return err == nil
}

func (w *work) ask(ctx context.Context, credentialID string, request s3.Request) (answer s3.Answer, err error) {
	var sent error
	err = credential.With(ctx, w.pool, w.vault, w.OrgID, credentialID, w.Held, func(key s3.Key) {
		short, cancel := context.WithTimeout(ctx, longestRequest)
		defer cancel()
		answer, sent = w.client.Send(short, w.at.storage(), key, request)
	})
	switch {
	case err != nil:
		return answer, err
	case sent != nil:
		return answer, errors.Join(trouble("no_answer"), sent)
	case answer.Denied():
		return answer, trouble("access_denied")
	case !answer.Done() || answer.Status != http.StatusOK:
		return answer, trouble("storage_refused")
	}
	return answer, nil
}

func record(ctx context.Context, tx pgx.Tx, job queue.Job, action, state, refused string, details map[string]any) error {
	outcome := map[string]string{ready: "", unknown: audit.Unknown}
	entry := audit.Entry{Action: action + "_result", Outcome: audit.Failed, Refused: refused, OrgID: job.OrgID, Target: job.Target, Details: details}
	if told, listed := outcome[state]; listed {
		entry.Outcome = told
	}
	return audit.Record(ctx, tx, entry)
}

func endOf(ending queue.Ending) (state, problem string) {
	switch ending.State {
	case "unknown":
		return unknown, ""
	case "expired":
		return cancelled, "expired"
	}
	return cancelled, "right_ended"
}

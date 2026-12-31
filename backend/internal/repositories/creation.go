package repositories

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/LunarLabsLLC/Ark/backend/internal/jobs/queue"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
	"github.com/LunarLabsLLC/Ark/backend/internal/runner"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/credential"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/s3"
	"github.com/LunarLabsLLC/Ark/packages/engine"
)

type creation struct{ *Service }

type made struct {
	engine.Result
	config, daily, recovery []byte
	keyFiles
}

func (c creation) Run(ctx context.Context, attempt *queue.Attempt) {
	var m made
	c.run(ctx, attempt, m.create, m.store)
}

func (m *made) create(ctx context.Context, w *work) error {
	if !w.gate.Opens(w.at.Provider) {
		return trouble("gate_closed")
	}
	names, all, err := w.names(ctx, *w.at.maintenance, w.at.Prefix)
	if err != nil {
		return err
	}
	if len(names) > 0 || !all {
		return trouble("place_not_empty")
	}
	daily, recovery, err := w.passwords(ctx)
	if err != nil {
		return err
	}
	err = credential.With(ctx, w.pool, w.vault, w.OrgID, *w.at.maintenance, w.Held, func(key s3.Key) {
		w.state = failed
		m.Result = w.start(ctx, runner.Job{Profile: engine.Create, Place: w.at.Place, Region: w.at.region, Key: key, Password: daily, Recovery: recovery})
	})
	if w.state == cancelled {
		return err
	}
	if m.Code == engine.NotConnected {
		w.state = cancelled
	}
	if m.Code != engine.Complete {
		return errors.Join(toldBy(m.Code), fault.New(string(m.Code)))
	}
	return m.copyFiles(ctx, w)
}

func toldBy(code engine.Code) trouble {
	switch code {
	case engine.Closed:
		return "gate_closed"
	case engine.TimedOut:
		return "timed_out"
	case engine.Canceled:
		return "interrupted"
	case engine.Failed, engine.RuntimeError, engine.BadOutput, engine.Locked, engine.MissingRepo, engine.WrongPassword:
		return "engine_failed"
	}
	return "engine_unavailable"
}

func (w *work) passwords(ctx context.Context) (daily, recovery secret.Secret, err error) {
	var sealed []byte
	var kitID string
	if err := w.pool.QueryRow(ctx, `SELECT sealed_password, recovery_kit_id::text FROM repositories WHERE id = $1`, w.About).Scan(&sealed, &kitID); err != nil {
		return daily, recovery, fault.Wrap("read the password of the repository", err)
	}
	if daily, err = w.vault.Open(sealedAt(w.About), sealed); err != nil {
		return daily, recovery, fault.Wrap("open the password of the repository", err)
	}
	recovery, err = w.kits.Password(ctx, w.pool, kitID)
	return daily, recovery, err
}

func (m *made) copyFiles(ctx context.Context, w *work) (err error) {
	for _, file := range []struct {
		name string
		into *[]byte
		sum  string
	}{{"config", &m.config, ""}, {"keys/" + m.Daily, &m.daily, m.Daily}, {"keys/" + m.Recovery, &m.recovery, m.Recovery}} {
		answer, err := w.ask(ctx, *w.at.maintenance, s3.Request{Method: http.MethodGet, Object: w.at.Prefix + file.name})
		if err != nil {
			return err
		}
		sum := sha256.Sum256(answer.Body)
		if len(answer.Body) == 0 || file.sum != "" && hex.EncodeToString(sum[:]) != file.sum {
			return trouble("copy_differs")
		}
		*file.into = answer.Body
	}
	m.keyFiles, err = w.lookAtKeyFiles(ctx, *w.at.maintenance, m.Daily, m.Recovery)
	return err
}

func (m *made) store(ctx context.Context, tx pgx.Tx, w *work) error {
	if w.state != ready {
		m = &made{}
	}
	details := map[string]any{"state": w.state, "problem": w.problem, "location": w.about.Location}
	if _, err := tx.Exec(ctx, `UPDATE repositories SET state = $2, problem = nullif($3, ''), engine_id = nullif($4, ''), config = $5 WHERE id = $1`,
		w.About, w.state, w.problem, m.Repository, m.config); err != nil {
		return fault.Wrap("store the repository", err)
	}
	if w.state != ready {
		return record(ctx, tx, w.Job, created, w.state, "", details)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO repository_keys (repository_id, organization_id, key_file, role, contents) VALUES ($1, $2, $3, 'daily', $4), ($1, $2, $5, 'recovery', $6)`,
		w.About, w.OrgID, m.Daily, m.daily, m.Recovery, m.recovery); err != nil {
		return fault.Wrap("store the key files", err)
	}
	details["repository"], details["daily"], details["recovery"] = m.Repository, m.Daily, m.Recovery
	return errors.Join(m.keyFiles.store(ctx, tx, w), record(ctx, tx, w.Job, created, w.state, "", details))
}

func (creation) End(ctx context.Context, tx pgx.Tx, job queue.Job, ending queue.Ending) error {
	state, problem := endOf(ending)
	if _, err := tx.Exec(ctx, `UPDATE repositories SET state = $2, problem = nullif($3, '') WHERE id = $1`, job.About, state, problem); err != nil {
		return fault.Wrap("end the creation of the repository", err)
	}
	return record(ctx, tx, job, created, state, ending.Refused, map[string]any{"state": state, "problem": problem})
}

func (creation) Left(_ context.Context, _ pgx.Tx, job queue.Job) (any, error) {
	return map[string]any{"repository": job.About, "state": unknown}, nil
}

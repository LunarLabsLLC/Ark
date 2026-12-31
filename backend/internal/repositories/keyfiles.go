package repositories

import (
	"context"
	"regexp"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/LunarLabsLLC/Ark/backend/internal/jobs/queue"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/s3"
)

const mostNamed = 20

var keyFileName = regexp.MustCompile("^[0-9a-f]{64}$")

type keyCheck struct{ *Service }

type keyFiles struct {
	unknown, missing []string
}

func (c keyCheck) Run(server context.Context, attempt *queue.Attempt) {
	var seen keyFiles
	c.run(server, attempt, func(ctx context.Context, w *work) (err error) {
		w.state = failed
		made := make([]string, len(w.about.KeyFiles))
		for i, file := range w.about.KeyFiles {
			made[i] = file.Name
		}
		seen, err = w.lookAtKeyFiles(ctx, *w.at.reader, made...)
		return err
	}, func(ctx context.Context, tx pgx.Tx, w *work) error {
		state := w.state
		if state != ready && server.Err() == nil {
			seen = compare(nil, false, nil)
		}
		details := map[string]any{"problem": w.problem, "unknown_key_files": seen.unknown, "missing_key_files": seen.missing}
		if seen.unknown == nil {
			return record(ctx, tx, w.Job, checked, state, "", details)
		}
		if err := seen.store(ctx, tx, w); err != nil {
			return err
		}
		if len(seen.unknown)+len(seen.missing) > 0 {
			state = failed
		}
		return record(ctx, tx, w.Job, checked, state, "", details)
	})
}

func (keyCheck) End(ctx context.Context, tx pgx.Tx, job queue.Job, ending queue.Ending) error {
	state, problem := endOf(ending)
	return record(ctx, tx, job, checked, state, ending.Refused, map[string]any{"problem": problem})
}

func (keyCheck) Left(_ context.Context, _ pgx.Tx, job queue.Job) (any, error) {
	return map[string]any{"repository": job.About, "changed": false}, nil
}

func (w *work) names(ctx context.Context, credentialID, prefix string) ([]string, bool, error) {
	answer, err := w.ask(ctx, credentialID, s3.NamesBelow(prefix))
	if err != nil {
		return nil, false, err
	}
	names, all := answer.Names(prefix)
	if len(names) == 0 && !all {
		return nil, false, trouble("storage_refused")
	}
	return names, all, nil
}

func (w *work) lookAtKeyFiles(ctx context.Context, credentialID string, made ...string) (keyFiles, error) {
	names, all, err := w.names(ctx, credentialID, w.at.Prefix+"keys/")
	if err != nil {
		return keyFiles{}, err
	}
	return compare(names, all, made), nil
}

func compare(names []string, all bool, made []string) keyFiles {
	found := keyFiles{unknown: []string{}, missing: []string{}}
	for _, name := range names {
		switch {
		case !keyFileName.MatchString(name):
			found.unknown = append(found.unknown, s3.Other)
		case !slices.Contains(made, name):
			found.unknown = append(found.unknown, name)
		}
	}
	slices.Sort(found.unknown)
	found.unknown = slices.Compact(found.unknown)
	if len(found.unknown) > mostNamed || !all {
		found.unknown = slices.Compact(append(found.unknown[:min(len(found.unknown), mostNamed)], s3.Other))
	}
	for _, name := range made {
		if all && !slices.Contains(names, name) {
			found.missing = append(found.missing, name)
		}
	}
	return found
}

func (k keyFiles) store(ctx context.Context, tx pgx.Tx, w *work) error {
	_, err := tx.Exec(ctx, `UPDATE repositories SET unknown_key_files = $2, missing_key_files = $3, key_files_checked_at = clock_timestamp() WHERE id = $1`,
		w.About, k.unknown, k.missing)
	return fault.Wrap("store what was found below keys", err)
}

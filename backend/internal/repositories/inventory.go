package repositories

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/repositories/kit"
	"github.com/LunarLabsLLC/Ark/packages/engine"
)

const Guide = "https://github.com/LunarLabsLLC/Ark/blob/main/docs/recovery/restore-without-ark.md"

var notRecorded = []string{"provider_encryption_key", "source_keys", "checkpoint", "last_cold_restore"}

type Program struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
}

type KeptKeyFile struct {
	Name       string `json:"name"`
	Role       string `json:"role"`
	Generation *int   `json:"generation"`
	Contents   []byte `json:"contents"`
}

type Entry struct {
	Repository Repository    `json:"repository"`
	Provider   string        `json:"provider"`
	Region     string        `json:"region"`
	Config     []byte        `json:"config"`
	KeyFiles   []KeptKeyFile `json:"key_files"`
}

type Inventory struct {
	Organization string    `json:"organization"`
	ExportedAt   time.Time `json:"exported_at"`
	Guide        string    `json:"guide"`
	Kit          *kit.Kit  `json:"kit"`
	Restic       Program   `json:"restic"`
	NotRecorded  []string  `json:"not_recorded"`
	Repositories []Entry   `json:"repositories"`
}

func (s *Service) Inventory(ctx context.Context, grant authz.Grant) (out Inventory, err error) {
	out = Inventory{Guide: Guide, Restic: Program{Name: "restic", Version: engine.Version, SHA256: engine.Digest}, NotRecorded: notRecorded}
	options := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	err = pgx.BeginTxFunc(ctx, s.pool, options, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT name, now() FROM organizations WHERE id = $1`, grant.OrgID).Scan(&out.Organization, &out.ExportedAt); err != nil {
			return fault.Wrap("read the organization", err)
		}
		held, err := kit.Find(ctx, tx, grant.OrgID)
		if err == nil {
			out.Kit = &held
		} else if !errors.Is(err, problem.NotFound("")) {
			return err
		}
		out.Repositories, err = entries(ctx, tx, grant.OrgID)
		return err
	})
	return out, err
}

func entries(ctx context.Context, tx pgx.Tx, orgID string) ([]Entry, error) {
	rows, err := tx.Query(ctx, selectRepositories+`AND r.state <> 'cancelled' ORDER BY r.created_at, r.id`, orgID)
	if err != nil {
		return nil, fault.Wrap("list the repositories", err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Repository])
	if err != nil {
		return nil, fault.Wrap("read the repositories", err)
	}
	listed := make([]Entry, len(found))
	for i, repository := range found {
		listed[i] = Entry{Repository: repository}
		if err := tx.QueryRow(ctx, `
			SELECT s.provider, s.settings ->> 'region', r.config FROM repositories r JOIN storages s ON s.id = r.storage_id WHERE r.id = $1`, repository.ID).
			Scan(&listed[i].Provider, &listed[i].Region, &listed[i].Config); err != nil {
			return nil, fault.Wrap("read the copy of the config", err)
		}
		rows, err := tx.Query(ctx, `
			SELECT f.key_file, f.role, CASE f.role WHEN 'recovery' THEN k.generation END, f.contents
			FROM repository_keys f JOIN repositories r ON r.id = f.repository_id JOIN recovery_kits k ON k.id = r.recovery_kit_id WHERE f.repository_id = $1 ORDER BY f.role`, repository.ID)
		if err != nil {
			return nil, fault.Wrap("list the copies of the key files", err)
		}
		if listed[i].KeyFiles, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (f KeptKeyFile, err error) {
			return f, row.Scan(&f.Name, &f.Role, &f.Generation, &f.Contents)
		}); err != nil {
			return nil, fault.Wrap("read the copies of the key files", err)
		}
	}
	return listed, nil
}

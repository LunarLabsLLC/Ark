package operator

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LunarLabsLLC/Ark/backend/internal/audit"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/reqctx"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/validate"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/bucket"
)

type Command struct {
	Needs []string
	run   func(ctx context.Context, tx pgx.Tx, given []string) (said string, err error)
}

var Commands = map[string]Command{
	bucket.RecordAddress:      {[]string{"address", "provider"}, recordAddress},
	bucket.RecordBucket:       {[]string{"provider", "bucket", "organization"}, recordBucket},
	bucket.RecordPBSBucket:    {[]string{"provider", "bucket"}, recordPBSBucket},
	bucket.RecordNoPBSBuckets: {nil, recordNoPBSBuckets},
	"clear-conflict":          {[]string{"provider", "bucket"}, clearConflict},
	"forget-address":          {[]string{"address"}, forgetAddress},
	"forget-bucket":           {[]string{"provider", "bucket"}, forgetBucket},
	"show-records":            {nil, showRecords},
}

const unchanged = "nothing to change, this was recorded before"

func (c Command) Run(ctx context.Context, pool *pgxpool.Pool, given []string) (said string, err error) {
	if len(given) != len(c.Needs) {
		return "", errors.New("this command needs: " + strings.Join(append(c.Needs, "nothing else"), ", "))
	}
	for i, need := range c.Needs {
		if err := check(need, &given[i]); err != nil {
			return "", err
		}
	}
	ctx = reqctx.With(ctx, reqctx.Info{RequestID: strings.ToLower(rand.Text())})
	err = database.InTx(ctx, pool, func(tx pgx.Tx) error {
		said, err = c.run(ctx, tx, given)
		return err
	})
	return said, err
}

func check(need string, value *string) error {
	switch need {
	case "address":
		address, usable := bucket.Address(*value)
		if !usable {
			return errors.New("the address must be https with a host name and without a path, such as https://s3.example.com")
		}
		*value = address
	case "provider":
		if !bucket.Provider(*value) {
			return fmt.Errorf("the provider must begin with one of %s, alone or with a hyphen and a name of its own such as %s-home", strings.Join(bucket.Kinds, ", "), bucket.Kinds[0])
		}
	case "bucket":
		if !bucket.Name(*value) || bucket.Alias(*value) {
			return errors.New("the bucket must be the real name of a bucket, and not the alias of an access point")
		}
	}
	return nil
}

func record(ctx context.Context, tx pgx.Tx, action, orgID, kind string, id *string, name string) error {
	return audit.Record(ctx, tx, audit.Entry{
		Action: action, OrgID: orgID, Actor: &audit.Actor{Type: "operator", Name: "operator"}, Target: audit.Target{Type: kind, ID: id, Name: name},
	})
}

func recordAddress(ctx context.Context, tx pgx.Tx, given []string) (string, error) {
	address, provider := given[0], given[1]
	added, err := tx.Exec(ctx, `INSERT INTO provider_addresses (address, provider) VALUES ($1, $2) ON CONFLICT (address) DO NOTHING`, address, provider)
	if err != nil {
		return "", fault.Wrap("record the address", err)
	}
	if added.RowsAffected() == 0 {
		var recorded string
		if err := tx.QueryRow(ctx, `SELECT provider FROM provider_addresses WHERE address = $1`, address).Scan(&recorded); err != nil {
			return "", fault.Wrap("read the address", err)
		}
		if recorded != provider {
			return "", fmt.Errorf("this address is recorded for the provider %s; run forget-address first, which works while no storage uses it", recorded)
		}
		return unchanged, nil
	}
	return address + " leads to " + provider, record(ctx, tx, "provider_address.record", "", "provider_address", nil, address+" "+provider)
}

type owned struct {
	id, orgID, owner string
	conflict         bool
}

func find(ctx context.Context, tx pgx.Tx, provider, name string) (o owned, found bool, err error) {
	err = tx.QueryRow(ctx, `
		SELECT b.id::text, coalesce(b.organization_id::text, ''), coalesce('the organization ' || o.slug, 'PBS'), b.conflict_since IS NOT NULL
		FROM bucket_owners b LEFT JOIN organizations o ON o.id = b.organization_id WHERE b.provider = $1 AND b.bucket = $2 FOR UPDATE OF b`,
		provider, name).Scan(&o.id, &o.orgID, &o.owner, &o.conflict)
	if errors.Is(err, pgx.ErrNoRows) {
		return o, false, nil
	}
	return o, err == nil, fault.Wrap("read the owner of the bucket", err)
}

func add(ctx context.Context, tx pgx.Tx, provider, name string, orgID, reservedFor *string) (id string, added bool, err error) {
	err = tx.QueryRow(ctx, `
		INSERT INTO bucket_owners (provider, bucket, organization_id, reserved_for) VALUES ($1, $2, $3, $4)
		ON CONFLICT (provider, bucket) DO NOTHING RETURNING id::text`, provider, name, orgID, reservedFor).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	return id, err == nil, fault.Wrap("record the bucket", err)
}

func recordBucket(ctx context.Context, tx pgx.Tx, given []string) (string, error) {
	provider, name, organization := given[0], given[1], given[2]
	column := "slug"
	if validate.UUID(organization) {
		column = "id"
	}
	var orgID, slug string
	err := tx.QueryRow(ctx, `SELECT id::text, slug FROM organizations WHERE `+column+` = $1`, organization).Scan(&orgID, &slug)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errors.New("there is no organization with this short name or ID")
	}
	if err != nil {
		return "", fault.Wrap("read the organization", err)
	}
	id, added, err := add(ctx, tx, provider, name, &orgID, nil)
	if err != nil {
		return "", err
	}
	if added {
		return provider + "/" + name + " belongs to the organization " + slug, record(ctx, tx, "bucket.record", orgID, "bucket", &id, provider+"/"+name)
	}
	before, _, err := find(ctx, tx, provider, name)
	if err != nil {
		return "", err
	}
	if before.orgID != orgID {
		return "", fmt.Errorf("this bucket belongs to %s, and a bucket keeps its owner; use a new bucket", before.owner)
	}
	return unchanged, nil
}

func state(ctx context.Context, tx pgx.Tx) (stated bool, err error) {
	done, err := tx.Exec(ctx, `INSERT INTO pbs_statement DEFAULT VALUES ON CONFLICT DO NOTHING`)
	return done.RowsAffected() > 0, fault.Wrap("record the statement about PBS", err)
}

func recordPBSBucket(ctx context.Context, tx pgx.Tx, given []string) (string, error) {
	provider, name := given[0], given[1]
	if _, err := state(ctx, tx); err != nil {
		return "", err
	}
	pbs := "pbs"
	id, added, err := add(ctx, tx, provider, name, nil, &pbs)
	if err != nil {
		return "", err
	}
	if added {
		return provider + "/" + name + " is reserved for PBS", record(ctx, tx, "bucket.reserve", "", "bucket", &id, provider+"/"+name)
	}
	before, _, err := find(ctx, tx, provider, name)
	if err != nil {
		return "", err
	}
	if before.orgID == "" || before.conflict {
		return unchanged, nil
	}
	if _, err := tx.Exec(ctx, `UPDATE bucket_owners SET conflict_since = clock_timestamp() WHERE id = $1`, before.id); err != nil {
		return "", fault.Wrap("record the conflict", err)
	}
	return provider + "/" + name + " belongs to " + before.owner + " and is now in conflict; Ark sends no further request to it until clear-conflict",
		record(ctx, tx, "bucket.stop", before.orgID, "bucket", &before.id, provider+"/"+name)
}

func recordNoPBSBuckets(ctx context.Context, tx pgx.Tx, _ []string) (string, error) {
	if _, err := tx.Exec(ctx, `LOCK TABLE bucket_owners IN SHARE MODE`); err != nil {
		return "", fault.Wrap("lock the buckets", err)
	}
	var used int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM bucket_owners WHERE reserved_for = 'pbs' OR conflict_since IS NOT NULL`).Scan(&used); err != nil {
		return "", fault.Wrap("count the buckets of PBS", err)
	}
	if used > 0 {
		return "", fmt.Errorf("%d buckets are recorded for PBS or in conflict with it; show-records lists them", used)
	}
	stated, err := state(ctx, tx)
	if err != nil || !stated {
		return unchanged, err
	}
	return "no PBS uses a bucket", record(ctx, tx, "pbs_statement.record", "", "pbs_statement", nil, "no PBS uses a bucket")
}

func clearConflict(ctx context.Context, tx pgx.Tx, given []string) (string, error) {
	provider, name := given[0], given[1]
	before, found, err := find(ctx, tx, provider, name)
	if err != nil {
		return "", err
	}
	if !found || !before.conflict {
		return "", errors.New("this bucket is not in conflict")
	}
	if _, err := tx.Exec(ctx, `UPDATE bucket_owners SET conflict_since = NULL WHERE id = $1`, before.id); err != nil {
		return "", fault.Wrap("end the conflict", err)
	}
	return provider + "/" + name + " belongs to " + before.owner + " and can be used again",
		record(ctx, tx, "bucket.resume", before.orgID, "bucket", &before.id, provider+"/"+name)
}

func forgetAddress(ctx context.Context, tx pgx.Tx, given []string) (string, error) {
	var provider string
	err := tx.QueryRow(ctx, `DELETE FROM provider_addresses WHERE address = $1 RETURNING provider`, given[0]).Scan(&provider)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errors.New("this address is not recorded")
	}
	if _, used := database.ForeignKeyViolation(err); used {
		return "", errors.New("a storage has this address, so its record stays")
	}
	if err != nil {
		return "", fault.Wrap("forget the address", err)
	}
	return given[0] + " is forgotten", record(ctx, tx, "provider_address.forget", "", "provider_address", nil, given[0]+" "+provider)
}

func forgetBucket(ctx context.Context, tx pgx.Tx, given []string) (string, error) {
	provider, name := given[0], given[1]
	before, found, err := find(ctx, tx, provider, name)
	if err != nil {
		return "", err
	}
	if !found {
		return "", errors.New("this bucket is not recorded")
	}
	_, err = tx.Exec(ctx, `DELETE FROM bucket_owners WHERE id = $1`, before.id)
	if _, used := database.ForeignKeyViolation(err); used {
		return "", errors.New("a storage has named this bucket, so its record stays")
	}
	if err != nil {
		return "", fault.Wrap("forget the bucket", err)
	}
	return provider + "/" + name + " is forgotten", record(ctx, tx, "bucket.forget", before.orgID, "bucket", &before.id, provider+"/"+name)
}

func showRecords(ctx context.Context, tx pgx.Tx, _ []string) (string, error) {
	rows, err := tx.Query(ctx, `
		SELECT line FROM (
			SELECT 1 AS part, 'address ' || address || ' ' || provider AS line FROM provider_addresses
			UNION ALL SELECT 2, 'bucket ' || provider || ' ' || bucket || ' ' || coalesce(o.slug, 'PBS') || CASE WHEN conflict_since IS NULL THEN '' ELSE ' in conflict' END
				FROM bucket_owners LEFT JOIN organizations o ON o.id = organization_id
			UNION ALL SELECT 3, CASE WHEN EXISTS (SELECT 1 FROM pbs_statement) THEN 'the buckets of PBS are stated' ELSE 'the buckets of PBS are not stated, so no storage can be saved' END
		) every ORDER BY part, line`)
	if err != nil {
		return "", fault.Wrap("read the records", err)
	}
	lines, err := pgx.CollectRows(rows, pgx.RowTo[string])
	return strings.Join(lines, "\n"), fault.Wrap("read the records", err)
}

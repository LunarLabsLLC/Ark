package repositories

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/validate"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/bucket"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/probe"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/s3"
)

type place struct {
	bucket.Place
	owner       string
	region      string
	addressing  string
	reader      *string
	maintenance *string
}

func (p place) storage() s3.Place {
	return s3.Place{Address: p.Address, Bucket: p.Bucket, Region: p.region, Addressing: p.addressing}
}

func placeOf(ctx context.Context, db database.Querier, orgID, storageID, name string) (p place, err error) {
	const current = `(SELECT c.id::text FROM storage_credentials c WHERE c.storage_id = s.id AND c.state = 'current' AND coalesce(c.expires_at > clock_timestamp(), true) AND c.identity = `
	var removed, stopped bool
	err = db.QueryRow(ctx, `
		SELECT s.provider, s.address, b.bucket, s.prefix || $3::text || '/', b.id::text, s.settings ->> 'region', s.settings ->> 'addressing',
			`+current+`'reader'), `+current+`'maintenance'), s.removed_at IS NOT NULL, b.conflict_since IS NOT NULL
		FROM storages s JOIN bucket_owners b ON b.id = s.bucket_owner_id WHERE s.organization_id = $1 AND s.id = $2`, orgID, storageID, name).
		Scan(&p.Provider, &p.Address, &p.Bucket, &p.Prefix, &p.owner, &p.region, &p.addressing, &p.reader, &p.maintenance, &removed, &stopped)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return p, problem.NotFound("storage")
	case err != nil:
		return p, fault.Wrap("read the storage of the repository", err)
	case removed:
		return p, probe.Removed()
	case stopped:
		return p, probe.Stopped()
	}
	return p, nil
}

func (p place) check() error {
	if p.reader == nil || p.maintenance == nil {
		return problem.Conflict("storage_not_tested", "A repository needs a storage whose two credentials passed the last test.")
	}
	if p.addressing != s3.PathStyle {
		return problem.Conflict("addressing_unsupported", "Ark creates repositories only in storages with path addressing.")
	}
	var fields validate.Fields
	p.Check(&fields)
	return fields.Err()
}

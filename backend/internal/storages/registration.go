package storages

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/validate"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/bucket"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/credential"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/probe"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/s3"
	"github.com/LunarLabsLLC/Ark/backend/internal/tenancy"
)

type Ref struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Lookup struct {
	Usable   bool            `json:"usable"`
	UsedBy   *Ref            `json:"used_by"`
	Commands []string        `json:"commands"`
	Policies bucket.Policies `json:"policies"`
}

func (s *Service) LookUp(ctx context.Context, grant authz.Grant, at bucket.Place) (found Lookup, err error) {
	var fields validate.Fields
	at.Check(&fields)
	if err := fields.Err(); err != nil {
		return found, err
	}
	owner, err := ownerOf(ctx, s.pool, grant, at)
	if err != nil && !errors.Is(err, unusable()) {
		return found, err
	}
	if err == nil {
		if found.UsedBy, err = usedBy(ctx, s.pool, owner); err != nil {
			return found, err
		}
	}
	var slug string
	if err := s.pool.QueryRow(ctx, `SELECT slug FROM organizations WHERE id = $1`, grant.OrgID).Scan(&slug); err != nil {
		return found, fault.Wrap("read the organization", err)
	}
	found.Usable, found.Commands, found.Policies = owner != "" && found.UsedBy == nil, bucket.Commands(at, slug), bucket.PoliciesFor(at)
	return found, nil
}

func unusable() error {
	return problem.Conflict("bucket_unusable", "This bucket cannot be used. Ask the operator of this Ark.")
}

func ownerOf(ctx context.Context, db database.Querier, grant authz.Grant, at bucket.Place) (id string, err error) {
	err = db.QueryRow(ctx, `
		SELECT b.id::text FROM bucket_owners b JOIN provider_addresses a ON a.provider = b.provider
		WHERE a.address = $1 AND b.provider = $2 AND b.bucket = $3 AND b.organization_id = $4 AND b.conflict_since IS NULL AND EXISTS (SELECT 1 FROM pbs_statement)`,
		at.Address, at.Provider, at.Bucket, grant.OrgID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", unusable()
	}
	return id, fault.Wrap("look up the bucket", err)
}

func usedBy(ctx context.Context, db database.Querier, owner string) (*Ref, error) {
	rows, err := db.Query(ctx, `SELECT id::text, name FROM storages WHERE bucket_owner_id = $1 AND removed_at IS NULL`, owner)
	if err != nil {
		return nil, fault.Wrap("look for a storage in this bucket", err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowToAddrOfStructByPos[Ref])
	if err != nil || len(found) == 0 {
		return nil, fault.Wrap("look for a storage in this bucket", err)
	}
	return found[0], nil
}

type NewStorage struct {
	Name         string         `json:"name"`
	Provider     string         `json:"provider"`
	Address      string         `json:"address"`
	Bucket       string         `json:"bucket"`
	Prefix       string         `json:"prefix"`
	Region       string         `json:"region"`
	Addressing   string         `json:"addressing"`
	Reader       credential.New `json:"reader"`
	Maintenance  credential.New `json:"maintenance"`
	BypassDenied bool           `json:"bypass_denied"`
}

func checkBypass(fields *validate.Fields, stated bool) {
	if !stated {
		fields.Add("bypass_denied", "must be true: both policies have to deny s3:BypassGovernanceRetention, and Ark cannot test this")
	}
}

func (n *NewStorage) check() (at bucket.Place, err error) {
	var fields validate.Fields
	n.Name = fields.Name("name", n.Name)
	at = bucket.Place{Provider: n.Provider, Address: n.Address, Bucket: n.Bucket, Prefix: n.Prefix}
	at.Check(&fields)
	bucket.CheckRegion(&fields, n.Region)
	if !slices.Contains([]string{s3.PathStyle, s3.VirtualHost}, n.Addressing) {
		fields.Add("addressing", "must be path or virtual_host")
	} else if n.Addressing == s3.VirtualHost && strings.Contains(n.Bucket, ".") {
		fields.Add("addressing", "must be path for a bucket with a dot in its name, because no certificate covers it as a host name")
	}
	n.Reader.Check(&fields, "reader.")
	n.Maintenance.Check(&fields, "maintenance.")
	if n.Reader.AccessKeyID.Reveal() == n.Maintenance.AccessKeyID.Reveal() {
		fields.Add("reader.access_key_id", "must be another key than the one of maintenance; a storage with one key for everything cannot be used")
	}
	checkBypass(&fields, n.BypassDenied)
	return at, fields.Err()
}

func (s *Service) Register(ctx context.Context, grant authz.Grant, in NewStorage) (created Storage, err error) {
	at, err := in.check()
	if err != nil {
		return Storage{}, err
	}
	err = tenancy.Administer(ctx, s.pool, grant, authz.RepositoryManage, func(tx pgx.Tx, grant authz.Grant) error {
		owner, err := ownerOf(ctx, tx, grant, at)
		if err != nil {
			return err
		}
		if used, err := usedBy(ctx, tx, owner); err != nil {
			return err
		} else if used != nil {
			return problem.Conflict("bucket_in_use", "The storage "+used.Name+" already uses this bucket.")
		}
		if err := tenancy.RequireRoom(ctx, tx, maxStorages, "storages in an organization", `storages WHERE organization_id = $1 AND removed_at IS NULL`, grant.OrgID); err != nil {
			return err
		}
		var id string
		if err := tx.QueryRow(ctx, `
			INSERT INTO storages (organization_id, name, address, provider, bucket_owner_id, prefix, settings, created_by) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			RETURNING id::text`, grant.OrgID, in.Name, at.Address, at.Provider, owner, at.Prefix,
			map[string]string{"region": in.Region, "addressing": in.Addressing}, grant.UserID).Scan(&id); err != nil {
			return tenancy.NameTaken(fault.Wrap("add the storage", err))
		}
		for identity, key := range map[string]credential.New{credential.Reader: in.Reader, credential.Maintenance: in.Maintenance} {
			if _, err := credential.Add(ctx, tx, s.vault, grant, id, identity, key); err != nil {
				return err
			}
		}
		if created, err = find(ctx, tx, grant, id); err != nil {
			return err
		}
		return tenancy.Record(ctx, tx, grant, "storage.create", "storage", id, created.Name, map[string]any{
			"provider": created.Provider, "address": created.Address, "bucket": created.Bucket, "prefix": created.Prefix, "bypass_denied": true,
		})
	})
	return created, err
}

type Change struct {
	Name    *string `json:"name,omitzero"`
	Address *string `json:"address,omitzero"`
}

func inUse(ctx context.Context, tx pgx.Tx, grant authz.Grant, id string) (Storage, error) {
	found, err := find(ctx, tx, grant, id)
	if err == nil && found.RemovedAt != nil {
		err = probe.Removed()
	}
	return found, err
}

func (s *Service) Change(ctx context.Context, grant authz.Grant, id string, in Change) (after Storage, err error) {
	var fields validate.Fields
	if in.Name != nil {
		*in.Name = fields.Name("name", *in.Name)
	}
	if in.Address != nil {
		at := bucket.Place{Address: *in.Address}
		at.CheckAddress(&fields)
		*in.Address = at.Address
	}
	if err := fields.Err(); err != nil {
		return Storage{}, err
	}
	err = tenancy.Administer(ctx, s.pool, grant, authz.RepositoryManage, func(tx pgx.Tx, grant authz.Grant) error {
		before, err := inUse(ctx, tx, grant, id)
		if err != nil {
			return err
		}
		if err := probe.Idle(ctx, tx, id); err != nil {
			return err
		}
		if busy, err := hasRepositories(ctx, tx, id, "creating"); err != nil {
			return err
		} else if busy {
			return problem.Conflict("repository_creating", "Ark is creating a repository in this storage. Wait until that has ended.")
		}
		if in.Address != nil && *in.Address != before.Address {
			if err := s.move(ctx, tx, grant, before, *in.Address); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE storages SET name = coalesce($2, name) WHERE id = $1`, id, in.Name); err != nil {
			return tenancy.NameTaken(fault.Wrap("rename the storage", err))
		}
		if after, err = find(ctx, tx, grant, id); err != nil {
			return err
		}
		return tenancy.Record(ctx, tx, grant, "storage.update", "storage", id, after.Name, map[string]any{
			"from": map[string]string{"name": before.Name, "address": before.Address}, "to": map[string]string{"name": after.Name, "address": after.Address},
		})
	})
	return after, err
}

func hasRepositories(ctx context.Context, tx pgx.Tx, storageID string, states ...string) (found bool, err error) {
	err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM repositories WHERE storage_id = $1 AND state = ANY ($2))`, storageID, states).Scan(&found)
	return found, fault.Wrap("look for repositories in the storage", err)
}

func (s *Service) move(ctx context.Context, tx pgx.Tx, grant authz.Grant, before Storage, address string) error {
	if before.State == "stopped" {
		return probe.Stopped()
	}
	if _, err := ownerOf(ctx, tx, grant, bucket.Place{Provider: before.Provider, Address: address, Bucket: before.Bucket}); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE storages SET address = $2, abilities = '{}', abilities_tested_at = NULL WHERE id = $1`, before.ID, address); err != nil {
		return fault.Wrap("change the address of the storage", err)
	}
	return credential.Distrust(ctx, tx, before.ID, credential.Reader, credential.Maintenance)
}

func (s *Service) Remove(ctx context.Context, grant authz.Grant, id string) error {
	return tenancy.Administer(ctx, s.pool, grant, authz.RepositoryManage, func(tx pgx.Tx, grant authz.Grant) error {
		before, err := inUse(ctx, tx, grant, id)
		if err != nil {
			return err
		}
		if kept, err := hasRepositories(ctx, tx, id, "creating", "ready", "failed", "unknown"); err != nil {
			return err
		} else if kept {
			return problem.Conflict("storage_has_repositories", "This storage has a repository. Ark never removes the way to one.")
		}
		if _, err := tx.Exec(ctx, `UPDATE storages SET removed_at = clock_timestamp() WHERE id = $1`, id); err != nil {
			return fault.Wrap("remove the storage", err)
		}
		return tenancy.Record(ctx, tx, grant, "storage.remove", "storage", id, before.Name, map[string]any{"bucket": before.Bucket})
	})
}

type Replacement struct {
	Identity     string         `json:"identity"`
	Key          credential.New `json:"key"`
	BypassDenied bool           `json:"bypass_denied"`
}

func (s *Service) Replace(ctx context.Context, grant authz.Grant, id string, in Replacement) (added credential.Credential, err error) {
	var fields validate.Fields
	if !slices.Contains([]string{credential.Reader, credential.Maintenance}, in.Identity) {
		fields.Add("identity", "must be reader or maintenance")
	}
	in.Key.Check(&fields, "key.")
	checkBypass(&fields, in.BypassDenied)
	if err := fields.Err(); err != nil {
		return added, err
	}
	err = tenancy.Administer(ctx, s.pool, grant, authz.RepositoryManage, func(tx pgx.Tx, grant authz.Grant) error {
		storage, err := inUse(ctx, tx, grant, id)
		if err != nil {
			return err
		}
		if storage.State == "stopped" {
			return probe.Stopped()
		}
		if err := probe.Idle(ctx, tx, id); err != nil {
			return err
		}
		if added, err = credential.Add(ctx, tx, s.vault, grant, id, in.Identity, in.Key); err != nil {
			return err
		}
		return tenancy.Record(ctx, tx, grant, "storage.credential", "storage", id, storage.Name, map[string]any{
			"credential": added.ID, "identity": in.Identity, "expires_at": in.Key.ExpiresAt, "bypass_denied": true,
		})
	})
	return added, err
}

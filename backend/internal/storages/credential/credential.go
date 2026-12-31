package credential

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/paging"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/sealing"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/validate"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/s3"
)

const (
	Reader      = "reader"
	Maintenance = "maintenance"

	longestID     = 128
	longestSecret = 256
	longestToken  = 4096
)

type Credential struct {
	ID        string     `json:"id"`
	Identity  string     `json:"identity"`
	State     string     `json:"state"`
	TestedAt  *time.Time `json:"tested_at"`
	ExpiresAt *time.Time `json:"expires_at"`
	CreatedBy string     `json:"created_by"`
	CreatedAt time.Time  `json:"created_at"`
}

const AsJSON = `jsonb_build_object('id', c.id, 'identity', c.identity, 'state', c.state, 'tested_at', c.tested_at, 'expires_at', c.expires_at,
	'created_by', (SELECT u.name FROM users u WHERE u.id = c.created_by), 'created_at', c.created_at)`

type New struct {
	AccessKeyID     secret.Secret  `json:"access_key_id"`
	SecretAccessKey secret.Secret  `json:"secret_access_key"`
	SessionToken    *secret.Secret `json:"session_token"`
	ExpiresAt       *time.Time     `json:"expires_at"`
}

var (
	idPattern     = regexp.MustCompile(`^[!-+.0-<>-~-]+$`)
	secretPattern = regexp.MustCompile(`^[!-~]+$`)
)

func (n New) Check(fields *validate.Fields, of string) {
	if id := n.AccessKeyID.Reveal(); len(id) > longestID || !idPattern.MatchString(id) {
		fields.Add(of+"access_key_id", "must have 1 to "+strconv.Itoa(longestID)+" printable characters without spaces, commas, slashes and equals signs")
	}
	if value := n.SecretAccessKey.Reveal(); len(value) > longestSecret || !secretPattern.MatchString(value) {
		fields.Add(of+"secret_access_key", "must have 1 to "+strconv.Itoa(longestSecret)+" printable characters without spaces")
	}
	if n.SessionToken != nil {
		if token := n.SessionToken.Reveal(); len(token) > longestToken || !secretPattern.MatchString(token) {
			fields.Add(of+"session_token", "must have 1 to "+strconv.Itoa(longestToken)+" printable characters without spaces")
		}
	}
	if n.ExpiresAt != nil && !n.ExpiresAt.After(time.Now()) {
		fields.Add(of+"expires_at", "must be in the future")
	}
}

type packed struct {
	AccessKeyID     string `json:"access_key_id"`
	SecretAccessKey string `json:"secret_access_key"`
	Session         string `json:"session,omitempty"`
}

func sealedAt(id string) sealing.Place {
	return sealing.Place{Table: "storage_credentials", Column: "sealed_secret", Row: id}
}

func Add(ctx context.Context, tx pgx.Tx, vault *sealing.Vault, grant authz.Grant, storageID, identity string, in New) (added Credential, err error) {
	contents := packed{AccessKeyID: in.AccessKeyID.Reveal(), SecretAccessKey: in.SecretAccessKey.Reveal()}
	if in.SessionToken != nil {
		contents.Session = in.SessionToken.Reveal()
	}
	plain, err := json.Marshal(contents)
	if err != nil {
		return added, fault.New("a storage credential cannot be packed")
	}
	if _, err := tx.Exec(ctx, `UPDATE storage_credentials SET state = 'failed' WHERE storage_id = $1 AND identity = $2 AND state = 'untested'`, storageID, identity); err != nil {
		return added, fault.Wrap("give up the untested credential", err)
	}
	id := uuid.NewString()
	if _, err := tx.Exec(ctx, `
		INSERT INTO storage_credentials (id, organization_id, storage_id, identity, sealed_secret, expires_at, created_by) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		id, grant.OrgID, storageID, identity, vault.Seal(sealedAt(id), secret.New(string(plain))), in.ExpiresAt, grant.UserID); err != nil {
		return added, fault.Wrap("store the credential", err)
	}
	rows, err := tx.Query(ctx, `SELECT `+AsJSON+` FROM storage_credentials c WHERE c.id = $1`, id)
	return database.One(rows, err, pgx.RowTo[Credential], "credential")
}

func Open(ctx context.Context, tx pgx.Tx, vault *sealing.Vault, orgID, id string) (key s3.Key, opened bool, err error) {
	var sealed []byte
	if err := tx.QueryRow(ctx, `SELECT public.open_credential($1, $2)`, id, orgID).Scan(&sealed); err != nil {
		return key, false, fault.Wrap("open the credential of a storage", err)
	}
	if sealed == nil {
		return key, false, nil
	}
	plain, err := vault.Open(sealedAt(id), sealed)
	if err != nil {
		return key, false, fault.New("the credential of a storage cannot be opened")
	}
	var contents packed
	if err := json.Unmarshal([]byte(plain.Reveal()), &contents); err != nil {
		return key, false, fault.New("the credential of a storage cannot be read")
	}
	return s3.Key{
		AccessKeyID: secret.New(contents.AccessKeyID), SecretAccessKey: secret.New(contents.SecretAccessKey), SessionToken: secret.New(contents.Session),
	}, true, nil
}

var ErrClosed = errors.New("the credential cannot be opened")

func With(ctx context.Context, pool *pgxpool.Pool, vault *sealing.Vault, orgID, id string, still func(context.Context, pgx.Tx) error, use func(s3.Key)) error {
	return database.Once(ctx, pool, func(tx pgx.Tx) error {
		key, opened, err := Open(ctx, tx, vault, orgID, id)
		if err != nil {
			return err
		}
		if !opened {
			return ErrClosed
		}
		if err := still(ctx, tx); err != nil {
			return err
		}
		use(key)
		return nil
	})
}

func List(ctx context.Context, db database.Querier, storageID string, page paging.Page) (paging.List[Credential], error) {
	at, id, err := page.After()
	if err != nil {
		return paging.List[Credential]{}, err
	}
	rows, err := db.Query(ctx, `
		SELECT `+AsJSON+` FROM storage_credentials c WHERE c.storage_id = $1 AND ($2::timestamptz IS NULL OR (c.created_at, c.id) < ($2, $3::uuid))
		ORDER BY c.created_at DESC, c.id DESC LIMIT $4`, storageID, at, id, page.Limit+1)
	if err != nil {
		return paging.List[Credential]{}, fault.Wrap("list the credentials of a storage", err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowTo[Credential])
	if err != nil {
		return paging.List[Credential]{}, fault.Wrap("read the credentials of a storage", err)
	}
	return paging.Cut(found, page.Limit, func(c Credential) paging.TimeCursor { return paging.TimeCursor{At: c.CreatedAt, ID: c.ID} }), nil
}

func Distrust(ctx context.Context, tx pgx.Tx, storageID string, identities ...string) error {
	_, err := tx.Exec(ctx, `
		UPDATE storage_credentials c SET state = CASE WHEN newer THEN 'previous' ELSE 'untested' END, tested_at = CASE WHEN newer THEN tested_at END,
			can_write = CASE WHEN newer THEN can_write END, can_delete = CASE WHEN newer THEN can_delete END, can_delete_versions = CASE WHEN newer THEN can_delete_versions END
		FROM (
			SELECT o.id AS old, EXISTS (SELECT 1 FROM storage_credentials n WHERE n.storage_id = o.storage_id AND n.identity = o.identity AND n.state = 'untested') AS newer
			FROM storage_credentials o WHERE o.storage_id = $1 AND o.identity = ANY ($2) AND o.state = 'current'
		) found WHERE c.id = found.old`, storageID, identities)
	return fault.Wrap("take the test back from the credentials", err)
}

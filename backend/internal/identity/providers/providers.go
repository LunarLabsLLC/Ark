package providers

import (
	"context"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LunarLabsLLC/Ark/backend/internal/audit"
	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/account"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/endings"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/openid"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/paging"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/reqctx"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/sealing"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/validate"
	"github.com/LunarLabsLLC/Ark/backend/internal/tenancy"
)

const (
	maxProviders    = 20
	maxClientID     = 255
	maxClientSecret = 1024
	byInvitation    = "invitation"
)

type Provider struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Issuer       string    `json:"issuer"`
	ClientID     string    `json:"client_id"`
	Enabled      bool      `json:"enabled"`
	RedirectURL  string    `json:"redirect_url"`
	Registration string    `json:"registration"`
	Accounts     int       `json:"account_count"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	sealedSecret []byte
}

type Button struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type NewProvider struct {
	Name         string        `json:"name"`
	Issuer       string        `json:"issuer"`
	ClientID     string        `json:"client_id"`
	ClientSecret secret.Secret `json:"client_secret"`
}

type Change struct {
	Name         *string        `json:"name,omitzero"`
	ClientID     *string        `json:"client_id,omitzero"`
	ClientSecret *secret.Secret `json:"client_secret,omitzero"`
	Enabled      *bool          `json:"enabled,omitzero"`
}

type Store struct {
	pool        *pgxpool.Pool
	vault       *sealing.Vault
	client      *openid.Client
	publicURL   string
	passkeyHost string
	log         *slog.Logger
}

func New(pool *pgxpool.Pool, vault *sealing.Vault, client *openid.Client, publicURL, passkeyHost string, log *slog.Logger) *Store {
	return &Store{pool: pool, vault: vault, client: client, publicURL: publicURL, passkeyHost: passkeyHost, log: log}
}

func sealedAt(id string) sealing.Place {
	return sealing.Place{Table: "identity_providers", Column: "sealed_client_secret", Row: id}
}

func NotFound() error {
	return problem.NotFound("sign-in provider")
}

const selectProviders = `
	SELECT p.id::text, p.name, p.issuer, p.client_id, p.enabled, (SELECT count(*) FROM user_identities i WHERE i.provider_id = p.id),
		p.created_at, p.updated_at, p.sealed_client_secret
	FROM identity_providers p `

func (s *Store) scan(row pgx.CollectableRow) (Provider, error) {
	var p Provider
	err := row.Scan(&p.ID, &p.Name, &p.Issuer, &p.ClientID, &p.Enabled, &p.Accounts, &p.CreatedAt, &p.UpdatedAt, &p.sealedSecret)
	p.Registration, p.RedirectURL = byInvitation, s.publicURL+"/api/v1/auth/providers/"+p.ID+"/callback"
	return p, err
}

func (s *Store) List(ctx context.Context) (paging.Whole[Provider], error) {
	rows, err := s.pool.Query(ctx, selectProviders+`ORDER BY p.created_at, p.id`)
	if err != nil {
		return paging.Whole[Provider]{}, fault.Wrap("list the sign-in providers", err)
	}
	found, err := pgx.CollectRows(rows, s.scan)
	return paging.All(found), fault.Wrap("read the sign-in providers", err)
}

func (s *Store) find(ctx context.Context, db database.Querier, id, condition string) (Provider, error) {
	if !validate.UUID(id) {
		return Provider{}, NotFound()
	}
	rows, err := db.Query(ctx, selectProviders+`WHERE p.id = $1 `+condition, id)
	return database.One(rows, err, s.scan, "sign-in provider")
}

func (s *Store) Buttons(ctx context.Context) ([]Button, error) {
	rows, err := s.pool.Query(ctx, `SELECT id::text, name FROM identity_providers WHERE enabled ORDER BY created_at, id`)
	if err != nil {
		return nil, fault.Wrap("list the enabled sign-in providers", err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Button])
	return append([]Button{}, found...), fault.Wrap("read the enabled sign-in providers", err)
}

func (s *Store) Open(ctx context.Context, id string) (Provider, openid.Provider, error) {
	p, err := s.find(ctx, s.pool, id, "AND p.enabled")
	if err != nil {
		return p, openid.Provider{}, err
	}
	opened, err := s.open(p)
	return p, opened, err
}

func (s *Store) open(p Provider) (openid.Provider, error) {
	clientSecret, err := s.vault.Open(sealedAt(p.ID), p.sealedSecret)
	if err != nil {
		return openid.Provider{}, fault.New("the client secret of a sign-in provider cannot be opened")
	}
	return openid.Provider{Issuer: p.Issuer, ClientID: p.ClientID, ClientSecret: clientSecret, RedirectURL: p.RedirectURL}, nil
}

func KeepOpen(ctx context.Context, tx pgx.Tx, id string) error {
	held, err := tx.Exec(ctx, `SELECT 1 FROM identity_providers WHERE id = $1 AND enabled FOR SHARE`, id)
	if err != nil {
		return fault.Wrap("lock the sign-in provider", err)
	}
	if held.RowsAffected() == 0 {
		return NotFound()
	}
	return nil
}

func KeepUnchanged(ctx context.Context, tx pgx.Tx, p Provider) (unchanged bool, err error) {
	if err := KeepOpen(ctx, tx, p.ID); err != nil {
		return false, err
	}
	err = tx.QueryRow(ctx, `SELECT client_id = $2 AND sealed_client_secret = $3 FROM identity_providers WHERE id = $1`, p.ID, p.ClientID, p.sealedSecret).Scan(&unchanged)
	return unchanged, fault.Wrap("compare the sign-in provider", err)
}

var printable = regexp.MustCompile(`^[\x21-\x7e]+$`)

func checkPrintable(fields *validate.Fields, name, value string, longest int) {
	if len(value) > longest || !printable.MatchString(value) {
		fields.Add(name, "must have 1 to "+strconv.Itoa(longest)+" printable characters without spaces")
	}
}

func (s *Store) Create(ctx context.Context, principal authz.Principal, in NewProvider) (created Provider, err error) {
	var fields validate.Fields
	in.Name = fields.Name("name", in.Name)
	if !openid.ValidIssuer(in.Issuer) {
		fields.Add("issuer", "must be the https address of the provider, without a query")
	}
	checkPrintable(&fields, "client_id", in.ClientID, maxClientID)
	checkPrintable(&fields, "client_secret", in.ClientSecret.Reveal(), maxClientSecret)
	if err := fields.Err(); err != nil {
		return Provider{}, err
	}
	err = account.EditOwn(ctx, s.pool, principal, func(tx pgx.Tx, _ account.Account) error {
		if err := tenancy.RequireRoomInInstance(ctx, tx, maxProviders, "sign-in providers", `identity_providers`); err != nil {
			return err
		}
		id := uuid.NewString()
		if _, err := tx.Exec(ctx, `INSERT INTO identity_providers (id, name, issuer, client_id, sealed_client_secret) VALUES ($1, $2, $3, $4, $5)`,
			id, in.Name, in.Issuer, in.ClientID, s.vault.Seal(sealedAt(id), in.ClientSecret)); err != nil {
			return fault.Wrap("add the sign-in provider", err)
		}
		if created, err = s.find(ctx, tx, id, ""); err != nil {
			return err
		}
		return record(ctx, tx, "sign_in_provider.create", created, map[string]any{"issuer": created.Issuer, "client_id": created.ClientID})
	})
	if constraint, _ := database.UniqueViolation(err); constraint == "identity_providers_issuer_key" {
		return Provider{}, problem.Conflict("provider_exists", "A sign-in provider with this issuer already exists.")
	}
	return created, err
}

func (s *Store) Update(ctx context.Context, principal authz.Principal, id string, change Change) (after Provider, err error) {
	var fields validate.Fields
	if change.Name != nil {
		*change.Name = fields.Name("name", *change.Name)
	}
	if change.ClientID != nil {
		checkPrintable(&fields, "client_id", *change.ClientID, maxClientID)
	}
	if change.ClientSecret != nil {
		checkPrintable(&fields, "client_secret", change.ClientSecret.Reveal(), maxClientSecret)
	}
	if err := fields.Err(); err != nil {
		return Provider{}, err
	}
	err = account.EditOwn(ctx, s.pool, principal, func(tx pgx.Tx, _ account.Account) error {
		before, err := s.find(ctx, tx, id, "FOR UPDATE")
		if err != nil {
			return err
		}
		if before.Enabled && change.Enabled != nil && !*change.Enabled {
			if err := s.keepsAWayIn(ctx, tx, principal, before.ID); err != nil {
				return err
			}
			if err := endSignIns(ctx, tx, before.ID, nil); err != nil {
				return err
			}
		} else if change.ClientSecret != nil || change.ClientID != nil && *change.ClientID != before.ClientID {
			if err := endSignIns(ctx, tx, before.ID, &principal.SessionID); err != nil {
				return err
			}
		}
		var sealed []byte
		if change.ClientSecret != nil {
			sealed = s.vault.Seal(sealedAt(before.ID), *change.ClientSecret)
		}
		if _, err := tx.Exec(ctx, `
			UPDATE identity_providers SET name = coalesce($2, name), client_id = coalesce($3, client_id),
				sealed_client_secret = coalesce($4, sealed_client_secret), enabled = coalesce($5, enabled), updated_at = now()
			WHERE id = $1`, before.ID, change.Name, change.ClientID, sealed, change.Enabled); err != nil {
			return fault.Wrap("change the sign-in provider", err)
		}
		if after, err = s.find(ctx, tx, before.ID, ""); err != nil {
			return err
		}
		return record(ctx, tx, "sign_in_provider.update", after, map[string]any{
			"from": before.Name, "client_id": after.ClientID, "enabled": after.Enabled, "client_secret_changed": sealed != nil,
		})
	})
	return after, err
}

func (s *Store) Delete(ctx context.Context, principal authz.Principal, id string) error {
	return account.EditOwn(ctx, s.pool, principal, func(tx pgx.Tx, _ account.Account) error {
		p, err := s.find(ctx, tx, id, "FOR UPDATE")
		if err != nil {
			return err
		}
		if err := s.keepsAWayIn(ctx, tx, principal, p.ID); err != nil {
			return err
		}
		if err := s.nobodyNeeds(ctx, tx, p.ID); err != nil {
			return err
		}
		if err := endSignIns(ctx, tx, p.ID, nil); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM identity_providers WHERE id = $1`, p.ID); err != nil {
			return fault.Wrap("remove the sign-in provider", err)
		}
		return record(ctx, tx, "sign_in_provider.delete", p, map[string]any{"issuer": p.Issuer, "accounts": p.Accounts})
	})
}

func (s *Store) keepsAWayIn(ctx context.Context, tx pgx.Tx, principal authz.Principal, id string) error {
	var alternative bool
	if err := tx.QueryRow(ctx, `SELECT can_sign_in_without($1, $2, $3)`, principal.UserID, id, s.passkeyHost).Scan(&alternative); err != nil {
		return fault.Wrap("look for another way to sign in", err)
	}
	if !alternative {
		return account.OnlyWayIn()
	}
	return nil
}

func (s *Store) nobodyNeeds(ctx context.Context, tx pgx.Tx, id string) error {
	if _, err := tx.Exec(ctx, `
		SELECT 1 FROM users WHERE id IN (SELECT user_id FROM user_identities WHERE provider_id = $1) ORDER BY id FOR UPDATE`, id); err != nil {
		return fault.Wrap("lock the accounts of the provider", err)
	}
	var needed bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM user_identities WHERE provider_id = $1 AND NOT can_sign_in_without(user_id, $1, $2))`,
		id, s.passkeyHost).Scan(&needed); err != nil {
		return fault.Wrap("look for accounts that need the provider", err)
	}
	if needed {
		return problem.Conflict("provider_needed", "For at least one account this provider is the only way to sign in. Disable it instead, or ask these people to add a password or a passkey first.")
	}
	return nil
}

func endSignIns(ctx context.Context, tx pgx.Tx, id string, exceptSessionID *string) error {
	if _, err := endings.Sessions(ctx, tx, `provider_id = $1 AND id IS DISTINCT FROM $2`, id, exceptSessionID); err != nil {
		return err
	}
	return endings.Attempts(ctx, tx, "", `provider_id = $1`, id)
}

func (s *Store) Test(ctx context.Context, principal authz.Principal, id string) error {
	p, err := s.find(ctx, s.pool, id, "")
	if err != nil {
		return err
	}
	opened, err := s.open(p)
	if err != nil {
		return err
	}
	failure := s.client.Test(ctx, opened)
	if err := account.EditOwn(ctx, s.pool, principal, func(tx pgx.Tx, _ account.Account) error {
		return record(ctx, tx, "sign_in_provider.test", p, map[string]any{"passed": failure == nil})
	}); err != nil {
		return err
	}
	if failure != nil {
		return s.Unavailable(ctx, p.ID, failure)
	}
	return nil
}

func (s *Store) Unavailable(ctx context.Context, id string, cause error) error {
	s.log.WarnContext(ctx, "a sign-in provider did not answer as expected", "request_id", reqctx.From(ctx).RequestID, "provider_id", id, "cause", fault.Describe(cause))
	return problem.New(http.StatusBadGateway, "connection_failed", "Ark could not connect, or the answer was not usable. The operator finds the reason in the log of the server.")
}

func record(ctx context.Context, tx pgx.Tx, action string, p Provider, details map[string]any) error {
	return audit.Record(ctx, tx, audit.Entry{Action: action, Target: audit.Target{Type: "sign_in_provider", ID: &p.ID, Name: p.Name}, Details: details})
}

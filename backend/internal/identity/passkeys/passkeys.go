package passkeys

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/account"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/twostep"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/reqctx"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/validate"
	"github.com/LunarLabsLLC/Ark/backend/internal/tenancy"
)

const (
	challengeLifetime = 5 * time.Minute
	maxPasskeys       = 20
)

type Passkey struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
}

type Store struct {
	pool  *pgxpool.Pool
	host  string
	party *webauthn.WebAuthn
	log   *slog.Logger
}

func New(pool *pgxpool.Pool, publicURL *url.URL, log *slog.Logger) (*Store, error) {
	s := &Store{pool: pool, log: log}
	host := publicURL.Hostname()
	if !usable(host) {
		return s, nil
	}
	limit := webauthn.TimeoutConfig{Enforce: true, Timeout: challengeLifetime, TimeoutUVD: challengeLifetime}
	party, err := webauthn.New(&webauthn.Config{
		RPID: host, RPDisplayName: "Ark", RPOrigins: []string{publicURL.String()},
		AttestationPreference: protocol.PreferNoAttestation,
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			ResidentKey: protocol.ResidentKeyRequirementRequired, RequireResidentKey: protocol.ResidentKeyRequired(), UserVerification: protocol.VerificationRequired,
		},
		Timeouts: webauthn.TimeoutsConfig{Login: limit, Registration: limit},
	})
	if err != nil {
		return nil, fault.Wrap("set up passkeys", err)
	}
	s.host, s.party = host, party
	return s, nil
}

func usable(host string) bool {
	return net.ParseIP(host) == nil && protocol.ValidateRPID(host) == nil
}

func (s *Store) Available() bool { return s.party != nil }

func (s *Store) Host() string { return s.host }

func (s *Store) mustWork() error {
	if s.Available() {
		return nil
	}
	return problem.Conflict("passkeys_unavailable", "Passkeys need a host name in the address of this Ark.")
}

type holder struct {
	id          uuid.UUID
	email, name string
	credentials []webauthn.Credential
}

func (h *holder) WebAuthnID() []byte                         { return h.id[:] }
func (h *holder) WebAuthnName() string                       { return h.email }
func (h *holder) WebAuthnDisplayName() string                { return h.name }
func (h *holder) WebAuthnCredentials() []webauthn.Credential { return h.credentials }

func (s *Store) holderOf(ctx context.Context, db database.Querier, userID string) (*holder, error) {
	var h holder
	if err := db.QueryRow(ctx, `SELECT id, email, name FROM users WHERE id = $1`, userID).Scan(&h.id, &h.email, &h.name); err != nil {
		return nil, fault.Wrap("read the owner of a passkey", err)
	}
	rows, err := db.Query(ctx, `
		SELECT credential_id, public_key, flags, sign_count, transports FROM passkeys WHERE user_id = $1 AND host = $2 ORDER BY created_at, id`, h.id, s.host)
	if err != nil {
		return nil, fault.Wrap("read passkeys", err)
	}
	h.credentials, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (webauthn.Credential, error) {
		var c webauthn.Credential
		var flags uint8
		err := row.Scan(&c.ID, &c.PublicKey, &flags, &c.Authenticator.SignCount, &c.Transport)
		c.Flags = webauthn.NewCredentialFlags(protocol.AuthenticatorFlags(flags))
		return c, err
	})
	return &h, fault.Wrap("read passkeys", err)
}

func (s *Store) List(ctx context.Context, userID string) ([]Passkey, error) {
	rows, err := s.pool.Query(ctx, `SELECT id::text, name, created_at, last_used_at FROM passkeys WHERE user_id = $1 ORDER BY created_at, id`, userID)
	if err != nil {
		return nil, fault.Wrap("list passkeys", err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Passkey])
	return append([]Passkey{}, found...), fault.Wrap("read passkeys", err)
}

func (s *Store) StartAdding(ctx context.Context, principal authz.Principal) (options any, err error) {
	if err := s.mustWork(); err != nil {
		return nil, err
	}
	err = account.Edit(ctx, s.pool, principal, "passkey.start", func(tx pgx.Tx, a account.Account) (map[string]any, error) {
		owner, err := s.holderOf(ctx, tx, a.ID)
		if err != nil {
			return nil, err
		}
		held := make([]protocol.CredentialDescriptor, len(owner.credentials))
		for i := range owner.credentials {
			held[i] = owner.credentials[i].Descriptor()
		}
		creation, ceremony, err := s.party.BeginRegistration(owner, webauthn.WithExclusions(held))
		if err != nil {
			return nil, fault.Wrap("begin to add a passkey", err)
		}
		options = creation.Response
		_, err = tx.Exec(ctx, `
			INSERT INTO sign_in_method_setups (session_id, method, ceremony, expires_at) VALUES ($1, $2, $3, $4)
			ON CONFLICT (session_id, method) DO UPDATE SET ceremony = EXCLUDED.ceremony, expires_at = EXCLUDED.expires_at`,
			principal.SessionID, twostep.Passkey, ceremony, ceremony.Expires)
		return nil, fault.Wrap("keep the challenge for a passkey", err)
	})
	return options, err
}

func (s *Store) Add(ctx context.Context, principal authz.Principal, name string, answer json.RawMessage) (codes []string, err error) {
	var fields validate.Fields
	name = fields.Name("name", name)
	if err := fields.Err(); err != nil {
		return nil, err
	}
	if err := s.mustWork(); err != nil {
		return nil, err
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(answer)
	if err != nil {
		return nil, unreadable()
	}
	var ceremony webauthn.SessionData
	err = s.pool.QueryRow(ctx, `DELETE FROM sign_in_method_setups WHERE session_id = $1 AND method = $2 AND expires_at > now() RETURNING ceremony`,
		principal.SessionID, twostep.Passkey).Scan(&ceremony)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, twostep.SetupStopped()
	}
	if err != nil {
		return nil, fault.Wrap("read the challenge for a passkey", err)
	}
	err = account.EditSignIn(ctx, s.pool, principal, s.host, "passkey.add", func(tx pgx.Tx, a account.Account) (map[string]any, error) {
		owner, err := s.holderOf(ctx, tx, a.ID)
		if err != nil {
			return nil, err
		}
		created, err := s.party.CreateCredential(owner, ceremony, parsed)
		if err != nil {
			s.log.WarnContext(ctx, "a new passkey was refused", "request_id", reqctx.From(ctx).RequestID, "cause", fault.Describe(err))
			return nil, problem.FailedProof("credential", "did not prove itself")
		}
		if err := tenancy.RequireRoom(ctx, tx, maxPasskeys, "passkeys of one account", `passkeys WHERE user_id = $1`, a.ID); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO passkeys (user_id, host, credential_id, public_key, flags, sign_count, transports, name) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
			a.ID, s.host, created.ID, created.PublicKey, uint8(created.Flags.ProtocolValue()), created.Authenticator.SignCount,
			append([]protocol.AuthenticatorTransport{}, created.Transport...), name); err != nil {
			return nil, fault.Wrap("save the passkey", err)
		}
		codes, err = twostep.FirstRecoveryCodes(ctx, tx, a)
		return map[string]any{"name": name}, err
	})
	if constraint, _ := database.UniqueViolation(err); constraint == "passkeys_credential_id_key" {
		return nil, problem.Conflict("passkey_exists", "This passkey is already on an account.")
	}
	return codes, err
}

func (s *Store) Rename(ctx context.Context, principal authz.Principal, passkeyID, name string) error {
	var fields validate.Fields
	name = fields.Name("name", name)
	if err := fields.Err(); err != nil {
		return err
	}
	return account.Edit(ctx, s.pool, principal, "passkey.update", func(tx pgx.Tx, a account.Account) (map[string]any, error) {
		return s.one(ctx, tx, `UPDATE passkeys SET name = $3 WHERE user_id = $1 AND id = $2 RETURNING name`, a.ID, passkeyID, name)
	})
}

func (s *Store) Remove(ctx context.Context, principal authz.Principal, passkeyID string) error {
	return account.EditSignIn(ctx, s.pool, principal, s.host, "passkey.remove", func(tx pgx.Tx, a account.Account) (map[string]any, error) {
		details, err := s.one(ctx, tx, `DELETE FROM passkeys WHERE user_id = $1 AND id = $2 RETURNING name`, a.ID, passkeyID)
		if err != nil {
			return nil, err
		}
		return details, twostep.EndRecoveryCodesOfOneStep(ctx, tx, a)
	})
}

func (s *Store) one(ctx context.Context, tx pgx.Tx, statement, userID, passkeyID string, more ...any) (map[string]any, error) {
	if !validate.UUID(passkeyID) {
		return nil, problem.NotFound("passkey")
	}
	var name string
	err := tx.QueryRow(ctx, statement, append([]any{userID, passkeyID}, more...)...).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, problem.NotFound("passkey")
	}
	return map[string]any{"passkey_id": passkeyID, "name": name}, fault.Wrap("change the passkey", err)
}

func (s *Store) Challenge(ctx context.Context, userID *string) (options any, ceremony *webauthn.SessionData, err error) {
	if err := s.mustWork(); err != nil {
		return nil, nil, err
	}
	var assertion *protocol.CredentialAssertion
	if userID == nil {
		assertion, ceremony, err = s.party.BeginDiscoverableLogin()
	} else {
		owner, readErr := s.holderOf(ctx, s.pool, *userID)
		if readErr != nil {
			return nil, nil, readErr
		}
		if len(owner.credentials) == 0 {
			return nil, nil, problem.Conflict("passkeys_unavailable", "This account has no passkey.")
		}
		assertion, ceremony, err = s.party.BeginLogin(owner)
	}
	if err != nil {
		return nil, nil, fault.Wrap("begin a sign-in with a passkey", err)
	}
	return assertion.Response, ceremony, nil
}

func Read(answer json.RawMessage) (*protocol.ParsedCredentialAssertionData, error) {
	parsed, err := protocol.ParseCredentialRequestResponseBytes(answer)
	if err != nil {
		return nil, unreadable()
	}
	return parsed, nil
}

func unreadable() error {
	return problem.InvalidField("credential", "is not the answer of a passkey")
}

func refused() error {
	return problem.New(http.StatusUnauthorized, "passkey_refused", "That passkey did not work. Try again, or sign in another way.")
}

func (s *Store) Verify(ctx context.Context, tx pgx.Tx, ceremony webauthn.SessionData, answer *protocol.ParsedCredentialAssertionData) (userID string, err error) {
	if err := s.mustWork(); err != nil {
		return "", err
	}
	const find = `SELECT id::text, user_id::text FROM passkeys WHERE credential_id = $1 AND host = $2`
	var passkeyID string
	err = tx.QueryRow(ctx, find, answer.RawID, s.host).Scan(&passkeyID, &userID)
	if err == nil {
		if err := account.Hold(ctx, tx, userID); err != nil {
			return "", err
		}
		err = tx.QueryRow(ctx, find+` FOR UPDATE`, answer.RawID, s.host).Scan(&passkeyID, &userID)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return "", refused()
	}
	if err != nil {
		return "", fault.Wrap("find the passkey", err)
	}
	owner, err := s.holderOf(ctx, tx, userID)
	if err != nil {
		return "", err
	}
	var proved *webauthn.Credential
	if len(ceremony.UserID) == 0 {
		_, proved, err = s.party.ValidatePasskeyLogin(func(_, _ []byte) (webauthn.User, error) { return owner, nil }, ceremony, answer)
	} else {
		proved, err = s.party.ValidateLogin(owner, ceremony, answer)
	}
	if err == nil && proved.Authenticator.CloneWarning {
		err = fault.New("the counter of the passkey did not advance, so it may have been copied")
	}
	if err != nil {
		s.log.WarnContext(ctx, "a passkey was refused", "request_id", reqctx.From(ctx).RequestID, "passkey_id", passkeyID, "cause", fault.Describe(err))
		return userID, refused()
	}
	_, err = tx.Exec(ctx, `UPDATE passkeys SET sign_count = $2, flags = $3, last_used_at = now() WHERE id = $1`,
		passkeyID, proved.Authenticator.SignCount, uint8(proved.Flags.ProtocolValue()))
	return userID, fault.Wrap("record the use of a passkey", err)
}

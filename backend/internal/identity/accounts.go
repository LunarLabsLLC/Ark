package identity

import (
	"context"
	"crypto/subtle"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/account"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/limits"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/openid"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/passkeys"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/password"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/providers"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/sessions"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/twostep"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/token"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/validate"
	"github.com/LunarLabsLLC/Ark/backend/internal/tenancy"
)

type Service struct {
	Sessions  *sessions.Store
	Providers *providers.Store
	TwoStep   *twostep.Store
	Passkeys  *passkeys.Store
	Limits    *limits.SignIns

	pool        *pgxpool.Pool
	hasher      *password.Hasher
	openid      *openid.Client
	setupSecret secret.Secret
	log         *slog.Logger
}

func New(pool *pgxpool.Pool, setupSecret secret.Secret, client *openid.Client, store *providers.Store, twoStep *twostep.Store, keys *passkeys.Store, log *slog.Logger) *Service {
	return &Service{
		Sessions: sessions.NewStore(pool), Providers: store, TwoStep: twoStep, Passkeys: keys, Limits: limits.New(pool),
		pool: pool, hasher: password.NewHasher(), openid: client, setupSecret: setupSecret, log: log,
	}
}

func (s *Service) SetupOpen(ctx context.Context) (open bool, err error) {
	err = s.pool.QueryRow(ctx, `SELECT setup_closed_at IS NULL FROM instance`).Scan(&open)
	return open, fault.Wrap("read the instance", err)
}

type Claim struct {
	Secret   secret.Secret `json:"secret"`
	Email    string        `json:"email"`
	Name     string        `json:"name"`
	Password secret.Secret `json:"password"`
}

func alreadySetUp() error {
	return problem.Conflict("already_set_up", "This Ark was already set up. Sign in instead.")
}

func (s *Service) SetUp(ctx context.Context, read func() (Claim, error), replaces secret.Secret) (in SignIn, err error) {
	open, err := s.SetupOpen(ctx)
	if err != nil {
		return SignIn{}, err
	}
	if !open {
		return SignIn{}, alreadySetUp()
	}
	claim, err := read()
	if err != nil {
		return SignIn{}, err
	}
	guess, err := s.Limits.Guess(ctx, limits.Setup, "")
	if err != nil {
		return SignIn{}, err
	}
	defer func() { err = s.conclude(ctx, guess, "instance.set_up", account.Account{}, err) }()
	expected := s.setupSecret.Reveal()
	if subtle.ConstantTimeCompare(token.Hash(claim.Secret.Reveal()), token.Hash(expected)) != 1 || expected == "" {
		return SignIn{}, problem.Forbidden("setup_refused", "The setup secret was not accepted. The operator of this server has it, or has to set one first.")
	}
	var fields validate.Fields
	person := newAccount{email: fields.Email("email", claim.Email), name: fields.Name("name", claim.Name), administrator: true}
	if person.passwordHash, err = s.newPassword(ctx, &fields, "password", claim.Password); err != nil {
		return SignIn{}, err
	}
	err = database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		closed, err := tx.Exec(ctx, `UPDATE instance SET setup_closed_at = now() WHERE setup_closed_at IS NULL`)
		if err != nil {
			return fault.Wrap("close the setup", err)
		}
		if closed.RowsAffected() == 0 {
			return alreadySetUp()
		}
		in, err = s.register(ctx, tx, person, "instance.set_up", arrival{method: methodPassword, replaces: replaces})
		return err
	})
	return in, err
}

const passwordRule = "must have at least 12 characters and at most 256 bytes"

func (s *Service) newPassword(ctx context.Context, fields *validate.Fields, field string, value secret.Secret) (*string, error) {
	if !password.Acceptable(value.Reveal()) {
		fields.Add(field, passwordRule)
	}
	if err := fields.Err(); err != nil {
		return nil, err
	}
	hash, err := s.hasher.Hash(ctx, value.Reveal())
	return &hash, err
}

type newAccount struct {
	email         string
	name          string
	passwordHash  *string
	administrator bool
}

func emailTaken() error {
	return problem.Conflict("email_taken", "An account with this email address already exists. Sign in to accept the invitation.")
}

func (s *Service) register(ctx context.Context, tx pgx.Tx, person newAccount, action string, by arrival) (SignIn, error) {
	var id string
	err := tx.QueryRow(ctx, `
		INSERT INTO users (email, name, password_hash, password_changed_at, instance_admin)
		VALUES ($1, $2, $3, CASE WHEN $3::text IS NOT NULL THEN now() END, $4) RETURNING id::text`,
		person.email, person.name, person.passwordHash, person.administrator).Scan(&id)
	if constraint, _ := database.UniqueViolation(err); constraint == "users_email_key" {
		return SignIn{}, emailTaken()
	}
	if err != nil {
		return SignIn{}, fault.Wrap("create the account", err)
	}
	created, err := account.Read(ctx, tx, id)
	if err != nil {
		return SignIn{}, err
	}
	if err := created.Record(ctx, tx, action, by.describe()); err != nil {
		return SignIn{}, err
	}
	return s.arrive(ctx, tx, created, by)
}

func (s *Service) PreviewInvitation(ctx context.Context, invitation secret.Secret) (tenancy.Offer, error) {
	if err := s.Limits.Allow(ctx, limits.Invitation); err != nil {
		return tenancy.Offer{}, err
	}
	return tenancy.FindOffer(ctx, s.pool, token.Hash(invitation.Reveal()))
}

func (s *Service) Register(ctx context.Context, invitation secret.Secret, name string, value, replaces secret.Secret) (in SignIn, err error) {
	guess, err := s.Limits.Guess(ctx, limits.Invitation, "")
	if err != nil {
		return SignIn{}, err
	}
	defer func() { err = s.conclude(ctx, guess, "account.create", account.Account{}, err) }()
	invited := token.Hash(invitation.Reveal())
	offer, err := tenancy.FindOffer(ctx, s.pool, invited)
	if err != nil {
		return SignIn{}, err
	}
	var fields validate.Fields
	person := newAccount{email: offer.Email, name: fields.Name("name", name)}
	if person.passwordHash, err = s.newPassword(ctx, &fields, "password", value); err != nil {
		return SignIn{}, err
	}
	err = database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		in, err = s.register(ctx, tx, person, "account.create", arrival{method: methodPassword, replaces: replaces, invitation: invited})
		return err
	})
	return in, err
}

func (s *Service) Rename(ctx context.Context, principal authz.Principal, name string) (account.Account, error) {
	var fields validate.Fields
	name = fields.Name("name", name)
	if err := fields.Err(); err != nil {
		return account.Account{}, err
	}
	if err := account.Edit(ctx, s.pool, principal, "account.update", func(tx pgx.Tx, a account.Account) (map[string]any, error) {
		_, err := tx.Exec(ctx, `UPDATE users SET name = $2 WHERE id = $1`, a.ID, name)
		return map[string]any{"from": a.Name, "to": name}, fault.Wrap("rename the account", err)
	}); err != nil {
		return account.Account{}, err
	}
	return account.Read(ctx, s.pool, principal.UserID)
}

func (s *Service) Account(ctx context.Context, principal authz.Principal) (account.Account, error) {
	return account.Read(ctx, s.pool, principal.UserID)
}

func (s *Service) ChangePassword(ctx context.Context, principal authz.Principal, current, next secret.Secret) error {
	guess, err := s.Limits.Guess(ctx, limits.Confirmation, principal.SessionID)
	if err != nil {
		return err
	}
	wrong := false
	defer func() {
		if !wrong {
			s.giveBack(ctx, guess)
		}
	}()
	var stored *string
	if err := s.pool.QueryRow(ctx, `SELECT password_hash FROM users WHERE id = $1`, principal.UserID).Scan(&stored); err != nil {
		return fault.Wrap("read the password", err)
	}
	if stored != nil {
		valid, err := s.hasher.Verify(ctx, stored, current.Reveal())
		if err != nil {
			return err
		}
		if wrong = !valid; wrong {
			return problem.FailedProof("current_password", "is wrong")
		}
	}
	hash, err := s.newPassword(ctx, &validate.Fields{}, "new_password", next)
	if err != nil {
		return err
	}
	return account.EditSignIn(ctx, s.pool, principal, s.Passkeys.Host(), "account.password_change", func(tx pgx.Tx, a account.Account) (map[string]any, error) {
		changed, err := tx.Exec(ctx, `UPDATE users SET password_hash = $2, password_changed_at = now() WHERE id = $1 AND password_hash IS NOT DISTINCT FROM $3`,
			a.ID, hash, stored)
		if err != nil {
			return nil, fault.Wrap("change the password", err)
		}
		if changed.RowsAffected() == 0 {
			return nil, problem.Conflict("password_changed_elsewhere", "The password was changed by another request.")
		}
		return map[string]any{"first_password": stored == nil}, nil
	})
}

func normalEmail(reported string) string {
	var fields validate.Fields
	email := fields.Email("email", reported)
	if fields.Err() != nil {
		return ""
	}
	return email
}

func displayName(reported string) string {
	const longest = 100
	name := []rune(strings.TrimSpace(strings.Map(printed, reported)))
	return strings.TrimSpace(string(name[:min(len(name), longest)]))
}

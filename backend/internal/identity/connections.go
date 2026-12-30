package identity

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/account"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/passkeys"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/providers"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/validate"
)

type link struct {
	providerID   string
	providerName string
	subject      string
	email        string
}

func connectedElsewhere() error {
	return problem.Conflict("provider_connected_elsewhere", "That sign-in is connected to another account.")
}

func alreadyConnected() error {
	return problem.Conflict("provider_already_connected", "This account is already connected to a sign-in at this provider.")
}

func connect(ctx context.Context, tx pgx.Tx, a account.Account, l link) error {
	_, err := tx.Exec(ctx, `INSERT INTO user_identities (provider_id, subject, user_id, email, last_used_at) VALUES ($1, $2, $3, $4, now())`,
		l.providerID, l.subject, a.ID, l.email)
	switch constraint, _ := database.UniqueViolation(err); {
	case constraint == "user_identities_pkey":
		return connectedElsewhere()
	case constraint == "user_identities_one_per_provider":
		return alreadyConnected()
	case err != nil:
		return fault.Wrap("connect the sign-in provider", err)
	}
	return a.Record(ctx, tx, actionConnect, l.describe())
}

func (l link) describe() map[string]any {
	return map[string]any{"provider_id": l.providerID, "provider": l.providerName, "signed_in_as": l.email}
}

func (s *Service) StartConnecting(ctx context.Context, principal authz.Principal, providerID string) (string, NewAttempt, error) {
	if !validate.UUID(providerID) {
		return "", NewAttempt{}, providers.NotFound()
	}
	var connected bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM user_identities WHERE user_id = $1 AND provider_id = $2)`,
		principal.UserID, providerID).Scan(&connected); err != nil {
		return "", NewAttempt{}, fault.Wrap("look for the connected provider", err)
	}
	if connected {
		return "", NewAttempt{}, alreadyConnected()
	}
	return s.leaveForProvider(ctx, providerID, func(insert insertion) error {
		return account.Edit(ctx, s.pool, principal, "account.provider_connect_start", func(tx pgx.Tx, _ account.Account) (map[string]any, error) {
			return map[string]any{"provider_id": providerID}, insert(tx, &principal.SessionID, true, nil, nil)
		})
	})
}

func (s *Service) Disconnect(ctx context.Context, principal authz.Principal, providerID string) error {
	if !validate.UUID(providerID) {
		return providers.NotFound()
	}
	return account.EditSignIn(ctx, s.pool, principal, s.Passkeys.Host(), "account.provider_disconnect", func(tx pgx.Tx, a account.Account) (map[string]any, error) {
		removed := link{providerID: providerID}
		err := tx.QueryRow(ctx, `
			DELETE FROM user_identities i USING identity_providers p WHERE p.id = i.provider_id AND i.user_id = $1 AND i.provider_id = $2 RETURNING p.name, i.email`,
			a.ID, providerID).Scan(&removed.providerName, &removed.email)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, providers.NotFound()
		}
		return removed.describe(), fault.Wrap("disconnect the sign-in provider", err)
	})
}

type SignInMethods struct {
	PasswordChangedAt *time.Time         `json:"password_changed_at"`
	Providers         []Connection       `json:"providers"`
	AuthenticatorApp  *AuthenticatorApp  `json:"authenticator_app"`
	PasskeysAvailable bool               `json:"passkeys_available"`
	Passkeys          []passkeys.Passkey `json:"passkeys"`
	RecoveryCodesLeft int                `json:"recovery_codes_left"`
}

type Connection struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Enabled     bool       `json:"enabled"`
	Email       *string    `json:"email"`
	ConnectedAt *time.Time `json:"connected_at"`
	LastUsedAt  *time.Time `json:"last_used_at"`
}

type AuthenticatorApp struct {
	AddedAt    time.Time  `json:"added_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
}

func (s *Service) SignInMethods(ctx context.Context, principal authz.Principal) (SignInMethods, error) {
	m := SignInMethods{PasskeysAvailable: s.Passkeys.Available()}
	var added, used *time.Time
	err := s.pool.QueryRow(ctx, `
		SELECT u.password_changed_at, a.created_at, a.last_used_at, (SELECT count(*) FROM recovery_codes c WHERE c.user_id = u.id AND c.used_at IS NULL)
		FROM users u LEFT JOIN authenticator_apps a ON a.user_id = u.id WHERE u.id = $1`, principal.UserID).
		Scan(&m.PasswordChangedAt, &added, &used, &m.RecoveryCodesLeft)
	if err != nil {
		return SignInMethods{}, fault.Wrap("read the sign-in methods", err)
	}
	if added != nil {
		m.AuthenticatorApp = &AuthenticatorApp{AddedAt: *added, LastUsedAt: used}
	}
	rows, err := s.pool.Query(ctx, `
		SELECT p.id::text, p.name, p.enabled, i.email, i.created_at, i.last_used_at
		FROM identity_providers p LEFT JOIN user_identities i ON i.provider_id = p.id AND i.user_id = $1
		WHERE p.enabled OR i.user_id IS NOT NULL ORDER BY p.created_at, p.id`, principal.UserID)
	if err != nil {
		return SignInMethods{}, fault.Wrap("list the connected providers", err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Connection])
	if err != nil {
		return SignInMethods{}, fault.Wrap("read the connected providers", err)
	}
	m.Providers = append([]Connection{}, found...)
	m.Passkeys, err = s.Passkeys.List(ctx, principal.UserID)
	return m, err
}

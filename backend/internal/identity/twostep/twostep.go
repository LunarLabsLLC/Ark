package twostep

import (
	"context"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/sealing"
)

const (
	AuthenticatorApp = "authenticator_app"
	Passkey          = "passkey"
	RecoveryCode     = "recovery_code"
)

type Store struct {
	pool        *pgxpool.Pool
	vault       *sealing.Vault
	issuer      string
	passkeyHost string
}

func New(pool *pgxpool.Pool, vault *sealing.Vault, issuer, passkeyHost string) *Store {
	return &Store{pool: pool, vault: vault, issuer: issuer, passkeyHost: passkeyHost}
}

func (s *Store) Methods(ctx context.Context, userID string) ([]string, error) {
	var app, passkey, code bool
	err := s.pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM authenticator_apps WHERE user_id = $1), EXISTS (SELECT 1 FROM passkeys WHERE user_id = $1 AND host = $2),
			EXISTS (SELECT 1 FROM recovery_codes WHERE user_id = $1 AND used_at IS NULL)`, userID, s.passkeyHost).Scan(&app, &passkey, &code)
	if err != nil {
		return nil, fault.Wrap("list the second steps", err)
	}
	methods := []string{}
	for _, method := range []struct {
		name string
		has  bool
	}{{AuthenticatorApp, app}, {Passkey, passkey}, {RecoveryCode, code}} {
		if method.has {
			methods = append(methods, method.name)
		}
	}
	return methods, nil
}

func SetupStopped() error {
	return problem.Conflict("setup_stopped", "This set-up took too long and was stopped. Start again.")
}

func InvalidCode() error {
	return problem.New(http.StatusUnauthorized, "invalid_code", "That code did not work, or was used before.")
}

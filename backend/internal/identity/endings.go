package identity

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/LunarLabsLLC/Ark/backend/internal/identity/endings"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/token"
)

func (s *Service) CancelAttempt(ctx context.Context, held secret.Secret) error {
	return database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockAttempt(ctx, tx, held); err != nil {
			return err
		}
		return endings.Attempts(ctx, tx, reasonCancelled, `token_hash = $1 AND `+endings.Live, token.Hash(held.Reveal()))
	})
}

func (s *Service) EndExpired(ctx context.Context) error {
	return database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := endings.Attempts(ctx, tx, "", `token_hash IN (
			SELECT a.token_hash FROM sign_in_attempts a LEFT JOIN sessions s ON s.id = a.session_id
			WHERE a.expires_at <= now() OR s.expires_at <= now() FOR UPDATE OF a SKIP LOCKED)`); err != nil {
			return err
		}
		if _, err := endings.Sessions(ctx, tx, `id IN (
			SELECT id FROM sessions s WHERE expires_at <= now() AND NOT EXISTS (SELECT 1 FROM sign_in_attempts a WHERE a.session_id = s.id) FOR UPDATE SKIP LOCKED)`); err != nil {
			return err
		}
		for _, statement := range []string{
			`DELETE FROM sign_in_method_setups WHERE (session_id, method) IN (
				SELECT session_id, method FROM sign_in_method_setups WHERE expires_at <= now() FOR UPDATE SKIP LOCKED)`,
			`DELETE FROM sign_in_guesses WHERE key_hash IN (SELECT key_hash FROM sign_in_guesses WHERE ends_at <= now() FOR UPDATE SKIP LOCKED)`,
		} {
			if _, err := tx.Exec(ctx, statement); err != nil {
				return fault.Wrap("delete what has expired", err)
			}
		}
		return nil
	})
}

package identity

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/jackc/pgx/v5"

	"github.com/LunarLabsLLC/Ark/backend/internal/identity/account"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/limits"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/passkeys"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/twostep"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/reqctx"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/token"
)

func awaitSecondStep(ctx context.Context, tx pgx.Tx, userID string, by arrival) (NewAttempt, error) {
	next := newAttempt()
	_, err := tx.Exec(ctx, `
		INSERT INTO sign_in_attempts (token_hash, stage, method, user_id, provider_id, expires_at, authenticated_at, request_id, ip, start_guess)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		next.hash(), stageSecondStep, by.method, userID, by.providerID, next.ExpiresAt, by.authenticatedAt, reqctx.From(ctx).RequestID, reqctx.From(ctx).IP(), by.start)
	return next, fault.Wrap("wait for the second step", err)
}

func (s *Service) FinishWithCode(ctx context.Context, held secret.Secret, method string, code, replaces secret.Secret) (in SignIn, err error) {
	a, err := readAttempt(ctx, s.pool, held, stageSecondStep)
	if err != nil {
		return SignIn{}, err
	}
	person, err := account.Read(ctx, s.pool, *a.userID)
	if err != nil {
		return SignIn{}, err
	}
	guess, err := s.Limits.Guess(ctx, limits.Code, *a.userID)
	if err != nil {
		return SignIn{}, err
	}
	defer func() { err = s.conclude(ctx, guess, actionSignIn, person, err) }()
	var refusal error
	err = database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		a, err := holdAttempt(ctx, tx, held, stageSecondStep)
		if err != nil {
			return err
		}
		if refusal, err = s.TwoStep.Check(ctx, tx, *a.userID, method, code); err != nil || refusal != nil {
			return err
		}
		if err := deleteAttempt(ctx, tx, held); err != nil {
			return err
		}
		if in, err = s.finish(ctx, tx, a, *a.userID, method, replaces); err != nil {
			return err
		}
		return a.stillOpen(ctx, tx)
	})
	if err == nil {
		err = refusal
	}
	return in, err
}

func (s *Service) finish(ctx context.Context, tx pgx.Tx, a attempt, userID, secondStep string, replaces secret.Secret) (SignIn, error) {
	by := arrival{method: methodPasskey, secondStep: secondStep, replaces: replaces, authenticatedAt: a.authenticatedAt, start: a.start}
	if a.method != nil {
		by.method = *a.method
	}
	if a.providerID != nil {
		by.providerID, by.providerName = a.providerID, *a.providerName
	}
	return s.signIn(ctx, tx, userID, by)
}

func (s *Service) StartPasskeySignIn(ctx context.Context) (options any, started NewAttempt, err error) {
	start, err := s.Limits.Guess(ctx, limits.PasskeyStart, "")
	if err != nil {
		return nil, NewAttempt{}, err
	}
	defer func() {
		if err != nil {
			s.giveBack(ctx, start)
		}
	}()
	options, ceremony, err := s.Passkeys.Challenge(ctx, nil)
	if err != nil {
		return nil, NewAttempt{}, err
	}
	started = newAttempt()
	_, err = s.pool.Exec(ctx, `
		INSERT INTO sign_in_attempts (token_hash, stage, ceremony, expires_at, request_id, ip, start_guess) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		started.hash(), stagePasskey, ceremony, started.ExpiresAt, reqctx.From(ctx).RequestID, reqctx.From(ctx).IP(), start)
	return options, started, fault.Wrap("start a sign-in with a passkey", err)
}

func (s *Service) StartSecondStepWithPasskey(ctx context.Context, held secret.Secret) (options any, err error) {
	if err := s.Limits.Allow(ctx, limits.Passkey); err != nil {
		return nil, err
	}
	a, err := readAttempt(ctx, s.pool, held, stageSecondStep)
	if err != nil {
		return nil, err
	}
	options, ceremony, err := s.Passkeys.Challenge(ctx, a.userID)
	if err != nil {
		return nil, err
	}
	_, err = s.pool.Exec(ctx, `UPDATE sign_in_attempts SET ceremony = $2 WHERE token_hash = $1`, token.Hash(held.Reveal()), ceremony)
	return options, fault.Wrap("keep the challenge for a passkey", err)
}

func (s *Service) FinishWithPasskey(ctx context.Context, held secret.Secret, credential json.RawMessage, replaces secret.Secret) (in SignIn, err error) {
	answer, err := passkeys.Read(credential)
	if err != nil {
		return SignIn{}, err
	}
	if _, err := readAttempt(ctx, s.pool, held, stageSecondStep, stagePasskey); err != nil {
		return SignIn{}, err
	}
	guess, err := s.Limits.Guess(ctx, limits.Passkey, "")
	if err != nil {
		return SignIn{}, err
	}
	var refusal error
	defer func() {
		if refusal == nil {
			s.giveBack(ctx, guess)
		}
	}()
	var ceremony webauthn.SessionData
	err = s.pool.QueryRow(ctx, `
		WITH open AS (
			SELECT token_hash, ceremony FROM sign_in_attempts
			WHERE token_hash = $1 AND stage = ANY ($2) AND expires_at > now() AND ceremony IS NOT NULL FOR UPDATE
		)
		UPDATE sign_in_attempts a SET ceremony = NULL FROM open WHERE a.token_hash = open.token_hash RETURNING open.ceremony`,
		token.Hash(held.Reveal()), []string{stageSecondStep, stagePasskey}).Scan(&ceremony)
	if errors.Is(err, pgx.ErrNoRows) {
		return SignIn{}, signInStopped()
	}
	if err != nil {
		return SignIn{}, fault.Wrap("use the challenge for a passkey", err)
	}
	err = database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		refusal = nil
		a, err := holdAttempt(ctx, tx, held, stageSecondStep, stagePasskey)
		if err != nil {
			return err
		}
		userID, err := s.Passkeys.Verify(ctx, tx, ceremony, answer)
		if wrongProof(err) {
			refusal = err
			return refusePasskey(ctx, tx, held, a, userID, refusal)
		}
		if err != nil {
			return err
		}
		if err := deleteAttempt(ctx, tx, held); err != nil {
			return err
		}
		if in, err = s.finish(ctx, tx, a, userID, twostep.Passkey, replaces); err != nil {
			return err
		}
		return a.stillOpen(ctx, tx)
	})
	if err == nil {
		err = refusal
	}
	return in, err
}

func refusePasskey(ctx context.Context, tx pgx.Tx, held secret.Secret, a attempt, userID string, refusal error) error {
	var person account.Account
	if userID != "" {
		var err error
		if person, err = account.Read(ctx, tx, userID); err != nil {
			return err
		}
	}
	if a.stage == stagePasskey {
		if err := a.stillOpen(ctx, tx); err != nil {
			return err
		}
		if err := deleteAttempt(ctx, tx, held); err != nil {
			return err
		}
	}
	return recordRefusal(ctx, tx, actionSignIn, person, refusal)
}

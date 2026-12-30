package identity

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LunarLabsLLC/Ark/backend/internal/identity/account"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/endings"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/limits"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/providers"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/sessions"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/token"
)

const (
	attemptLifetime = 10 * time.Minute

	stageProvider   = "provider"
	stageReturned   = "returned"
	stageRegister   = "register"
	stageConnected  = endings.Connected
	stageRefused    = endings.Refused
	stageSecondStep = "second_step"
	stagePasskey    = "passkey"

	stepNone     = "none"
	stepSignedIn = "signed_in"
)

type NewAttempt struct {
	Token     secret.Secret
	ExpiresAt time.Time
}

func newAttempt() NewAttempt {
	return NewAttempt{Token: secret.New(token.New()), ExpiresAt: time.Now().Add(attemptLifetime)}
}

func (a NewAttempt) hash() []byte { return token.Hash(a.Token.Reveal()) }

type attempt struct {
	stage           string
	method          *string
	providerID      *string
	providerName    *string
	sessionID       *string
	connecting      bool
	userID          *string
	invitation      []byte
	reason          *string
	subject         *string
	email           *string
	name            *string
	authenticatedAt *time.Time
	start           *limits.Guess
	expiresAt       time.Time
}

const selectAttempt = `
	SELECT a.stage, a.method, a.provider_id::text, p.name, a.session_id::text, a.connecting, a.user_id::text, a.invitation_hash,
		a.reason, a.subject, a.email, a.name, a.authenticated_at, a.start_guess, least(a.expires_at, s.expires_at)
	FROM sign_in_attempts a LEFT JOIN identity_providers p ON p.id = a.provider_id LEFT JOIN sessions s ON s.id = a.session_id
	WHERE a.token_hash = $1 AND least(a.expires_at, s.expires_at) > clock_timestamp() AND a.stage = ANY ($2) AND (a.provider_id IS NULL OR p.enabled)`

func signInStopped() error {
	return problem.Conflict("sign_in_stopped", "This sign-in took too long and was stopped. Start again.")
}

func readAttempt(ctx context.Context, db database.Querier, held secret.Secret, stages ...string) (attempt, error) {
	var a attempt
	err := db.QueryRow(ctx, selectAttempt, token.Hash(held.Reveal()), stages).Scan(
		&a.stage, &a.method, &a.providerID, &a.providerName, &a.sessionID, &a.connecting, &a.userID, &a.invitation,
		&a.reason, &a.subject, &a.email, &a.name, &a.authenticatedAt, &a.start, &a.expiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, signInStopped()
	}
	return a, fault.Wrap("read the sign-in attempt", err)
}

func (a attempt) stillOpen(ctx context.Context, tx pgx.Tx) error {
	if expired, err := database.Passed(ctx, tx, a.expiresAt); err != nil {
		return err
	} else if expired {
		return signInStopped()
	}
	return nil
}

func holdAttempt(ctx context.Context, tx pgx.Tx, held secret.Secret, stages ...string) (attempt, error) {
	a, err := readAttempt(ctx, tx, held, stages...)
	if err != nil {
		return a, err
	}
	if a.providerID != nil {
		if err := providers.KeepOpen(ctx, tx, *a.providerID); errors.Is(err, providers.NotFound()) {
			return a, signInStopped()
		} else if err != nil {
			return a, err
		}
	}
	if a.userID != nil {
		if err := account.Hold(ctx, tx, *a.userID); err != nil {
			return a, err
		}
	}
	if err := lockAttempt(ctx, tx, held); err != nil {
		return a, err
	}
	return readAttempt(ctx, tx, held, stages...)
}

func lockAttempt(ctx context.Context, tx pgx.Tx, held secret.Secret) error {
	_, err := tx.Exec(ctx, `SELECT 1 FROM sign_in_attempts WHERE token_hash = $1 FOR UPDATE`, token.Hash(held.Reveal()))
	return fault.Wrap("lock the sign-in attempt", err)
}

func useAttempt(ctx context.Context, tx pgx.Tx, held secret.Secret, stages ...string) (attempt, error) {
	a, err := holdAttempt(ctx, tx, held, stages...)
	if err != nil {
		return a, err
	}
	return a, deleteAttempt(ctx, tx, held)
}

func deleteAttempt(ctx context.Context, tx pgx.Tx, held secret.Secret) error {
	_, err := tx.Exec(ctx, `DELETE FROM sign_in_attempts WHERE token_hash = $1`, token.Hash(held.Reveal()))
	return fault.Wrap("end the sign-in attempt", err)
}

type Attempt struct {
	Step       string            `json:"step"`
	Reason     *string           `json:"reason"`
	Connecting bool              `json:"connecting"`
	Provider   *providers.Button `json:"provider"`
	Reported   *Reported         `json:"reported"`
	Methods    []string          `json:"methods"`
}

type Reported struct {
	Email string `json:"email"`
	Name  string `json:"name"`
}

func (s *Service) Attempt(ctx context.Context, held, session secret.Secret) (Attempt, error) {
	view := Attempt{Step: stepNone, Methods: []string{}}
	a, err := readAttempt(ctx, s.pool, held, stageRegister, stageConnected, stageRefused, stageSecondStep)
	if errors.Is(err, signInStopped()) {
		if _, err := s.Sessions.Authenticate(ctx, session); err == nil {
			view.Step = stepSignedIn
		} else if !errors.Is(err, sessions.ErrNone) {
			return Attempt{}, err
		}
		return view, nil
	}
	if err != nil {
		return Attempt{}, err
	}
	view.Step, view.Reason, view.Connecting = a.stage, a.reason, a.connecting
	if a.providerID != nil {
		view.Provider = &providers.Button{ID: *a.providerID, Name: *a.providerName}
	}
	switch a.stage {
	case stageSecondStep:
		view.Methods, err = s.TwoStep.Methods(ctx, *a.userID)
	case stageRegister:
		view.Reported = &Reported{Email: *a.email, Name: *a.name}
	}
	return view, err
}

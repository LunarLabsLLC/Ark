package identity

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/LunarLabsLLC/Ark/backend/internal/audit"
	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/account"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/endings"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/limits"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/sessions"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/reqctx"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
	"github.com/LunarLabsLLC/Ark/backend/internal/tenancy"
)

const (
	actionSignIn = endings.SignIn

	methodPassword = "password"
	methodProvider = "provider"
	methodPasskey  = "passkey"
)

type SignIn struct {
	Account    account.Account
	Session    sessions.New
	SecondStep *NewAttempt
}

type arrival struct {
	method          string
	passwordHash    *string
	secondStep      string
	providerID      *string
	providerName    string
	connects        *link
	replaces        secret.Secret
	invitation      []byte
	authenticatedAt *time.Time
	start           *limits.Guess
}

func (a arrival) describe() map[string]any {
	out := map[string]any{"method": a.method}
	if a.providerID != nil {
		out["provider_id"], out["provider"] = *a.providerID, a.providerName
	}
	if a.secondStep != "" {
		out["second_step"] = a.secondStep
	}
	return out
}

func invalidCredentials() error {
	return problem.New(http.StatusUnauthorized, "invalid_credentials", "The email address or password is wrong.")
}

func (s *Service) SignInWithPassword(ctx context.Context, email string, value, replaces secret.Secret) (in SignIn, err error) {
	email = normalEmail(email)
	by, guessed, err := s.guessedAccount(ctx, email, replaces)
	if err != nil {
		return SignIn{}, err
	}
	guess, err := s.Limits.Guess(ctx, by, guessed)
	if err != nil {
		return SignIn{}, err
	}
	var found account.Account
	defer func() { err = s.conclude(ctx, guess, actionSignIn, found, err) }()
	var hash *string
	err = s.pool.QueryRow(ctx, `SELECT id::text, name, password_hash FROM users WHERE email = $1`, email).Scan(&found.ID, &found.Name, &hash)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return SignIn{}, fault.Wrap("find the account", err)
	}
	valid, err := s.hasher.Verify(ctx, hash, value.Reveal())
	if err != nil {
		return SignIn{}, err
	}
	if !valid {
		return SignIn{}, invalidCredentials()
	}
	err = database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		in, err = s.signIn(ctx, tx, found.ID, arrival{method: methodPassword, passwordHash: hash, replaces: replaces})
		return err
	})
	return in, err
}

func (s *Service) guessedAccount(ctx context.Context, email string, session secret.Secret) (limits.Way, string, error) {
	current, err := s.Sessions.Authenticate(ctx, session)
	if errors.Is(err, sessions.ErrNone) {
		return limits.Password, email, nil
	}
	if err != nil {
		return "", "", err
	}
	own, err := account.Read(ctx, s.pool, current.UserID)
	if own.Email == email {
		return limits.Confirmation, current.SessionID, err
	}
	return limits.Password, email, err
}

func (s *Service) signIn(ctx context.Context, tx pgx.Tx, userID string, by arrival) (SignIn, error) {
	if err := account.Hold(ctx, tx, userID); err != nil {
		return SignIn{}, err
	}
	a, err := account.Read(ctx, tx, userID)
	if err != nil {
		return SignIn{}, err
	}
	if by.passwordHash != nil {
		var unchanged bool
		if err := tx.QueryRow(ctx, `SELECT password_hash IS NOT DISTINCT FROM $2 FROM users WHERE id = $1`, userID, by.passwordHash).Scan(&unchanged); err != nil {
			return SignIn{}, fault.Wrap("read the password", err)
		}
		if !unchanged {
			return SignIn{}, invalidCredentials()
		}
	}
	if a.UsesTwoStep && by.secondStep == "" {
		next, err := awaitSecondStep(ctx, tx, userID, by)
		return SignIn{Account: a, SecondStep: &next}, err
	}
	return s.arrive(ctx, tx, a, by)
}

func (s *Service) arrive(ctx context.Context, tx pgx.Tx, a account.Account, by arrival) (SignIn, error) {
	proved := time.Now()
	if by.authenticatedAt != nil {
		proved = *by.authenticatedAt
	}
	session, err := sessions.Begin(ctx, tx, sessions.Start{UserID: a.ID, ProviderID: by.providerID, AuthenticatedAt: proved, Replaces: by.replaces})
	if err != nil {
		return SignIn{}, err
	}
	if by.connects != nil {
		if err := connect(ctx, tx, a, *by.connects); err != nil {
			return SignIn{}, err
		}
	}
	if by.invitation != nil {
		if err := tenancy.Join(ctx, tx, by.invitation, authz.Principal{UserID: a.ID, UserName: a.Name}, a.Email); err != nil {
			return SignIn{}, err
		}
	}
	if by.start != nil {
		if err := by.start.GiveBack(ctx, tx); err != nil {
			return SignIn{}, err
		}
	}
	return SignIn{Account: a, Session: session}, a.Record(ctx, tx, actionSignIn, by.describe())
}

func wrongProof(err error) bool {
	refusal, known := errors.AsType[*problem.Error](err)
	return known && slices.Contains([]int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound}, refusal.Status)
}

func (s *Service) conclude(ctx context.Context, guess limits.Guess, action string, a account.Account, err error) error {
	if !wrongProof(err) {
		s.giveBack(ctx, guess)
		if !errors.Is(err, emailTaken()) {
			return err
		}
	}
	if recordErr := recordRefusal(ctx, s.pool, action, a, err); recordErr != nil {
		return recordErr
	}
	return err
}

func (s *Service) giveBack(ctx context.Context, guess limits.Guess) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := guess.GiveBack(ctx, s.pool); err != nil {
		s.log.WarnContext(ctx, "a guess stays counted", "request_id", reqctx.From(ctx).RequestID, "cause", fault.Describe(err))
	}
}

func recordRefusal(ctx context.Context, db database.Querier, action string, a account.Account, err error) error {
	refusal, known := errors.AsType[*problem.Error](err)
	if !known {
		return err
	}
	target := a.Target()
	if a.ID == "" {
		target.ID = nil
	}
	return audit.Record(ctx, db, audit.Entry{Action: action, Refused: refusal.Code, Target: target})
}

func printed(r rune) rune {
	if unicode.IsControl(r) || r == utf8.RuneError {
		return -1
	}
	return r
}

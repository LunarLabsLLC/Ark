package identity

import (
	"context"
	"errors"
	"net/url"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LunarLabsLLC/Ark/backend/internal/audit"
	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/account"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/endings"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/limits"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/openid"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/providers"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/sessions"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/reqctx"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/token"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/validate"
	"github.com/LunarLabsLLC/Ark/backend/internal/tenancy"
)

const (
	actionConnect = endings.Connect

	reasonCancelled          = "cancelled"
	reasonProviderFailed     = "provider_failed"
	reasonEmailUnverified    = "email_unverified"
	reasonNotConnected       = "not_connected"
	reasonConnectedElsewhere = "connected_elsewhere"
	reasonAlreadyConnected   = "already_connected"
	reasonSignedOut          = "signed_out"
)

var errDisconnected = errors.New("the account is no longer connected to this provider")

func (s *Service) StartAtProvider(ctx context.Context, providerID string, invitation, session secret.Secret) (address string, started NewAttempt, err error) {
	start, err := s.Limits.Guess(ctx, limits.ProviderStart, "")
	if err != nil {
		return "", NewAttempt{}, err
	}
	defer func() {
		if err != nil {
			s.giveBack(ctx, start)
		}
	}()
	var invited []byte
	if invitation.Reveal() != "" {
		invited = token.Hash(invitation.Reveal())
		if _, err := tenancy.FindOffer(ctx, s.pool, invited); err != nil {
			return "", NewAttempt{}, err
		}
	}
	var sessionID *string
	if current, err := s.Sessions.Authenticate(ctx, session); err == nil {
		sessionID = &current.SessionID
	} else if !errors.Is(err, sessions.ErrNone) {
		return "", NewAttempt{}, err
	}
	return s.leaveForProvider(ctx, providerID, func(insert insertion) error {
		return database.InTx(ctx, s.pool, func(tx pgx.Tx) error { return insert(tx, sessionID, false, invited, &start) })
	})
}

type insertion func(tx pgx.Tx, sessionID *string, connecting bool, invitation []byte, start *limits.Guess) error

func (s *Service) leaveForProvider(ctx context.Context, providerID string, store func(insertion) error) (string, NewAttempt, error) {
	provider, connection, err := s.Providers.Open(ctx, providerID)
	if err != nil {
		return "", NewAttempt{}, err
	}
	started := newAttempt()
	address, err := s.openid.AuthorizationURL(ctx, connection, openid.ProofFor(started.Token.Reveal()))
	if err != nil {
		return "", NewAttempt{}, s.Providers.Unavailable(ctx, provider.ID, err)
	}
	return address, started, store(func(tx pgx.Tx, sessionID *string, connecting bool, invitation []byte, start *limits.Guess) error {
		if unchanged, err := providers.KeepUnchanged(ctx, tx, provider); err != nil {
			return err
		} else if !unchanged {
			return signInStopped()
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO sign_in_attempts (token_hash, stage, provider_id, session_id, connecting, invitation_hash, expires_at, request_id, ip, start_guess)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
			started.hash(), stageProvider, provider.ID, sessionID, connecting, invitation, started.ExpiresAt, reqctx.From(ctx).RequestID, reqctx.From(ctx).IP(), start)
		if missing, _ := database.ForeignKeyViolation(err); missing == "sign_in_attempts_session_id_fkey" {
			return authz.Unauthenticated()
		}
		return fault.Wrap("start the sign-in attempt", err)
	})
}

type Return struct {
	Connecting bool
	Session    *sessions.New
	Attempt    *NewAttempt
}

type returning struct {
	*Service
	attempt
	held     secret.Secret
	identity openid.Identity
}

func (s *Service) ReturnFromProvider(ctx context.Context, providerID string, held secret.Secret, answer url.Values) (Return, error) {
	proof := openid.ProofFor(held.Reveal())
	if held.Reveal() == "" || !proof.Started(answer.Get("state")) || !validate.UUID(providerID) {
		return Return{}, nil
	}
	r := returning{Service: s, held: held, attempt: attempt{providerID: &providerID}}
	err := s.pool.QueryRow(ctx, `
		UPDATE sign_in_attempts SET stage = $3 WHERE token_hash = $1 AND provider_id = $2 AND stage = $4 AND expires_at > now()
		RETURNING session_id::text, connecting, invitation_hash, expires_at`, token.Hash(held.Reveal()), providerID, stageReturned, stageProvider).
		Scan(&r.sessionID, &r.connecting, &r.invitation, &r.expiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Return{}, nil
	}
	if err != nil {
		return Return{}, fault.Wrap("claim the sign-in attempt", err)
	}
	provider, connection, err := s.Providers.Open(ctx, providerID)
	if errors.Is(err, providers.NotFound()) {
		return r.refuse(ctx, reasonProviderFailed)
	}
	if err != nil {
		return Return{}, err
	}
	r.providerName = &provider.Name
	r.identity, err = s.openid.Finish(ctx, connection, proof, answer)
	if errors.Is(err, openid.ErrCancelled) {
		return r.refuse(ctx, reasonCancelled)
	}
	if err != nil {
		s.log.WarnContext(ctx, "a sign-in at a provider failed", "request_id", reqctx.From(ctx).RequestID, "provider_id", providerID, "cause", fault.Describe(err))
		return r.refuse(ctx, reasonProviderFailed)
	}
	r.identity.Email = normalEmail(r.identity.Email)
	if r.connecting {
		return r.connect(ctx)
	}
	return r.signIn(ctx)
}

func (r returning) refuse(ctx context.Context, reason string) (Return, error) {
	action, target := actionSignIn, audit.Target{Type: "sign_in_provider", ID: r.providerID}
	if r.connecting {
		action = actionConnect
	}
	if r.providerName != nil {
		target.Name = *r.providerName
	}
	err := database.InTx(ctx, r.pool, func(tx pgx.Tx) error {
		if err := lockAttempt(ctx, tx, r.held); err != nil {
			return err
		}
		if err := r.settle(ctx, tx, stageRefused, &reason); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{Action: action, Refused: reason, Target: target})
	})
	if errors.Is(err, signInStopped()) {
		err = nil
	}
	return Return{Connecting: r.connecting}, err
}

const whileReturned = ` WHERE token_hash = $1 AND stage = '` + stageReturned + `' AND ` + endings.Live

func (r returning) settle(ctx context.Context, db database.Querier, stage string, reason *string) error {
	return r.settled(db.Exec(ctx, `UPDATE sign_in_attempts SET stage = $2, reason = $3`+whileReturned, token.Hash(r.held.Reveal()), stage, reason))
}

func (returning) settled(changed pgconn.CommandTag, err error) error {
	if err == nil && changed.RowsAffected() == 0 {
		return signInStopped()
	}
	return fault.Wrap("settle the sign-in attempt", err)
}

func (r returning) signIn(ctx context.Context) (Return, error) {
	var userID string
	err := r.pool.QueryRow(ctx, `SELECT user_id::text FROM user_identities WHERE provider_id = $1 AND subject = $2`, r.providerID, r.identity.Subject).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return r.offer(ctx)
	}
	if err != nil {
		return Return{}, fault.Wrap("find the connected account", err)
	}
	var in SignIn
	err = database.InTx(ctx, r.pool, func(tx pgx.Tx) error {
		a, err := useAttempt(ctx, tx, r.held, stageReturned)
		if err != nil {
			return err
		}
		if err := account.Hold(ctx, tx, userID); err != nil {
			return err
		}
		used, err := tx.Exec(ctx, `
			UPDATE user_identities SET last_used_at = now(), email = coalesce(nullif($4, ''), email)
			WHERE provider_id = $1 AND subject = $2 AND user_id = $3`, r.providerID, r.identity.Subject, userID, r.identity.Email)
		if err != nil {
			return fault.Wrap("record the use of a sign-in provider", err)
		}
		if used.RowsAffected() == 0 {
			return errDisconnected
		}
		if r.sessionID != nil {
			if _, err := endings.Sessions(ctx, tx, `id = $1`, r.sessionID); err != nil {
				return err
			}
		}
		in, err = r.Service.signIn(ctx, tx, userID, arrival{
			method: methodProvider, providerID: r.providerID, providerName: *r.providerName, authenticatedAt: &r.identity.AuthenticatedAt, start: a.start,
		})
		if err != nil {
			return err
		}
		return a.stillOpen(ctx, tx)
	})
	if errors.Is(err, errDisconnected) {
		return r.refuse(ctx, reasonNotConnected)
	}
	if errors.Is(err, signInStopped()) {
		return r.refuse(ctx, reasonProviderFailed)
	}
	if err != nil || in.SecondStep != nil {
		return Return{Attempt: in.SecondStep}, err
	}
	return Return{Session: &in.Session}, nil
}

func (r returning) offer(ctx context.Context) (Return, error) {
	if r.invitation == nil {
		return r.refuse(ctx, reasonNotConnected)
	}
	if r.identity.Email == "" {
		return r.refuse(ctx, reasonEmailUnverified)
	}
	offer, err := tenancy.FindOffer(ctx, r.pool, r.invitation)
	if _, ended := errors.AsType[*problem.Error](err); ended || err == nil && offer.Email != r.identity.Email {
		return r.refuse(ctx, reasonNotConnected)
	}
	if err != nil {
		return Return{}, err
	}
	next := newAttempt()
	err = database.InTx(ctx, r.pool, func(tx pgx.Tx) error {
		if err := lockAttempt(ctx, tx, r.held); err != nil {
			return err
		}
		return r.settled(tx.Exec(ctx, `
			UPDATE sign_in_attempts SET token_hash = $2, stage = $3, subject = $4, email = $5, name = $6, expires_at = $7, authenticated_at = $8`+whileReturned,
			token.Hash(r.held.Reveal()), next.hash(), stageRegister, r.identity.Subject, r.identity.Email, displayName(r.identity.Name), next.ExpiresAt, r.identity.AuthenticatedAt))
	})
	if errors.Is(err, signInStopped()) {
		return Return{}, nil
	}
	return Return{Attempt: &next}, err
}

func (r returning) connect(ctx context.Context) (Return, error) {
	principal, err := r.Sessions.ByID(ctx, *r.sessionID)
	if errors.Is(err, sessions.ErrNone) {
		return r.refuse(ctx, reasonSignedOut)
	}
	if err != nil {
		return Return{}, err
	}
	if r.identity.Email == "" {
		return r.refuse(ctx, reasonEmailUnverified)
	}
	principal.NeedsRecentSignIn = true
	err = account.EditOwn(ctx, r.pool, principal, func(tx pgx.Tx, a account.Account) error {
		if err := providers.KeepOpen(ctx, tx, *r.providerID); err != nil {
			return err
		}
		if err := r.settle(ctx, tx, stageConnected, nil); err != nil {
			return err
		}
		if err := connect(ctx, tx, a, link{providerID: *r.providerID, providerName: *r.providerName, subject: r.identity.Subject, email: r.identity.Email}); err != nil {
			return err
		}
		if err := account.EndOtherSessions(ctx, tx, principal); err != nil {
			return err
		}
		return r.stillOpen(ctx, tx)
	})
	switch {
	case errors.Is(err, providers.NotFound()), errors.Is(err, signInStopped()):
		return r.refuse(ctx, reasonProviderFailed)
	case errors.Is(err, authz.Unauthenticated()), errors.Is(err, authz.RecentSignInRequired()):
		return r.refuse(ctx, reasonSignedOut)
	case errors.Is(err, connectedElsewhere()):
		return r.refuse(ctx, reasonConnectedElsewhere)
	case errors.Is(err, alreadyConnected()):
		return r.refuse(ctx, reasonAlreadyConnected)
	case err != nil:
		return Return{}, err
	}
	return Return{Connecting: true}, nil
}

func (s *Service) RegisterWithProvider(ctx context.Context, held secret.Secret, name string, replaces secret.Secret) (in SignIn, err error) {
	if err := s.Limits.Allow(ctx, limits.Provider); err != nil {
		return SignIn{}, err
	}
	var fields validate.Fields
	name = fields.Name("name", name)
	if err := fields.Err(); err != nil {
		return SignIn{}, err
	}
	err = database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		a, err := useAttempt(ctx, tx, held, stageRegister)
		if err != nil {
			return err
		}
		in, err = s.register(ctx, tx, newAccount{email: *a.email, name: name}, "account.create", arrival{
			method: methodProvider, providerID: a.providerID, providerName: *a.providerName, replaces: replaces,
			invitation: a.invitation, authenticatedAt: a.authenticatedAt, start: a.start,
			connects: &link{providerID: *a.providerID, providerName: *a.providerName, subject: *a.subject, email: *a.email},
		})
		if err != nil {
			return err
		}
		return a.stillOpen(ctx, tx)
	})
	if _, refused := errors.AsType[*problem.Error](err); !refused || errors.Is(err, signInStopped()) {
		return in, err
	}
	if endErr := database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := useAttempt(ctx, tx, held, stageRegister); err != nil {
			return err
		}
		return recordRefusal(ctx, tx, "account.create", account.Account{}, err)
	}); endErr != nil {
		return SignIn{}, endErr
	}
	return SignIn{}, err
}

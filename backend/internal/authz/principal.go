package authz

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
)

const recentSignIn = time.Hour

type Principal struct {
	UserID             string
	UserName           string
	SessionID          string
	SignedInAt         time.Time
	NeedsRecentSignIn  bool
	InstanceAdmin      bool
	ServiceAccountID   string
	ServiceAccountName string
	APIKey             *APIKey
}

type APIKey struct {
	ID        string
	OrgID     string
	ProjectID string
	Scopes    Set
}

func (p Principal) ActorID() string {
	return cmp.Or(p.UserID, p.ServiceAccountID)
}

func (p Principal) IsPerson() bool {
	return p.SessionID != ""
}

const (
	sessionEnds = `least(s.expires_at, s.last_seen_at + interval '7 days')`
	LiveSession = sessionEnds + ` > clock_timestamp()`
)

func (p Principal) WhileSignedIn(ctx context.Context, tx pgx.Tx, change func() error) error {
	if _, err := tx.Exec(ctx, `SELECT 1 FROM sessions WHERE id = $1 FOR NO KEY UPDATE`, p.SessionID); err != nil {
		return fault.Wrap("lock the session", err)
	}
	var ends time.Time
	err := tx.QueryRow(ctx, `SELECT s.authenticated_at, `+sessionEnds+` FROM sessions s WHERE s.id = $1 AND s.user_id = $2`, p.SessionID, p.UserID).Scan(&p.SignedInAt, &ends)
	if errors.Is(err, pgx.ErrNoRows) {
		return Unauthenticated()
	}
	if err != nil {
		return fault.Wrap("read the session", err)
	}
	if err := p.checkTimes(ctx, tx, ends); err != nil {
		return err
	}
	if err := change(); err != nil {
		return err
	}
	return p.checkTimes(ctx, tx, ends)
}

func (p Principal) checkTimes(ctx context.Context, tx pgx.Tx, ends time.Time) error {
	if ended, err := database.Passed(ctx, tx, ends); err != nil {
		return err
	} else if ended {
		return Unauthenticated()
	}
	return p.CheckRecentSignIn(ctx, tx)
}

func (p Principal) CheckRecentSignIn(ctx context.Context, db database.Querier) error {
	if !p.NeedsRecentSignIn {
		return nil
	}
	old, err := database.Passed(ctx, db, p.SignedInAt.Add(recentSignIn))
	if err == nil && old {
		return RecentSignInRequired()
	}
	return err
}

func RecentSignInRequired() error {
	return problem.Forbidden("recent_sign_in_required", "Your last sign-in is more than an hour ago. Sign in again to do this.")
}

func Unauthenticated() error {
	return problem.New(http.StatusUnauthorized, "unauthenticated", "Sign in or send an API key.")
}

type principalKey struct{}

func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}

func PrincipalFrom(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(Principal)
	return p, ok
}

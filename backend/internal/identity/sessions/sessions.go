package sessions

import (
	"context"
	"errors"
	"net/netip"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/account"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/endings"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/paging"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/reqctx"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/token"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/validate"
)

const lifetime = 30 * 24 * time.Hour

var ErrNone = errors.New("no such session")

type Session struct {
	ID         string    `json:"id"`
	Current    bool      `json:"current"`
	IP         *string   `json:"ip"`
	Browser    *string   `json:"browser"`
	CreatedAt  time.Time `json:"created_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
	ExpiresAt  time.Time `json:"expires_at"`
}

type New struct {
	Token     secret.Secret
	ExpiresAt time.Time
}

type Start struct {
	UserID          string
	ProviderID      *string
	AuthenticatedAt time.Time
	Replaces        secret.Secret
	ReplacesID      *string
}

type Store struct {
	pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func Begin(ctx context.Context, tx pgx.Tx, start Start) (New, error) {
	if _, err := endings.Sessions(ctx, tx, `token_hash = $1 OR id = $2`, token.Hash(start.Replaces.Reveal()), start.ReplacesID); err != nil {
		return New{}, err
	}
	created := New{Token: secret.New(token.New()), ExpiresAt: time.Now().Add(lifetime)}
	_, err := tx.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, provider_id, ip, browser, authenticated_at, expires_at) VALUES ($1, $2, $3, $4, nullif($5, ''), $6, $7)`,
		token.Hash(created.Token.Reveal()), start.UserID, start.ProviderID, reqctx.From(ctx).IP(), reqctx.From(ctx).Browser, start.AuthenticatedAt, created.ExpiresAt)
	return created, fault.Wrap("start the session", err)
}

func (s *Store) find(ctx context.Context, condition string, value any) (p authz.Principal, lastSeen time.Time, err error) {
	err = s.pool.QueryRow(ctx, `
		SELECT s.id::text, s.authenticated_at, u.id::text, u.name, u.instance_admin, s.last_seen_at
		FROM sessions s JOIN users u ON u.id = s.user_id WHERE `+authz.LiveSession+` AND `+condition, value).
		Scan(&p.SessionID, &p.SignedInAt, &p.UserID, &p.UserName, &p.InstanceAdmin, &lastSeen)
	if errors.Is(err, pgx.ErrNoRows) {
		return authz.Principal{}, lastSeen, ErrNone
	}
	return p, lastSeen, fault.Wrap("read the session", err)
}

func (s *Store) ByID(ctx context.Context, id string) (authz.Principal, error) {
	p, _, err := s.find(ctx, `s.id = $1`, id)
	return p, err
}

func (s *Store) Authenticate(ctx context.Context, held secret.Secret) (authz.Principal, error) {
	if held.Reveal() == "" {
		return authz.Principal{}, ErrNone
	}
	p, lastSeen, err := s.find(ctx, `s.token_hash = $1`, token.Hash(held.Reveal()))
	if err != nil {
		return authz.Principal{}, err
	}
	if time.Since(lastSeen) > time.Minute {
		if _, err := s.pool.Exec(ctx, `UPDATE sessions SET last_seen_at = now() WHERE id = $1`, p.SessionID); err != nil {
			return authz.Principal{}, fault.Wrap("touch the session", err)
		}
	}
	return p, nil
}

func (s *Store) HasAttempt(ctx context.Context, held secret.Secret) (live bool, err error) {
	if held.Reveal() == "" {
		return false, nil
	}
	err = s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM sign_in_attempts WHERE token_hash = $1 AND expires_at > clock_timestamp())`, token.Hash(held.Reveal())).Scan(&live)
	return live, fault.Wrap("look for a sign-in attempt", err)
}

func (s *Store) List(ctx context.Context, principal authz.Principal, page paging.Page) (paging.List[Session], error) {
	at, id, err := page.After()
	if err != nil {
		return paging.List[Session]{}, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT s.id::text, s.id = $2, s.ip, s.browser, s.created_at, s.last_seen_at, s.expires_at FROM sessions s
		WHERE s.user_id = $1 AND `+authz.LiveSession+` AND ($3::timestamptz IS NULL OR (s.created_at, s.id) < ($3, $4::uuid))
		ORDER BY s.created_at DESC, s.id DESC LIMIT $5`, principal.UserID, principal.SessionID, at, id, page.Limit+1)
	if err != nil {
		return paging.List[Session]{}, fault.Wrap("list the sessions", err)
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Session, error) {
		var session Session
		var ip *netip.Addr
		err := row.Scan(&session.ID, &session.Current, &ip, &session.Browser, &session.CreatedAt, &session.LastSeenAt, &session.ExpiresAt)
		if ip != nil {
			text := ip.String()
			session.IP = &text
		}
		return session, err
	})
	if err != nil {
		return paging.List[Session]{}, fault.Wrap("read the sessions", err)
	}
	return paging.Cut(found, page.Limit, func(s Session) paging.TimeCursor { return paging.TimeCursor{At: s.CreatedAt, ID: s.ID} }), nil
}

func (s *Store) End(ctx context.Context, principal authz.Principal, sessionID string) error {
	if !validate.UUID(sessionID) {
		return problem.NotFound("session")
	}
	return account.Edit(ctx, s.pool, principal, "session.end", func(tx pgx.Tx, a account.Account) (map[string]any, error) {
		ended, err := endings.Sessions(ctx, tx, `user_id = $1 AND id = $2`, a.ID, sessionID)
		if err != nil {
			return nil, err
		}
		if ended == 0 {
			return nil, problem.NotFound("session")
		}
		return map[string]any{"session_id": sessionID}, nil
	})
}

func (s *Store) EndOthers(ctx context.Context, principal authz.Principal) error {
	return account.Edit(ctx, s.pool, principal, "session.end_others", func(tx pgx.Tx, _ account.Account) (map[string]any, error) {
		return nil, account.EndOtherSessions(ctx, tx, principal)
	})
}

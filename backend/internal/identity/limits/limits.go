package limits

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/ratelimit"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/reqctx"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/token"
)

const (
	perDayAndAccount = 100
	perDayAndAddress = 300
)

type Way string

const (
	Setup        Way = "setup"
	Invitation   Way = "invitation"
	Password     Way = "password"
	Confirmation Way = "confirmation"
	Code         Way = "code"
	Passkey      Way = "passkey"
	Provider     Way = "provider"

	PasskeyStart  Way = "passkey start"
	ProviderStart Way = "provider start"
)

type SignIns struct {
	db        database.Querier
	ofAccount *ratelimit.Limiter
	ofAddress *ratelimit.Limiter
	now       func() time.Time
}

func New(db database.Querier) *SignIns {
	return &SignIns{db: db, ofAccount: ratelimit.New(0.1, 5), ofAddress: ratelimit.New(0.5, 20), now: time.Now}
}

func atAddress(ctx context.Context, by Way) string {
	return string(by) + " address " + ratelimit.ClientKey(reqctx.From(ctx).ClientIP)
}

func (s *SignIns) Allow(ctx context.Context, by Way) error {
	return s.slowDown(s.ofAddress, atAddress(ctx, by))
}

func (s *SignIns) slowDown(limiter *ratelimit.Limiter, key string) error {
	if wait, ok := limiter.Allow(key, s.now()); !ok {
		return problem.TooMany(wait)
	}
	return nil
}

type Guess struct {
	Places []Place `json:"places"`
}

type Place struct {
	Key  []byte    `json:"key"`
	Ends time.Time `json:"ends"`
}

func (s *SignIns) Guess(ctx context.Context, by Way, account string) (Guess, error) {
	if err := s.Allow(ctx, by); err != nil {
		return Guess{}, err
	}
	address, person := atAddress(ctx, by), string(by)+" account "+account
	if account != "" {
		if err := s.slowDown(s.ofAccount, person); err != nil {
			return Guess{}, err
		}
	}
	var taken Guess
	if err := s.take(ctx, &taken, address, perDayAndAddress); err != nil || account == "" {
		return taken, err
	}
	if err := s.take(ctx, &taken, person, perDayAndAccount); err != nil {
		if err := taken.GiveBack(ctx, s.db); err != nil {
			return Guess{}, err
		}
		return Guess{}, err
	}
	return taken, nil
}

func (s *SignIns) take(ctx context.Context, into *Guess, key string, mostPerDay int) error {
	at := Place{Key: token.Hash(key)}
	err := s.db.QueryRow(ctx, `
		INSERT INTO sign_in_guesses AS day (key_hash, guesses, ends_at) VALUES ($1, 1, clock_timestamp() + interval '24 hours')
		ON CONFLICT (key_hash) DO UPDATE SET
			guesses = CASE WHEN day.ends_at > clock_timestamp() THEN day.guesses + 1 ELSE 1 END,
			ends_at = CASE WHEN day.ends_at > clock_timestamp() THEN day.ends_at ELSE EXCLUDED.ends_at END
			WHERE day.guesses < $2 OR day.ends_at <= clock_timestamp()
		RETURNING ends_at`, at.Key, mostPerDay).Scan(&at.Ends)
	if errors.Is(err, pgx.ErrNoRows) {
		var left time.Duration
		if err := s.db.QueryRow(ctx, `SELECT greatest(max(ends_at) - clock_timestamp(), interval '1 second') FROM sign_in_guesses WHERE key_hash = $1`, at.Key).Scan(&left); err != nil {
			return fault.Wrap("read the end of the day", err)
		}
		return problem.TooMany(left)
	}
	if err != nil {
		return fault.Wrap("count the guesses of a day", err)
	}
	into.Places = append(into.Places, at)
	return nil
}

func (g Guess) GiveBack(ctx context.Context, db database.Querier) error {
	for _, at := range g.Places {
		if _, err := db.Exec(ctx, `UPDATE sign_in_guesses SET guesses = guesses - 1 WHERE key_hash = $1 AND ends_at = $2`, at.Key, at.Ends); err != nil {
			return fault.Wrap("give a guess back", err)
		}
	}
	return nil
}

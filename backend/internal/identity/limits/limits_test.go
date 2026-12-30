package limits

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database/databasetest"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/ratelimit"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/reqctx"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/token"
)

const office = "203.0.113.1"

var ways = []Way{Setup, Invitation, Password, Confirmation, Code, Passkey, Provider, PasskeyStart, ProviderStart}

func from(address string) context.Context {
	return reqctx.With(context.Background(), reqctx.Info{ClientIP: netip.MustParseAddr(address)})
}

func counted(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := databasetest.New(t)
	if _, err := database.Migrate(t.Context(), pool, func(pgx.Tx) error { return nil }); err != nil {
		t.Fatal(err)
	}
	return pool
}

func patient(pool *pgxpool.Pool) *SignIns {
	s := New(pool)
	s.ofAccount, s.ofAddress = ratelimit.New(1e6, 1e6), ratelimit.New(1e6, 1e6)
	return s
}

func stopped(err error) (wait time.Duration, ok bool) {
	refusal, known := errors.AsType[*problem.Error](err)
	if !known || refusal.Code != "rate_limited" {
		return 0, false
	}
	return refusal.Wait, true
}

func person(i int) string { return fmt.Sprintf("person-%d@example.com", i) }

func TestGuessesOfADay(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		guess func(s *SignIns, i int) (Guess, error)
		most  int
	}{
		"one account from many addresses": {func(s *SignIns, i int) (Guess, error) {
			return s.Guess(from(fmt.Sprintf("203.0.%d.%d", i>>8&0xff, i&0xff)), Password, "mira@example.com")
		}, 100},
		"many accounts from one address": {func(s *SignIns, i int) (Guess, error) {
			return s.Guess(from(office), Password, person(i))
		}, 300},
		"many accounts from one network": {func(s *SignIns, i int) (Guess, error) {
			return s.Guess(from(fmt.Sprintf("2001:db8::%x", i+1)), Code, person(i))
		}, 300},
		"proofs without an account": {func(s *SignIns, _ int) (Guess, error) { return s.Guess(from(office), Passkey, "") }, 300},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pool := counted(t)
			servers := []*SignIns{patient(pool), patient(pool)}
			spend := func(day string) {
				t.Helper()
				for i := range c.most {
					for _, right := range []bool{true, false} {
						held, err := c.guess(servers[i%2], i)
						if err != nil {
							t.Fatalf("%s, after %d wrong guesses: %v", day, i, err)
						}
						if right {
							if err := held.GiveBack(t.Context(), pool); err != nil {
								t.Fatal(err)
							}
						}
					}
				}
				waits := []time.Duration{24 * time.Hour}
				for i, s := range append(servers, patient(pool), servers[0]) {
					_, err := c.guess(s, c.most+i)
					wait, ok := stopped(err)
					if !ok || wait < 23*time.Hour || wait > waits[i] {
						t.Fatalf("%s, a guess too many at server %d: %v, a pause of %s, before that %s", day, i, err, wait, waits[i])
					}
					waits = append(waits, wait)
				}
			}
			spend("the first day")
			if _, err := patient(pool).Guess(from("198.51.100.1"), Password, "another@example.com"); err != nil {
				t.Errorf("another account from another address: %v", err)
			}
			if _, err := pool.Exec(t.Context(), `UPDATE sign_in_guesses SET ends_at = clock_timestamp()`); err != nil {
				t.Fatal(err)
			}
			spend("the next day")
		})
	}
}

func TestGuessesAtTheSameMoment(t *testing.T) {
	t.Parallel()
	pool := counted(t)
	s := patient(pool)
	var mu sync.Mutex
	var held []Guess
	at := func(number int, act func(i int)) {
		var all sync.WaitGroup
		for i := range number {
			all.Go(func() { act(i) })
		}
		all.Wait()
	}
	ask := func(i int) {
		guess, err := s.Guess(from(office), Password, person(i))
		if _, late := stopped(err); err != nil && !late {
			t.Error(err)
		}
		if err == nil {
			mu.Lock()
			defer mu.Unlock()
			held = append(held, guess)
		}
	}
	at(400, ask)
	if len(held) != 300 {
		t.Fatalf("%d of 400 guesses at the same moment passed, want 300", len(held))
	}
	right := held[:120]
	held = nil
	at(len(right), func(i int) {
		if err := right[i].GiveBack(t.Context(), pool); err != nil {
			t.Error(err)
		}
	})
	if at(200, ask); len(held) != len(right) {
		t.Errorf("%d guesses passed after %d were right", len(held), len(right))
	}
}

func TestAGuessOfYesterdayIsNotGivenBackToday(t *testing.T) {
	t.Parallel()
	pool := counted(t)
	s := patient(pool)
	guess := func() Guess {
		held, err := s.Guess(from(office), Passkey, "")
		if err != nil {
			t.Fatal(err)
		}
		return held
	}
	late := guess()
	if _, err := pool.Exec(t.Context(), `UPDATE sign_in_guesses SET ends_at = clock_timestamp()`); err != nil {
		t.Fatal(err)
	}
	guess()
	if err := late.GiveBack(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	var today int
	if err := pool.QueryRow(t.Context(), `SELECT guesses FROM sign_in_guesses`).Scan(&today); err != nil || today != 1 {
		t.Errorf("%d guesses of today are counted, want 1: %v", today, err)
	}
}

func TestEveryWayHasItsOwnGuesses(t *testing.T) {
	t.Parallel()
	for _, spent := range ways {
		t.Run(string(spent), func(t *testing.T) {
			t.Parallel()
			pool := counted(t)
			s := patient(pool)
			if _, err := pool.Exec(t.Context(), `INSERT INTO sign_in_guesses (key_hash, guesses, ends_at) VALUES ($1, 300, now() + interval '1 hour')`,
				token.Hash(atAddress(from(office), spent))); err != nil {
				t.Fatal(err)
			}
			for _, way := range ways {
				_, err := s.Guess(from(office), way, person(1))
				if _, refused := stopped(err); refused != (way == spent) || err != nil && !refused {
					t.Errorf("%s after the guesses of a day by %s: %v", way, spent, err)
				}
				if err := s.Allow(from(office), way); err != nil {
					t.Errorf("starting by %s after the guesses of a day by %s: %v", way, spent, err)
				}
			}
		})
	}
}

func TestAStoppedAccountCostsItsAddressNothing(t *testing.T) {
	t.Parallel()
	pool := counted(t)
	s, refused := patient(pool), 0
	for range 150 {
		if _, err := s.Guess(from(office), Password, person(1)); err != nil {
			refused++
		}
	}
	var most int
	if err := pool.QueryRow(t.Context(), `SELECT guesses FROM sign_in_guesses WHERE key_hash = $1`, token.Hash(atAddress(from(office), Password))).Scan(&most); err != nil || refused != 50 || most != 100 {
		t.Errorf("%d guesses were refused, %d are counted for the address: %v", refused, most, err)
	}
}

func TestBursts(t *testing.T) {
	t.Parallel()
	s := New(counted(t))
	clock := time.Now()
	s.now = func() time.Time { return clock }
	passed := func(ask func() error) (count int) {
		for ; ; count++ {
			if err := ask(); err != nil {
				if wait, late := stopped(err); !late || wait <= 0 {
					t.Fatal(err)
				}
				return count
			}
		}
	}
	for _, way := range ways {
		start := func() error { return s.Allow(from(office), way) }
		var other atomic.Int64
		guess := func() error {
			_, err := s.Guess(from(fmt.Sprintf("198.51.100.%d", other.Add(1))), way, person(1))
			return err
		}
		for _, c := range []struct {
			later           time.Duration
			starts, guesses int
		}{{0, 20, 5}, {2 * time.Second, 1, 0}, {8 * time.Second, 4, 1}, {time.Hour, 20, 5}} {
			clock = clock.Add(c.later)
			if starts, guesses := passed(start), passed(guess); starts != c.starts || guesses != c.guesses {
				t.Errorf("%s after %s: %d starts of one address and %d guesses at one account, want %d and %d", way, c.later, starts, guesses, c.starts, c.guesses)
			}
		}
	}
}

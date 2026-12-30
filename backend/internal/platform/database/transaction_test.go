package database_test

import (
	"errors"
	"net/url"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/sync/errgroup"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database/databasetest"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
)

func plain(t *testing.T, own *url.URL, isolation string) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(t.Context(), with(*own, "default_transaction_isolation", isolation))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func TestInTxReadsWhatIsCommitted(t *testing.T) {
	t.Parallel()
	own := databasetest.URL(t)
	for _, isolation := range []string{"read committed", "repeatable read", "serializable"} {
		pool := plain(t, own, isolation)
		var usual, used string
		if err := pool.QueryRow(t.Context(), `SHOW transaction_isolation`).Scan(&usual); err != nil || usual != isolation {
			t.Fatalf("this test is not at %s but at %s: %v", isolation, usual, err)
		}
		if err := database.InTx(t.Context(), pool, func(tx pgx.Tx) error {
			return tx.QueryRow(t.Context(), `SHOW transaction_isolation`).Scan(&used)
		}); err != nil || used != "read committed" {
			t.Errorf("at %s: %s %v", isolation, used, err)
		}
	}
}

func TestOnceRepeatsNothing(t *testing.T) {
	t.Parallel()
	pool := databasetest.New(t)
	for _, code := range []string{"40001", "40P01"} {
		runs := 0
		err := database.Once(t.Context(), pool, func(pgx.Tx) error {
			runs++
			return fault.Wrap("change", &pgconn.PgError{Code: code})
		})
		if failure, _ := errors.AsType[*pgconn.PgError](err); runs != 1 || failure == nil || failure.Code != code {
			t.Errorf("%s: %d runs, %v", code, runs, err)
		}
	}
}

func TestInTxRepeatsWhatPostgresInterrupted(t *testing.T) {
	t.Parallel()
	pool := databasetest.New(t)
	if _, err := pool.Exec(t.Context(), `CREATE TABLE counters (id int PRIMARY KEY, value int NOT NULL); INSERT INTO counters VALUES (1, 0), (2, 0)`); err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{"40001", "40P01"} {
		for _, times := range []int{0, 1, 4, 5} {
			runs := 0
			err := database.InTx(t.Context(), pool, func(tx pgx.Tx) error {
				if _, err := tx.Exec(t.Context(), `UPDATE counters SET value = value + 1 WHERE id = 1`); err != nil {
					return err
				}
				if runs++; runs <= times {
					return fault.Wrap("change", &pgconn.PgError{Code: code})
				}
				return nil
			})
			if (err != nil) != (times == 5) || runs != min(times+1, 5) {
				t.Errorf("%d interruptions with %s: %d runs and %v", times, code, runs, err)
			}
		}
	}
	var counted int
	if err := pool.QueryRow(t.Context(), `SELECT value FROM counters WHERE id = 1`).Scan(&counted); err != nil || counted != 6 {
		t.Errorf("6 changes are counted as %d: %v", counted, err)
	}
	runs := 0
	if err := database.InTx(t.Context(), pool, func(pgx.Tx) error { runs++; return errors.New("no") }); err == nil || runs != 1 {
		t.Errorf("another error: %d runs and %v", runs, err)
	}

	var group errgroup.Group
	first := [2]chan struct{}{make(chan struct{}), make(chan struct{})}
	for i := range 2 {
		group.Go(func() error {
			run := 0
			return database.InTx(t.Context(), pool, func(tx pgx.Tx) error {
				run++
				if _, err := tx.Exec(t.Context(), `UPDATE counters SET value = value + 1 WHERE id = $1`, i+1); err != nil {
					return err
				}
				if run == 1 {
					close(first[i])
					<-first[1-i]
				}
				_, err := tx.Exec(t.Context(), `UPDATE counters SET value = value + 1 WHERE id = $1`, 2-i)
				return err
			})
		})
	}
	if err := group.Wait(); err != nil {
		t.Errorf("two changes that wait for each other: %v", err)
	}
	if err := pool.QueryRow(t.Context(), `SELECT sum(value) FROM counters`).Scan(&counted); err != nil || counted != 10 {
		t.Errorf("two changes of two rows are counted as %d: %v", counted-6, err)
	}
}

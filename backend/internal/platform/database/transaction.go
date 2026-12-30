package database

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
)

type Querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

const mostRuns = 5

func InTx(ctx context.Context, pool *pgxpool.Pool, fn func(tx pgx.Tx) error) error {
	for run := 1; ; run++ {
		err := Once(ctx, pool, fn)
		if _, interrupted := violated(err, "40001", "40P01"); !interrupted || run == mostRuns {
			return err
		}
	}
}

func Once(ctx context.Context, pool *pgxpool.Pool, fn func(tx pgx.Tx) error) error {
	return pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, fn)
}

func Passed(ctx context.Context, db Querier, at time.Time) (passed bool, err error) {
	err = db.QueryRow(ctx, `SELECT clock_timestamp() >= $1`, at).Scan(&passed)
	return passed, fault.Wrap("read the clock", err)
}

func UniqueViolation(err error) (constraint string, ok bool) {
	return violated(err, "23505")
}

func ForeignKeyViolation(err error) (constraint string, ok bool) {
	return violated(err, "23503", "23001")
}

func violated(err error, codes ...string) (constraint string, ok bool) {
	if answer, found := errors.AsType[*pgconn.PgError](err); found {
		for _, code := range codes {
			if answer.Code == code {
				return answer.ConstraintName, true
			}
		}
	}
	return "", false
}

func One[T any](rows pgx.Rows, err error, scan pgx.RowToFunc[T], thing string) (T, error) {
	var found T
	if err == nil {
		found, err = pgx.CollectExactlyOneRow(rows, scan)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return found, problem.NotFound(thing)
	}
	return found, fault.Wrap("read the "+thing, err)
}

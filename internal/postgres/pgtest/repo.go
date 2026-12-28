package pgtest

import (
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func Repo[T any](tb testing.TB, open func(*pgxpool.Pool) (T, error), pool *pgxpool.Pool) T {
	tb.Helper()
	repo, err := open(pool)
	if err != nil {
		tb.Fatal(err)
	}

	return repo
}

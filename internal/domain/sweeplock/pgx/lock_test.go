package pgx

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"go.uber.org/mock/gomock"

	"github.com/truewebber/eve-online-mcp/internal/mocks"
	"github.com/truewebber/eve-online-mcp/internal/postgres/pgtest"
)

func TestNewRefusesNoPool(t *testing.T) {
	t.Parallel()
	if lock, err := New(nil); !errors.Is(err, errPoolRequired) || lock != nil {
		t.Fatalf("lock %v err %v", lock, err)
	}
}

func TestOnePodHoldsTheLockUntilItReleasesIt(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	pool := pgtest.Open(t, mocks.QuietLogger(gomock.NewController(t))).Pool()
	// A pod has its own pool: a lock the first pod leaves on a pooled connection must stay out of reach.
	otherPool, err := pgxpool.NewWithConfig(ctx, pool.Config())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(otherPool.Close)
	first, second := pgtest.Repo(t, New, pool), pgtest.Repo(t, New, otherPool)
	if held, err := first.Try(ctx); err != nil || !held {
		t.Fatalf("first pod: held %v err %v", held, err)
	}
	if held, err := second.Try(ctx); err != nil || held {
		t.Fatalf("second pod while the first holds: held %v err %v", held, err)
	}
	if err := second.Release(ctx); err != nil {
		t.Fatalf("releasing a lock that was not taken: %v", err)
	}
	if held, err := second.Try(ctx); err != nil || held {
		t.Fatalf("second pod after its own release: held %v err %v", held, err)
	}
	if err := first.Release(ctx); err != nil {
		t.Fatal(err)
	}
	if held, err := second.Try(ctx); err != nil || !held {
		t.Fatalf("second pod after the first released: held %v err %v", held, err)
	}
	if err := second.Release(ctx); err != nil {
		t.Fatal(err)
	}
}

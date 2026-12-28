package pgx

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// Distinct from pgtest's session lock and from character-keyed xact locks.
	lockKey    int64 = 0x6576657377656570 // "evesweep"
	tryLockSQL       = `SELECT pg_try_advisory_lock($1)`
	unlockSQL        = `SELECT pg_advisory_unlock($1)`
)

var errPoolRequired = errors.New("sweeplock/pgx: pool is required")

type Lock struct {
	pool *pgxpool.Pool
	mu   sync.Mutex
	conn *pgxpool.Conn
}

func New(pool *pgxpool.Pool) (*Lock, error) {
	if pool == nil {
		return nil, errPoolRequired
	}

	return &Lock{pool: pool}, nil
}

func (l *Lock) Try(ctx context.Context) (bool, error) {
	conn, err := l.pool.Acquire(ctx)
	if err != nil {
		return false, wrap("Try", err)
	}
	var held bool
	if err := conn.QueryRow(ctx, tryLockSQL, lockKey).Scan(&held); err != nil {
		conn.Release()

		return false, wrap("Try", err)
	}
	if !held {
		conn.Release()

		return false, nil
	}
	l.mu.Lock()
	l.conn = conn
	l.mu.Unlock()

	return true, nil
}

func (l *Lock) Release(ctx context.Context) error {
	l.mu.Lock()
	conn := l.conn
	l.conn = nil
	l.mu.Unlock()
	if conn == nil {
		return nil
	}
	_, err := conn.Exec(context.WithoutCancel(ctx), unlockSQL, lockKey)
	conn.Release()

	return wrap("Release", err)
}

func wrap(op string, err error) error {
	if err == nil {
		return nil
	}

	return fmt.Errorf("sweeplock/pgx: %s: %w", op, err)
}

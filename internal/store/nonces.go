package store

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// WithNonceLock runs fn while holding a lock on address's nonce (a Postgres
// advisory lock, released when fn returns), so requests and instances sending
// for the same account at the same time take turns.
func (s *Store) WithNonceLock(ctx context.Context, address string, fn func() error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('fair-word-game nonce ' || $1))`, address)
		if err != nil {
			return err
		}
		return fn()
	})
}

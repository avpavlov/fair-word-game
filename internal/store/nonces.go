package store

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// WithNonce runs fn with the stored next nonce of address (0 for an account seen
// for the first time), holding a row lock on it, so instances sending for the
// same account at the same time wait for each other. fn returns the nonce it
// actually used; the next one is saved only if fn succeeds.
func (s *Store) WithNonce(ctx context.Context, address string,
	fn func(stored uint64) (used uint64, err error)) error {

	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx,
			`INSERT INTO nonces (address, next_nonce) VALUES ($1, 0) ON CONFLICT (address) DO NOTHING`,
			address)
		if err != nil {
			return err
		}
		var stored uint64
		err = tx.QueryRow(ctx, `SELECT next_nonce FROM nonces WHERE address = $1 FOR UPDATE`, address).Scan(&stored)
		if err != nil {
			return err
		}
		used, err := fn(stored)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE nonces SET next_nonce = $2 WHERE address = $1`, address, used+1)
		return err
	})
}

// ResetNonces forgets every stored nonce. After a chain wipe, every account's
// transaction count starts again from zero.
func (s *Store) ResetNonces(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM nonces`)
	return err
}

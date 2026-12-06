package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Guess statuses: a guess is stored as pending before its transaction is sent,
// gets the transaction's hash just before it is sent, and becomes committed once
// the transaction is mined. After the round's solution is revealed, it becomes
// revealed once it is revealed on chain too.
const (
	GuessPending   = "pending"
	GuessCommitted = "committed"
	GuessRevealed  = "revealed"
)

// Guess is a row of the guesses table.
type Guess struct {
	RoundID        int64
	Username       string
	EncryptedGuess []byte
	Status         string
	TxHash         string
}

// CreateGuess stores a guess. It returns ErrDuplicate if the player already
// has a guess in this round.
func (s *Store) CreateGuess(ctx context.Context, g Guess) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO guesses (round_id, username, encrypted_guess, status) VALUES ($1, $2, $3, $4)`,
		g.RoundID, g.Username, g.EncryptedGuess, g.Status)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "guesses_pkey" {
		return ErrDuplicate
	}
	return err
}

// UpdateGuessStatus sets a guess's status and the hash of its transaction. A
// revealed guess is final: it is left as it is.
func (s *Store) UpdateGuessStatus(ctx context.Context, roundID int64, username, status, txHash string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE guesses SET status = $3, tx_hash = $4 WHERE round_id = $1 AND username = $2 AND status <> $5`,
		roundID, username, status, txHash, GuessRevealed)
	return err
}

// DeleteGuess removes a guess, e.g. one the contract rejected.
func (s *Store) DeleteGuess(ctx context.Context, roundID int64, username string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM guesses WHERE round_id = $1 AND username = $2`, roundID, username)
	return err
}

// GetPendingGuesses returns the guesses still pending that were created before
// createdBefore.
func (s *Store) GetPendingGuesses(ctx context.Context, createdBefore time.Time) ([]Guess, error) {
	rows, err := s.pool.Query(ctx, selectGuesses+` WHERE status = $1 AND created_at < $2 ORDER BY round_id, username`,
		GuessPending, createdBefore)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanGuess)
}

// GetGuessesToReveal returns a round's guesses that are committed, or pending
// with a transaction hash (their transaction may be mined already).
func (s *Store) GetGuessesToReveal(ctx context.Context, roundID int64) ([]Guess, error) {
	rows, err := s.pool.Query(ctx,
		selectGuesses+` WHERE round_id = $1 AND (status = $2 OR (status = $3 AND tx_hash IS NOT NULL)) ORDER BY created_at`,
		roundID, GuessCommitted, GuessPending)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanGuess)
}

const selectGuesses = `SELECT round_id, username, encrypted_guess, status, coalesce(tx_hash, '') FROM guesses`

func scanGuess(row pgx.CollectableRow) (Guess, error) {
	var g Guess
	err := row.Scan(&g.RoundID, &g.Username, &g.EncryptedGuess, &g.Status, &g.TxHash)
	return g, err
}

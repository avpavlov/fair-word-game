package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Round statuses: a round is stored as pending before its transaction is sent,
// gets the transaction's hash just before it is sent, and becomes started once
// the transaction is mined. After the deadline, it becomes revealed once its
// solution is revealed on chain, and after the reveal window, finalized.
const (
	RoundPending   = "pending"
	RoundStarted   = "started"
	RoundRevealed  = "revealed"
	RoundFinalized = "finalized"
)

// Round is a row of the rounds table.
type Round struct {
	ID                int64
	DeploymentID      int64
	Deadline          time.Time
	EncryptedSolution []byte
	Status            string
	TxHash            string
}

// CreateRoundID reserves the id of a new round. The id is needed before the
// round is stored: it is part of the solution's hash and of its encryption.
func (s *Store) CreateRoundID(ctx context.Context) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx, `SELECT nextval(pg_get_serial_sequence('rounds', 'id'))`).Scan(&id)
	return id, err
}

// CreateRound stores a round.
func (s *Store) CreateRound(ctx context.Context, r Round) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO rounds (id, deployment_id, deadline, encrypted_solution, status)
		 VALUES ($1, $2, $3, $4, $5)`,
		r.ID, r.DeploymentID, r.Deadline, r.EncryptedSolution, r.Status)
	return err
}

// UpdateRoundStatus sets a round's status and the hash of its transaction.
func (s *Store) UpdateRoundStatus(ctx context.Context, id int64, status, txHash string) error {
	_, err := s.pool.Exec(ctx, `UPDATE rounds SET status = $2, tx_hash = $3 WHERE id = $1`, id, status, txHash)
	return err
}

// DeleteRound removes a round whose transaction will never be mined.
func (s *Store) DeleteRound(ctx context.Context, id int64) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM rounds WHERE id = $1`, id)
	return err
}

// GetPendingRounds returns the rounds still pending that were created before
// createdBefore, of every deployment.
func (s *Store) GetPendingRounds(ctx context.Context, createdBefore time.Time) ([]Round, error) {
	rows, err := s.pool.Query(ctx, selectRounds+` WHERE status = $1 AND created_at < $2 ORDER BY id`,
		RoundPending, createdBefore)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanRound)
}

// GetRound returns a round of the given deployment, or ErrNotFound.
func (s *Store) GetRound(ctx context.Context, deploymentID, id int64) (Round, error) {
	rows, err := s.pool.Query(ctx, selectRounds+` WHERE deployment_id = $1 AND id = $2`, deploymentID, id)
	if err != nil {
		return Round{}, err
	}
	r, err := pgx.CollectExactlyOneRow(rows, scanRound)
	if errors.Is(err, pgx.ErrNoRows) {
		return Round{}, ErrNotFound
	}
	return r, err
}

// GetOpenRounds returns the started rounds of the given deployment whose
// deadline is after now, newest first.
func (s *Store) GetOpenRounds(ctx context.Context, deploymentID int64, now time.Time) ([]Round, error) {
	rows, err := s.pool.Query(ctx,
		selectRounds+` WHERE deployment_id = $1 AND status = $2 AND deadline > $3 ORDER BY id DESC`,
		deploymentID, RoundStarted, now)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanRound)
}

// GetRoundsToReveal returns the rounds of the given deployment that are started
// or revealed, with a deadline between deadlineAfter and deadlineBefore.
func (s *Store) GetRoundsToReveal(ctx context.Context, deploymentID int64, deadlineAfter, deadlineBefore time.Time) ([]Round, error) {
	rows, err := s.pool.Query(ctx,
		selectRounds+` WHERE deployment_id = $1 AND status IN ($2, $3) AND deadline > $4 AND deadline < $5 ORDER BY id`,
		deploymentID, RoundStarted, RoundRevealed, deadlineAfter, deadlineBefore)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanRound)
}

// GetRoundsToFinalize returns the rounds of the given deployment that are
// started or revealed, with a deadline before deadlineBefore.
func (s *Store) GetRoundsToFinalize(ctx context.Context, deploymentID int64, deadlineBefore time.Time) ([]Round, error) {
	rows, err := s.pool.Query(ctx,
		selectRounds+` WHERE deployment_id = $1 AND status IN ($2, $3) AND deadline < $4 ORDER BY id`,
		deploymentID, RoundStarted, RoundRevealed, deadlineBefore)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanRound)
}

const selectRounds = `SELECT id, deployment_id, deadline, encrypted_solution, status, coalesce(tx_hash, '') FROM rounds`

func scanRound(row pgx.CollectableRow) (Round, error) {
	var r Round
	err := row.Scan(&r.ID, &r.DeploymentID, &r.Deadline, &r.EncryptedSolution, &r.Status, &r.TxHash)
	return r, err
}

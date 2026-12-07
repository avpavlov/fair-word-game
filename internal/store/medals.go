package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Medal is a row of the medals table.
type Medal struct {
	TokenID       int64
	RoundID       int64
	Rank          int
	Winner        string
	Holder        string
	PendingTxHash string // a transfer or burn sent but not settled yet; "" if none
}

// CreateMedal stores a medal, unless one with the same token id is stored already.
func (s *Store) CreateMedal(ctx context.Context, m Medal) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO medals (token_id, round_id, rank, winner, holder) VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (token_id) DO NOTHING`,
		m.TokenID, m.RoundID, m.Rank, m.Winner, m.Holder)
	return err
}

// GetMedal returns the medal tokenID of a round of the given deployment, or
// ErrNotFound.
func (s *Store) GetMedal(ctx context.Context, deploymentID, tokenID int64) (Medal, error) {
	rows, err := s.pool.Query(ctx, selectMedals+` WHERE r.deployment_id = $1 AND m.token_id = $2`, deploymentID, tokenID)
	if err != nil {
		return Medal{}, err
	}
	m, err := pgx.CollectExactlyOneRow(rows, scanMedal)
	if errors.Is(err, pgx.ErrNoRows) {
		return Medal{}, ErrNotFound
	}
	return m, err
}

// GetMedals returns the medals holder holds from rounds of the given
// deployment, newest round first.
func (s *Store) GetMedals(ctx context.Context, deploymentID int64, holder string) ([]Medal, error) {
	rows, err := s.pool.Query(ctx, selectMedals+` WHERE r.deployment_id = $1 AND m.holder = $2 ORDER BY m.token_id DESC`,
		deploymentID, holder)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanMedal)
}

// GetPendingMedals returns the medals of the given deployment with a transfer
// or burn sent before sentBefore and not settled yet.
func (s *Store) GetPendingMedals(ctx context.Context, deploymentID int64, sentBefore time.Time) ([]Medal, error) {
	rows, err := s.pool.Query(ctx,
		selectMedals+` WHERE r.deployment_id = $1 AND m.pending_tx_hash IS NOT NULL AND m.tx_sent < $2`, deploymentID, sentBefore)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanMedal)
}

// UpdateMedalPendingTxHash records a transfer or burn of the medal tokenID that is
// about to be sent, if holder still holds it and no other is pending. It
// returns false otherwise, and changes nothing.
func (s *Store) UpdateMedalPendingTxHash(ctx context.Context, tokenID int64, holder, txHash string) (bool, error) {
	tag, err := s.pool.Exec(ctx,
		`UPDATE medals SET pending_tx_hash = $3, tx_sent = now() WHERE token_id = $1 AND holder = $2 AND pending_tx_hash IS NULL`,
		tokenID, holder, txHash)
	return tag.RowsAffected() == 1, err
}

// UpdateMedalHolder sets who holds the medal tokenID, and clears its pending
// transfer or burn.
func (s *Store) UpdateMedalHolder(ctx context.Context, tokenID int64, holder string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE medals SET holder = $2, pending_tx_hash = NULL, tx_sent = NULL WHERE token_id = $1`, tokenID, holder)
	return err
}

// DeleteMedal deletes the medal tokenID: it was burned.
func (s *Store) DeleteMedal(ctx context.Context, tokenID int64) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM medals WHERE token_id = $1`, tokenID)
	return err
}

const selectMedals = `SELECT m.token_id, m.round_id, m.rank, m.winner, m.holder, coalesce(m.pending_tx_hash, '')
	FROM medals m JOIN rounds r ON r.id = m.round_id`

func scanMedal(row pgx.CollectableRow) (Medal, error) {
	var m Medal
	err := row.Scan(&m.TokenID, &m.RoundID, &m.Rank, &m.Winner, &m.Holder, &m.PendingTxHash)
	return m, err
}

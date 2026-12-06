package store

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Medal is a row of the medals table.
type Medal struct {
	TokenID int64
	RoundID int64
	Rank    int
	Winner  string
	Holder  string
}

// CreateMedal stores a medal, unless one with the same token id is stored already.
func (s *Store) CreateMedal(ctx context.Context, m Medal) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO medals (token_id, round_id, rank, winner, holder) VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (token_id) DO NOTHING`,
		m.TokenID, m.RoundID, m.Rank, m.Winner, m.Holder)
	return err
}

// GetMedals returns the medals holder holds from rounds of the given
// deployment, newest round first.
func (s *Store) GetMedals(ctx context.Context, deploymentID int64, holder string) ([]Medal, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT m.token_id, m.round_id, m.rank, m.winner, m.holder FROM medals m
		 JOIN rounds r ON r.id = m.round_id
		 WHERE r.deployment_id = $1 AND m.holder = $2 ORDER BY m.token_id DESC`,
		deploymentID, holder)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Medal, error) {
		var m Medal
		err := row.Scan(&m.TokenID, &m.RoundID, &m.Rank, &m.Winner, &m.Holder)
		return m, err
	})
}

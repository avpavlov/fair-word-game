package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// ServiceAccount is the service's own Ethereum account.
type ServiceAccount struct {
	Address      string
	EncryptedKey []byte
}

// GetOrCreateServiceAccount stores candidate if there is no service account yet,
// then returns the stored one. Instances starting together are safe: only one
// INSERT can win, and all of them get the winner.
func (s *Store) GetOrCreateServiceAccount(ctx context.Context, candidate ServiceAccount) (ServiceAccount, error) {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO service_account (address, encrypted_key) VALUES ($1, $2) ON CONFLICT (id) DO NOTHING`,
		candidate.Address, candidate.EncryptedKey)
	if err != nil {
		return ServiceAccount{}, err
	}
	var a ServiceAccount
	err = s.pool.QueryRow(ctx, `SELECT address, encrypted_key FROM service_account`).Scan(&a.Address, &a.EncryptedKey)
	return a, err
}

// Deployment is a row of the deployments table.
type Deployment struct {
	ID      int64
	Address string // the WordGame contract
	Medals  string // the Medals contract
}

// GetLatestDeployment returns the current deployment, or ErrNotFound if the
// contracts were never deployed.
func (s *Store) GetLatestDeployment(ctx context.Context) (Deployment, error) {
	var d Deployment
	err := s.pool.QueryRow(ctx, `SELECT id, address, medals FROM deployments ORDER BY id DESC LIMIT 1`).
		Scan(&d.ID, &d.Address, &d.Medals)
	if errors.Is(err, pgx.ErrNoRows) {
		return Deployment{}, ErrNotFound
	}
	return d, err
}

// CreateDeployment records a new deployment and returns its id.
func (s *Store) CreateDeployment(ctx context.Context, address, medals string) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx, `INSERT INTO deployments (address, medals) VALUES ($1, $2) RETURNING id`,
		address, medals).Scan(&id)
	return id, err
}

// WithDeployLock runs fn while holding a Postgres advisory lock (a named lock,
// not tied to any table), so instances that start together deploy one at a time.
func (s *Store) WithDeployLock(ctx context.Context, fn func() error) error {
	// An advisory lock belongs to a database session, so keep one connection.
	conn, err := s.pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock(hashtext('fair-word-game deploy'))`); err != nil {
		return err
	}
	defer conn.Exec(context.Background(), `SELECT pg_advisory_unlock(hashtext('fair-word-game deploy'))`)
	return fn()
}

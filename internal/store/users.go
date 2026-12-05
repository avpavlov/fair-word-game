package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

// User is a row of the users table.
type User struct {
	Username     string
	Role         string
	Address      string // Ethereum address, 0x-prefixed
	EncryptedKey []byte // private key, encrypted by the keystore
	APIKeyHash   []byte
}

// CreateUser adds a user. It returns ErrDuplicate if the username is taken.
func (s *Store) CreateUser(ctx context.Context, u User) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO users (username, role, address, encrypted_key, api_key_hash)
		 VALUES ($1, $2, $3, $4, $5)`,
		u.Username, u.Role, u.Address, u.EncryptedKey, u.APIKeyHash)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "users_pkey" {
		return ErrDuplicate
	}
	return err
}

// GetOrCreateUser stores candidate if its username doesn't exist yet, then
// returns the stored user. Instances starting together are safe: only one can
// create it, and all of them get the same user.
func (s *Store) GetOrCreateUser(ctx context.Context, candidate User) (User, error) {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO users (username, role, address, encrypted_key, api_key_hash)
		 VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (username) DO NOTHING`,
		candidate.Username, candidate.Role, candidate.Address, candidate.EncryptedKey, candidate.APIKeyHash)
	if err != nil {
		return User{}, err
	}
	var u User
	err = s.pool.QueryRow(ctx,
		`SELECT username, role, address, encrypted_key, api_key_hash FROM users WHERE username = $1`,
		candidate.Username).Scan(&u.Username, &u.Role, &u.Address, &u.EncryptedKey, &u.APIKeyHash)
	return u, err
}

// UpdateAPIKeyHash replaces a user's API key hash.
func (s *Store) UpdateAPIKeyHash(ctx context.Context, username string, apiKeyHash []byte) error {
	_, err := s.pool.Exec(ctx, `UPDATE users SET api_key_hash = $2 WHERE username = $1`, username, apiKeyHash)
	return err
}

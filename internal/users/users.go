// Package users registers players and creates the gamemaster. Each user gets an
// Ethereum account, whose private key is stored encrypted, and an API key, of
// which only a hash is stored.
package users

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"regexp"

	ethcommon "github.com/ethereum/go-ethereum/common"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/avpavlov/fair-word-game/internal/keystore"
)

const (
	RolePlayer     = "player"
	RoleGamemaster = "gamemaster"

	// GamemasterUsername is the single gamemaster, created on startup.
	GamemasterUsername = "gamemaster"
)

var (
	ErrInvalidUsername = errors.New("username must be 3-32 characters: lowercase letters, digits or _")
	ErrUsernameTaken   = errors.New("username is taken")
)

var validUsername = regexp.MustCompile(`^[a-z0-9_]{3,32}$`)

type User struct {
	Username string
	Role     string
	Address  ethcommon.Address
}

type Store struct {
	db *pgxpool.Pool
	ks *keystore.Keystore
}

func NewStore(db *pgxpool.Pool, ks *keystore.Keystore) *Store {
	return &Store{db: db, ks: ks}
}

// Register creates a player. The API key is returned only here; the database
// keeps just its hash.
func (s *Store) Register(ctx context.Context, username string) (User, string, error) {
	if !validUsername.MatchString(username) {
		return User{}, "", ErrInvalidUsername
	}
	key, address, err := keystore.NewAccount()
	if err != nil {
		return User{}, "", err
	}
	apiKey := newAPIKey()

	_, err = s.db.Exec(ctx,
		`INSERT INTO users (username, role, address, encrypted_key, api_key_hash)
		 VALUES ($1, $2, $3, $4, $5)`,
		username, RolePlayer, address.Hex(), s.ks.SealKey(key), HashAPIKey(apiKey))
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "users_pkey" {
		return User{}, "", ErrUsernameTaken
	}
	if err != nil {
		return User{}, "", err
	}
	return User{Username: username, Role: RolePlayer, Address: address}, apiKey, nil
}

// EnsureGamemaster creates the gamemaster if it doesn't exist yet, and sets its
// API key. It runs on every start, so changing the key in the environment rotates
// it. Instances starting together are safe: only one INSERT can win.
func (s *Store) EnsureGamemaster(ctx context.Context, apiKey string) error {
	key, address, err := keystore.NewAccount()
	if err != nil {
		return err
	}
	_, err = s.db.Exec(ctx,
		`INSERT INTO users (username, role, address, encrypted_key, api_key_hash)
		 VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (username) DO NOTHING`,
		GamemasterUsername, RoleGamemaster, address.Hex(), s.ks.SealKey(key), HashAPIKey(apiKey))
	if err != nil {
		return err
	}
	_, err = s.db.Exec(ctx,
		`UPDATE users SET api_key_hash = $2 WHERE username = $1`,
		GamemasterUsername, HashAPIKey(apiKey))
	return err
}

// newAPIKey returns 32 random bytes as hex: too long to guess, so a plain
// SHA-256 is enough to store it (no slow password hash needed).
func newAPIKey() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand never fails on supported platforms
	}
	return hex.EncodeToString(b)
}

func HashAPIKey(apiKey string) []byte {
	h := sha256.Sum256([]byte(apiKey))
	return h[:]
}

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

	"github.com/avpavlov/fair-word-game/internal/keystore"
	"github.com/avpavlov/fair-word-game/internal/store"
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

type Service struct {
	store *store.Store
	ks    *keystore.Keystore
}

func NewService(st *store.Store, ks *keystore.Keystore) *Service {
	return &Service{store: st, ks: ks}
}

// Register creates a player. The API key is returned only here; the database
// keeps just its hash.
func (s *Service) Register(ctx context.Context, username string) (User, string, error) {
	if !validUsername.MatchString(username) {
		return User{}, "", ErrInvalidUsername
	}
	key, address, err := keystore.NewAccount()
	if err != nil {
		return User{}, "", err
	}
	apiKey := newAPIKey()

	err = s.store.CreateUser(ctx, store.User{
		Username:     username,
		Role:         RolePlayer,
		Address:      address.Hex(),
		EncryptedKey: s.ks.SealKey(key),
		APIKeyHash:   HashAPIKey(apiKey),
	})
	if errors.Is(err, store.ErrDuplicate) {
		return User{}, "", ErrUsernameTaken
	}
	if err != nil {
		return User{}, "", err
	}
	return User{Username: username, Role: RolePlayer, Address: address}, apiKey, nil
}

// GetOrCreateGamemaster returns the gamemaster, creating it on first start, and
// sets its API key. It runs on every start, so changing the key in the
// environment rotates it; the gamemaster's account stays the same.
func (s *Service) GetOrCreateGamemaster(ctx context.Context, apiKey string) (User, error) {
	key, address, err := keystore.NewAccount()
	if err != nil {
		return User{}, err
	}
	stored, err := s.store.GetOrCreateUser(ctx, store.User{
		Username:     GamemasterUsername,
		Role:         RoleGamemaster,
		Address:      address.Hex(),
		EncryptedKey: s.ks.SealKey(key),
		APIKeyHash:   HashAPIKey(apiKey),
	})
	if err != nil {
		return User{}, err
	}
	if err := s.store.UpdateAPIKeyHash(ctx, GamemasterUsername, HashAPIKey(apiKey)); err != nil {
		return User{}, err
	}
	return User{Username: stored.Username, Role: stored.Role, Address: ethcommon.HexToAddress(stored.Address)}, nil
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

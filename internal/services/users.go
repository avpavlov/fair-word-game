package services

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

	// gamemasterUsername is the single gamemaster, created on startup.
	gamemasterUsername = "gamemaster"
)

var validUsername = regexp.MustCompile(`^[a-z0-9_]{3,32}$`)

type User struct {
	Username string
	Role     string
	Address  ethcommon.Address
}

// UserService registers players and creates the gamemaster. Each user gets an
// Ethereum account, whose private key is stored encrypted, and an API key, of
// which only a hash is stored.
type UserService struct {
	store    *store.Store
	keystore *keystore.Keystore
}

func NewUserService(st *store.Store, keystore *keystore.Keystore) *UserService {
	return &UserService{store: st, keystore: keystore}
}

// Register creates a player. The API key is returned only here; the database
// keeps just its hash.
func (s *UserService) Register(ctx context.Context, username string) (User, string, error) {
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
		EncryptedKey: s.keystore.SealKey(key),
		APIKeyHash:   hashAPIKey(apiKey),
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
func (s *UserService) GetOrCreateGamemaster(ctx context.Context, apiKey string) (User, error) {
	key, address, err := keystore.NewAccount()
	if err != nil {
		return User{}, err
	}
	stored, err := s.store.GetOrCreateUser(ctx, store.User{
		Username:     gamemasterUsername,
		Role:         RoleGamemaster,
		Address:      address.Hex(),
		EncryptedKey: s.keystore.SealKey(key),
		APIKeyHash:   hashAPIKey(apiKey),
	})
	if err != nil {
		return User{}, err
	}
	if err := s.store.UpdateAPIKeyHash(ctx, gamemasterUsername, hashAPIKey(apiKey)); err != nil {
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

func hashAPIKey(apiKey string) []byte {
	h := sha256.Sum256([]byte(apiKey))
	return h[:]
}

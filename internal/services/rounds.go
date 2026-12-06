package services

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	ethcommon "github.com/ethereum/go-ethereum/common"

	"github.com/avpavlov/fair-word-game/internal/blockchain"
	"github.com/avpavlov/fair-word-game/internal/keystore"
	"github.com/avpavlov/fair-word-game/internal/store"
)

const (
	// Besu checks a transaction against a block about 12 seconds ahead, so a
	// deadline closer than that already counts as passed.
	minSeconds = 30
	maxSeconds = 7 * 24 * 60 * 60 // a week
)

var validWord = regexp.MustCompile(`^[A-Za-z]{5}$`)

type Round struct {
	ID       int64
	Deadline time.Time
}

// RoundService starts rounds and reads them. Only the solution's hash goes on
// chain; the word and its salt stay in the database, encrypted, until the
// service reveals them after the deadline.
type RoundService struct {
	store        *store.Store
	keystore     *keystore.Keystore
	users        *UserService
	blockchain   *blockchain.Blockchain
	deploymentID int64             // the deployment rounds belong to
	wordGame     ethcommon.Address // its WordGame contract
}

func NewRoundService(st *store.Store, keystore *keystore.Keystore, us *UserService, blockchain *blockchain.Blockchain,
	deploymentID int64, wordGame ethcommon.Address) *RoundService {
	return &RoundService{store: st, keystore: keystore, users: us, blockchain: blockchain, deploymentID: deploymentID, wordGame: wordGame}
}

// StartRound starts a round with solution as its word, open for guesses for the
// given number of seconds. The gamemaster signs the transaction. It returns once
// the transaction is mined, or ErrNotMined if that takes too long.
func (s *RoundService) StartRound(ctx context.Context, gamemaster User, solution string, seconds int) (Round, error) {
	if !validWord.MatchString(solution) {
		return Round{}, ErrInvalidWord
	}
	if seconds < minSeconds || seconds > maxSeconds {
		return Round{}, ErrInvalidSeconds
	}
	word := strings.ToLower(solution) // case-insensitive: guesses are lowercased too
	key, err := s.users.getSigningKey(ctx, gamemaster.Username)
	if err != nil {
		return Round{}, err
	}

	id, err := s.store.CreateRoundID(ctx)
	if err != nil {
		return Round{}, err
	}
	// The salt keeps the hash from being guessed: without it, anyone could hash
	// every five-letter word and find the one that matches.
	var salt [32]byte
	if _, err := rand.Read(salt[:]); err != nil {
		return Round{}, err
	}
	commit, err := blockchain.SolutionCommitment(word, salt, uint64(id))
	if err != nil {
		return Round{}, err
	}
	deadline := time.Now().Add(time.Duration(seconds) * time.Second).Truncate(time.Second)
	data, err := blockchain.StartRoundData(uint64(id), commit, uint64(deadline.Unix()))
	if err != nil {
		return Round{}, err
	}

	// Stored before sending, so the solution is never lost: if the transaction
	// is mined but this request fails, the round can still be revealed.
	err = s.store.CreateRound(ctx, store.Round{
		ID:                id,
		DeploymentID:      s.deploymentID,
		Deadline:          deadline,
		EncryptedSolution: s.keystore.SealSaltedWord(salt, word, solutionLabel(id)),
		Status:            store.RoundPending,
	})
	if err != nil {
		return Round{}, err
	}
	saveHash := func(hash ethcommon.Hash) error {
		return s.store.UpdateRoundStatus(ctx, id, store.RoundPending, hash.Hex())
	}
	receipt, err := s.blockchain.Send(ctx, key, &s.wordGame, data, saveHash)
	if errors.Is(err, blockchain.ErrNotMined) {
		return Round{}, fmt.Errorf("%w: %w", ErrNotMined, err) // the round stays pending; Reconcile settles it
	}
	if err != nil {
		return Round{}, err // the round stays pending; Reconcile settles it
	}
	if err := s.store.UpdateRoundStatus(ctx, id, store.RoundStarted, receipt.TxHash.Hex()); err != nil {
		return Round{}, err
	}
	return Round{ID: id, Deadline: deadline}, nil
}

// solutionLabel is what a round's solution is sealed under in the keystore.
func solutionLabel(roundID int64) string {
	return fmt.Sprintf("round %d solution", roundID)
}

// GetRound returns a round of the current deployment that was started (its
// transaction is mined), or ErrRoundNotFound.
func (s *RoundService) GetRound(ctx context.Context, id int64) (Round, error) {
	r, err := s.store.GetRound(ctx, s.deploymentID, id)
	if errors.Is(err, store.ErrNotFound) || (err == nil && r.Status == store.RoundPending) {
		return Round{}, ErrRoundNotFound
	}
	if err != nil {
		return Round{}, err
	}
	return Round{ID: r.ID, Deadline: r.Deadline}, nil
}

// GetOpenRounds returns the rounds still open for guesses, newest first.
func (s *RoundService) GetOpenRounds(ctx context.Context) ([]Round, error) {
	stored, err := s.store.GetOpenRounds(ctx, s.deploymentID, time.Now())
	if err != nil {
		return nil, err
	}
	open := make([]Round, len(stored))
	for i, r := range stored {
		open[i] = Round{ID: r.ID, Deadline: r.Deadline}
	}
	return open, nil
}

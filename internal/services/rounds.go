package services

import (
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	ethcommon "github.com/ethereum/go-ethereum/common"

	"github.com/avpavlov/fair-word-game/internal/blockchain"
	"github.com/avpavlov/fair-word-game/internal/keystore"
	"github.com/avpavlov/fair-word-game/internal/store"
)

const (
	minSeconds = 30               // long enough to play
	maxSeconds = 7 * 24 * 60 * 60 // a week
)

// deadlineMargin is how long after a deadline a step that needs it passed is
// sent. The gas estimate runs against the latest block, which can be up to a
// block (2 seconds) old, and Besu's clock may differ from ours by a second.
const deadlineMargin = 3 * time.Second

var validWord = regexp.MustCompile(`^[A-Za-z]{5}$`)

type Round struct {
	ID       int64
	Deadline time.Time
}

// RoundService starts rounds, reads them, and finalizes them when their reveal
// window is over. Only the solution's hash goes on chain; the word and its salt
// stay in the database, encrypted, until the service reveals them after the
// deadline.
type RoundService struct {
	store        *store.Store
	keystore     *keystore.Keystore
	users        *UserService
	blockchain   *blockchain.Blockchain
	serviceKey   *ecdsa.PrivateKey // the service account's key, which finalizes rounds
	deploymentID int64             // the deployment rounds belong to
	wordGame     ethcommon.Address // its WordGame contract
	revealWindow time.Duration     // how long after its deadline a round can be revealed
}

func NewRoundService(st *store.Store, keystore *keystore.Keystore, us *UserService, blockchain *blockchain.Blockchain,
	serviceKey *ecdsa.PrivateKey, deploymentID int64, wordGame ethcommon.Address, revealWindow time.Duration) *RoundService {
	return &RoundService{store: st, keystore: keystore, users: us, blockchain: blockchain, serviceKey: serviceKey,
		deploymentID: deploymentID, wordGame: wordGame, revealWindow: revealWindow}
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
	data, err := blockchain.RoundStartData(uint64(id), commit, uint64(deadline.Unix()))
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

// Finalize does one pass over the rounds whose reveal window is over, one after
// another. finalize mints the medals of a round whose solution was revealed, and
// voids one whose solution wasn't; either way the round becomes finalized. A
// failed round is logged and tried again by the next pass.
//
// Every instance runs it, without a lock: if another instance finalized a round
// first, the contract says so, and the medals are read from the chain the same.
func (s *RoundService) Finalize(ctx context.Context, log *slog.Logger) error {
	rounds, err := s.store.GetRoundsToFinalize(ctx, s.deploymentID, time.Now().Add(-s.revealWindow-deadlineMargin))
	if err != nil {
		return err
	}
	for _, r := range rounds {
		medals, err := s.finalize(ctx, log, r)
		switch {
		case err != nil:
			log.Warn("finalize: round not finalized", "round", r.ID, "err", err)
		case r.Status == store.RoundStarted:
			// The service could not reveal the solution in the whole window.
			log.Warn("finalize: round voided, its solution was never revealed", "round", r.ID)
		default:
			log.Info("finalize: round finalized", "round", r.ID, "medals", medals)
		}
	}
	return nil
}

// finalize finalizes a round and stores its medals. It returns how many it stored.
func (s *RoundService) finalize(ctx context.Context, log *slog.Logger, r store.Round) (int, error) {
	data, err := blockchain.RoundFinalizationData(uint64(r.ID))
	if err != nil {
		return 0, err
	}
	_, err = s.blockchain.Send(ctx, s.serviceKey, &s.wordGame, data, nil)
	if err != nil && blockchain.RejectedBy(err) != "RoundAlreadyFinalized" {
		return 0, err
	}

	// Read from the chain, so medals minted by another instance's finalize, or
	// by ours before a crash, are stored too.
	awarded, err := s.blockchain.GetAwardedMedals(ctx, s.wordGame, uint64(r.ID))
	if err != nil {
		return 0, err
	}
	stored := 0
	for _, m := range awarded {
		winner, err := s.store.GetUserByAddress(ctx, m.Player.Hex())
		if errors.Is(err, store.ErrNotFound) {
			// Anyone can guess on chain, bypassing the service. The other medals
			// are still stored.
			log.Warn("finalize: medal won by an account that is not a player, not stored",
				"round", r.ID, "rank", m.Rank, "address", m.Player.Hex())
			continue
		}
		if err != nil {
			return 0, err
		}
		err = s.store.CreateMedal(ctx, store.Medal{
			TokenID: int64(m.TokenID),
			RoundID: r.ID,
			Rank:    int(m.Rank),
			Winner:  winner.Username,
			Holder:  winner.Username, // until it is transferred
		})
		if err != nil {
			return 0, err
		}
		stored++
	}
	return stored, s.store.UpdateRoundStatus(ctx, r.ID, store.RoundFinalized, r.TxHash)
}

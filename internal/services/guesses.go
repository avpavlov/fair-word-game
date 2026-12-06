package services

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"time"

	ethcommon "github.com/ethereum/go-ethereum/common"

	"github.com/avpavlov/fair-word-game/internal/blockchain"
	"github.com/avpavlov/fair-word-game/internal/keystore"
	"github.com/avpavlov/fair-word-game/internal/store"
)

// GuessService commits players' guesses. Only a guess's hash goes on chain; the
// word and its salt stay in the database, encrypted, until the service reveals
// the guess.
type GuessService struct {
	store      *store.Store
	keystore   *keystore.Keystore
	users      *UserService
	rounds     *RoundService
	blockchain *blockchain.Blockchain
	wordGame   ethcommon.Address // the WordGame contract
}

func NewGuessService(st *store.Store, keystore *keystore.Keystore, us *UserService, rs *RoundService,
	blockchain *blockchain.Blockchain, wordGame ethcommon.Address) *GuessService {
	return &GuessService{store: st, keystore: keystore, users: us, rounds: rs, blockchain: blockchain, wordGame: wordGame}
}

// rejection turns the contract's error into one of this package's, so a
// problem gets the same error whether the database or the contract caught it.
func rejection(data []byte) error {
	name, args := blockchain.DecodeError(data)
	switch {
	case name == "GuessAlreadyCommitted":
		return ErrAlreadyGuessed
	case name == "RoundNotFound":
		return ErrRoundNotFound
	case name == "DeadlinePassed" && len(args) > 0:
		roundID, _ := args[0].(uint64)
		return deadlinePassed(roundID)
	case name == "":
		return &RejectedError{Reason: "rejected by the contract"}
	}
	return &RejectedError{Reason: name} // an error no request expects: its name says enough for the logs
}

func deadlinePassed(roundID uint64) error {
	return &RejectedError{Reason: fmt.Sprintf("the deadline of round %d has passed", roundID)}
}

// guessLabel is what a player's guess is sealed under in the keystore.
func guessLabel(roundID int64, username string) string {
	return fmt.Sprintf("round %d guess by %s", roundID, username)
}

// CommitGuess commits a player's guess in a round. The player signs the
// transaction. It returns once the transaction is mined, or
// ErrNotMined if that takes too long.
func (s *GuessService) CommitGuess(ctx context.Context, player User, roundID int64, guess string) error {
	if !validWord.MatchString(guess) {
		return ErrInvalidWord
	}
	word := strings.ToLower(guess)
	round, err := s.rounds.GetRound(ctx, roundID)
	if err != nil {
		return err
	}
	key, err := s.users.getSigningKey(ctx, player.Username)
	if err != nil {
		return err
	}

	var salt [32]byte
	if _, err := rand.Read(salt[:]); err != nil {
		return err
	}
	commit, err := blockchain.GuessCommitment(word, salt, uint64(roundID), player.Address)
	if err != nil {
		return err
	}
	data, err := blockchain.GuessCommitData(uint64(roundID), commit)
	if err != nil {
		return err
	}

	// Stored before sending, like a round's solution, so the guess can still be
	// revealed if the transaction is mined but this request fails. One guess per
	// player and round: the database turns away a second one before it is sent.
	err = s.store.CreateGuess(ctx, store.Guess{
		RoundID:        roundID,
		Username:       player.Username,
		EncryptedGuess: s.keystore.SealSaltedWord(salt, word, guessLabel(roundID, player.Username)),
		Status:         store.GuessPending,
	})
	if errors.Is(err, store.ErrDuplicate) {
		return ErrAlreadyGuessed
	}
	if err != nil {
		return err
	}

	hashSaved := false // no hash: the transaction was never sent
	saveHash := func(hash ethcommon.Hash) error {
		err := s.store.UpdateGuessStatus(ctx, roundID, player.Username, store.GuessPending, hash.Hex())
		hashSaved = err == nil
		return err
	}
	receipt, err := s.blockchain.Send(ctx, key, &s.wordGame, data, saveHash)
	var revert *blockchain.RevertError
	if errors.As(err, &revert) || (err != nil && !hashSaved) {
		// Nothing is on chain, so the guess is forgotten and the player can try again.
		if err := s.store.DeleteGuess(ctx, roundID, player.Username); err != nil {
			return err
		}
		if revert != nil && len(revert.Data) == 0 && !time.Now().Before(round.Deadline) {
			// Passed the estimate, against the last block before the deadline,
			// but mined after it: the contract gives no reason then.
			return deadlinePassed(uint64(roundID))
		}
		if revert != nil {
			return rejection(revert.Data)
		}
		return err
	}
	if errors.Is(err, blockchain.ErrNotMined) {
		return fmt.Errorf("%w: %w", ErrNotMined, err) // the guess stays pending; Reconcile settles it
	}
	if err != nil {
		return err // the guess stays pending; Reconcile settles it
	}
	return s.store.UpdateGuessStatus(ctx, roundID, player.Username, store.GuessCommitted, receipt.TxHash.Hex())
}

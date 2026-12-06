package services

import (
	"context"
	"crypto/ecdsa"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	ethcommon "github.com/ethereum/go-ethereum/common"

	"github.com/avpavlov/fair-word-game/internal/blockchain"
	"github.com/avpavlov/fair-word-game/internal/keystore"
	"github.com/avpavlov/fair-word-game/internal/store"
)

// revealDelay is how long after a round's deadline its solution is revealed:
// the block that mines the reveal must be past the deadline.
const revealDelay = 3 * time.Second

// RevealService reveals, after each round's deadline, its solution with the
// gamemaster's key, then every guess in it with each player's key. The contract
// compares them and ranks the correct guesses.
//
// Every instance runs it, without a lock. Two instances may send the same
// reveal: the contract rejects the second as already revealed, which counts as
// done. A pass that stopped half-way is finished by the next one the same way.
type RevealService struct {
	store        *store.Store
	keystore     *keystore.Keystore
	users        *UserService
	blockchain   *blockchain.Blockchain
	deploymentID int64             // the deployment rounds belong to
	wordGame     ethcommon.Address // its WordGame contract
	revealWindow time.Duration     // how long after its deadline a round can be revealed
}

func NewRevealService(st *store.Store, keystore *keystore.Keystore, us *UserService, blockchain *blockchain.Blockchain,
	deploymentID int64, wordGame ethcommon.Address, revealWindow time.Duration) *RevealService {
	return &RevealService{store: st, keystore: keystore, users: us, blockchain: blockchain,
		deploymentID: deploymentID, wordGame: wordGame, revealWindow: revealWindow}
}

// Reveal does one pass over the rounds in their reveal window: the solution if
// it is not revealed yet, then the guesses not revealed yet, all at once (each
// player is a different account, so they don't wait for each other). A failed
// reveal is logged and tried again by the next pass.
func (s *RevealService) Reveal(ctx context.Context, log *slog.Logger) error {
	now := time.Now()
	rounds, err := s.store.GetRoundsToReveal(ctx, s.deploymentID, now.Add(-s.revealWindow), now.Add(-revealDelay))
	if err != nil {
		return err
	}
	for _, r := range rounds {
		if r.Status == store.RoundStarted {
			if err := s.revealSolution(ctx, r); err != nil {
				log.Warn("reveal: solution not revealed", "round", r.ID, "err", err)
				continue // guesses can't be revealed before the solution
			}
			log.Info("reveal: solution revealed", "round", r.ID)
		}

		guesses, err := s.store.GetGuessesToReveal(ctx, r.ID)
		if err != nil {
			return err
		}
		var wg sync.WaitGroup
		for _, g := range guesses {
			wg.Go(func() {
				revealed, err := s.revealGuess(ctx, g)
				switch {
				case err != nil:
					log.Warn("reveal: guess not revealed", "round", g.RoundID, "player", g.Username, "err", err)
				case revealed:
					log.Info("reveal: guess revealed", "round", g.RoundID, "player", g.Username)
				}
			})
		}
		wg.Wait()
	}
	return nil
}

func (s *RevealService) revealSolution(ctx context.Context, r store.Round) error {
	salt, word, err := s.keystore.OpenSaltedWord(r.EncryptedSolution, solutionLabel(r.ID))
	if err != nil {
		return err
	}
	key, err := s.users.getSigningKey(ctx, gamemasterUsername)
	if err != nil {
		return err
	}
	data, err := blockchain.SolutionRevealData(uint64(r.ID), word, salt)
	if err != nil {
		return err
	}
	if rejectedBy, err := s.send(ctx, key, data); err != nil && rejectedBy != "SolutionAlreadyRevealed" {
		return err
	}
	return s.store.UpdateRoundStatus(ctx, r.ID, store.RoundRevealed, r.TxHash)
}

// revealGuess reveals a guess. It returns false, and no error, for a guess whose
// commit is not mined yet: the next pass tries again.
func (s *RevealService) revealGuess(ctx context.Context, g store.Guess) (bool, error) {
	salt, word, err := s.keystore.OpenSaltedWord(g.EncryptedGuess, guessLabel(g.RoundID, g.Username))
	if err != nil {
		return false, err
	}
	key, err := s.users.getSigningKey(ctx, g.Username)
	if err != nil {
		return false, err
	}
	data, err := blockchain.GuessRevealData(uint64(g.RoundID), word, salt)
	if err != nil {
		return false, err
	}
	rejectedBy, err := s.send(ctx, key, data)
	switch {
	case rejectedBy == "GuessNotCommitted":
		return false, nil
	case err != nil && rejectedBy != "GuessAlreadyRevealed":
		return false, err
	}
	return true, s.store.UpdateGuessStatus(ctx, g.RoundID, g.Username, store.GuessRevealed, g.TxHash)
}

// send sends a reveal and waits until it is mined. If the contract rejects it
// before it is sent, rejectedBy is the contract error's name, e.g.
// "GuessAlreadyRevealed". Rejected only when mined, it has no name: most likely
// another instance revealed the same thing first, and the next pass sees it.
func (s *RevealService) send(ctx context.Context, key *ecdsa.PrivateKey, data []byte) (rejectedBy string, err error) {
	_, err = s.blockchain.Send(ctx, key, &s.wordGame, data, nil)
	var revert *blockchain.RevertError
	if errors.As(err, &revert) && len(revert.Data) > 0 {
		rejectedBy, _ = blockchain.DecodeError(revert.Data)
		return rejectedBy, fmt.Errorf("%w: %s", err, rejectedBy)
	}
	return "", err
}

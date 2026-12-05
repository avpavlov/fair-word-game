package services

import (
	"context"
	"log/slog"
	"time"

	ethcommon "github.com/ethereum/go-ethereum/common"

	"github.com/avpavlov/fair-word-game/internal/blockchain"
	"github.com/avpavlov/fair-word-game/internal/store"
)

// Reconciling settles the rows a request left pending: it timed out (504) or
// its instance stopped. It asks the chain what happened to each row's
// transaction:
//
//   - mined: the row gets the status the request would have given it;
//   - rejected when mined, never sent, or dropped by the node: it will never be
//     mined, so the row is deleted;
//   - still waiting in the node's queue: the row is left for the next run.
//
// Only rows older than olderThan are looked at, so requests still waiting for
// their transaction are left alone. Every instance runs it; two instances
// settling the same row write the same result, so no lock is needed.

// Reconcile settles pending rounds (see above).
func (s *RoundService) Reconcile(ctx context.Context, olderThan time.Duration, log *slog.Logger) error {
	rounds, err := s.store.GetPendingRounds(ctx, time.Now().Add(-olderThan))
	if err != nil {
		return err
	}
	for _, r := range rounds {
		state, err := txState(ctx, s.blockchain, r.TxHash)
		if err != nil {
			return err // unknown is not the same as "never mined": try again next run
		}
		switch state {
		case blockchain.TxMined:
			err = s.store.UpdateRoundStatus(ctx, r.ID, store.RoundStarted, r.TxHash)
			log.Info("reconcile: round started", "round", r.ID)
		case blockchain.TxReverted, blockchain.TxUnknown:
			err = s.store.DeleteRound(ctx, r.ID)
			log.Info("reconcile: round deleted, its transaction will never be mined", "round", r.ID)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// Reconcile settles pending guesses (see above).
func (s *GuessService) Reconcile(ctx context.Context, olderThan time.Duration, log *slog.Logger) error {
	guesses, err := s.store.GetPendingGuesses(ctx, time.Now().Add(-olderThan))
	if err != nil {
		return err
	}
	for _, g := range guesses {
		state, err := txState(ctx, s.blockchain, g.TxHash)
		if err != nil {
			return err // unknown is not the same as "never mined": try again next run
		}
		switch state {
		case blockchain.TxMined:
			err = s.store.UpdateGuessStatus(ctx, g.RoundID, g.Username, store.GuessCommitted, g.TxHash)
			log.Info("reconcile: guess committed", "round", g.RoundID, "player", g.Username)
		case blockchain.TxReverted, blockchain.TxUnknown:
			err = s.store.DeleteGuess(ctx, g.RoundID, g.Username)
			log.Info("reconcile: guess deleted, its transaction will never be mined", "round", g.RoundID, "player", g.Username)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// txState asks the chain about a row's transaction. A row without a hash never
// got as far as sending it.
func txState(ctx context.Context, bc *blockchain.Blockchain, txHash string) (blockchain.TxState, error) {
	if txHash == "" {
		return blockchain.TxUnknown, nil
	}
	return bc.GetTxState(ctx, ethcommon.HexToHash(txHash))
}

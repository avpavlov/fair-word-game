package services

import (
	"context"
	"errors"
	"fmt"

	ethcommon "github.com/ethereum/go-ethereum/common"

	"github.com/avpavlov/fair-word-game/internal/blockchain"
	"github.com/avpavlov/fair-word-game/internal/store"
)

type Medal struct {
	TokenID int64
	RoundID int64
	Rank    int    // 1 = gold, 2 = silver, 3 = bronze
	Winner  string // who won it; the holder may differ, as medals can be transferred
}

// MedalService gives players their medals, and lets them transfer and burn
// them. The medals are minted when a round is finalized; each transfer or burn
// is signed with the holder's key.
type MedalService struct {
	store        *store.Store
	users        *UserService
	blockchain   *blockchain.Blockchain
	deploymentID int64             // only this deployment's medals exist on chain
	medals       ethcommon.Address // its Medals contract
}

func NewMedalService(st *store.Store, us *UserService, blockchain *blockchain.Blockchain,
	deploymentID int64, medals ethcommon.Address) *MedalService {
	return &MedalService{store: st, users: us, blockchain: blockchain, deploymentID: deploymentID, medals: medals}
}

// GetMedals returns the medals holder holds, newest round first.
func (s *MedalService) GetMedals(ctx context.Context, holder User) ([]Medal, error) {
	stored, err := s.store.GetMedals(ctx, s.deploymentID, holder.Username)
	if err != nil {
		return nil, err
	}
	medals := make([]Medal, len(stored))
	for i, m := range stored {
		medals[i] = Medal{TokenID: m.TokenID, RoundID: m.RoundID, Rank: m.Rank, Winner: m.Winner}
	}
	return medals, nil
}

// TransferMedal gives the medal tokenID, which holder holds, to the player to.
// It returns once the transaction is mined, or ErrNotMined if that takes too
// long.
func (s *MedalService) TransferMedal(ctx context.Context, holder User, tokenID int64, to string) error {
	if err := s.checkHolder(ctx, holder, tokenID); err != nil {
		return err
	}
	if !validUsername.MatchString(to) {
		return ErrInvalidUsername
	}
	if to == holder.Username {
		return ErrAlreadyHolder
	}
	recipient, err := s.store.GetUser(ctx, to)
	if errors.Is(err, store.ErrNotFound) || (err == nil && recipient.Role != RolePlayer) {
		return ErrPlayerNotFound // medals go to players only
	}
	if err != nil {
		return err
	}
	data, err := blockchain.MedalTransferData(holder.Address, ethcommon.HexToAddress(recipient.Address), uint64(tokenID))
	if err != nil {
		return err
	}
	return s.send(ctx, holder, tokenID, data, func() error {
		return s.store.UpdateMedalHolder(ctx, tokenID, to)
	})
}

// BurnMedal destroys the medal tokenID, which holder holds. Who won it stays
// recorded on chain. It returns once the transaction is mined, or ErrNotMined
// if that takes too long.
func (s *MedalService) BurnMedal(ctx context.Context, holder User, tokenID int64) error {
	if err := s.checkHolder(ctx, holder, tokenID); err != nil {
		return err
	}
	data, err := blockchain.MedalBurnData(uint64(tokenID))
	if err != nil {
		return err
	}
	return s.send(ctx, holder, tokenID, data, func() error {
		return s.store.DeleteMedal(ctx, tokenID)
	})
}

// checkHolder tells whether holder holds the medal tokenID, with no transfer
// or burn of it in progress.
func (s *MedalService) checkHolder(ctx context.Context, holder User, tokenID int64) error {
	medal, err := s.store.GetMedal(ctx, s.deploymentID, tokenID)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return ErrMedalNotFound
	case err != nil:
		return err
	case medal.Holder != holder.Username:
		return ErrNotHolder
	case medal.PendingTxHash != "":
		return ErrMedalBusy
	}
	return nil
}

// send sends a transfer or burn of the medal tokenID, signed by its holder, and
// runs settled once it is mined. The transaction's hash is stored before it is
// sent, which also stops a second transfer or burn of the same medal; if the
// request ends before the transaction does, Reconcile settles the medal.
func (s *MedalService) send(ctx context.Context, holder User, tokenID int64, data []byte, settled func() error) error {
	key, err := s.users.getSigningKey(ctx, holder.Username)
	if err != nil {
		return err
	}
	hashSaved := false // no hash: the transaction was never sent
	saveHash := func(hash ethcommon.Hash) error {
		saved, err := s.store.UpdateMedalPendingTxHash(ctx, tokenID, holder.Username, hash.Hex())
		if err == nil && !saved {
			return ErrMedalBusy // another request got there first
		}
		hashSaved = err == nil
		return err
	}
	_, err = s.blockchain.Send(ctx, key, &s.medals, data, saveHash)
	var revert *blockchain.RevertError
	switch {
	case err == nil:
		return settled()
	case errors.As(err, &revert):
		// Nothing changed on chain: the medal is as it was.
		if hashSaved {
			if err := s.store.UpdateMedalHolder(ctx, tokenID, holder.Username); err != nil {
				return err
			}
		}
		return &RejectedError{Reason: err.Error()} // the contract's error name says enough for the logs
	case errors.Is(err, blockchain.ErrNotMined):
		return fmt.Errorf("%w: %w", ErrNotMined, err) // the medal stays pending; Reconcile settles it
	}
	return err // if sent, the medal stays pending; Reconcile settles it
}

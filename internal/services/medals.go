package services

import (
	"context"

	"github.com/avpavlov/fair-word-game/internal/store"
)

type Medal struct {
	TokenID int64
	RoundID int64
	Rank    int    // 1 = gold, 2 = silver, 3 = bronze
	Winner  string // who won it; the holder may differ once medals can be transferred
}

// MedalService gives players their medals. The medals are minted when a round
// is finalized (RoundService.Finalize).
type MedalService struct {
	store        *store.Store
	deploymentID int64 // only this deployment's medals exist on chain
}

func NewMedalService(st *store.Store, deploymentID int64) *MedalService {
	return &MedalService{store: st, deploymentID: deploymentID}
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

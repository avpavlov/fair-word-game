package services

import (
	"context"
	"crypto/ecdsa"
	"errors"
	"fmt"

	ethcommon "github.com/ethereum/go-ethereum/common"

	"github.com/avpavlov/fair-word-game/internal/blockchain"
	"github.com/avpavlov/fair-word-game/internal/keystore"
	"github.com/avpavlov/fair-word-game/internal/store"
)

type Deployment struct {
	ID       int64
	WordGame ethcommon.Address
	Medals   ethcommon.Address // deployed by WordGame's constructor
}

// DeploymentService makes sure the contracts are deployed: once, by one
// instance, and again after the chain is wiped. The service account deploys
// them.
type DeploymentService struct {
	store      *store.Store
	blockchain *blockchain.Blockchain
	keystore   *keystore.Keystore
}

func NewDeploymentService(st *store.Store, blockchain *blockchain.Blockchain, keystore *keystore.Keystore) *DeploymentService {
	return &DeploymentService{store: st, blockchain: blockchain, keystore: keystore}
}

// GetOrCreateServiceKey returns the service account's private key, creating
// the account on first start.
func (s *DeploymentService) GetOrCreateServiceKey(ctx context.Context) (*ecdsa.PrivateKey, error) {
	key, address, err := keystore.NewAccount()
	if err != nil {
		return nil, err
	}
	account, err := s.store.GetOrCreateServiceAccount(ctx, store.ServiceAccount{
		Address:      address.Hex(),
		EncryptedKey: s.keystore.SealKey(key),
	})
	if err != nil {
		return nil, err
	}
	return s.keystore.OpenKey(account.EncryptedKey, ethcommon.HexToAddress(account.Address))
}

// GetOrCreateDeployment returns the current deployment. It deploys the
// contracts if there is none yet, or if the chain no longer has the deployed
// contract (it was wiped). Instances that start together do this one at a
// time: the first deploys, the others then find its deployment.
func (s *DeploymentService) GetOrCreateDeployment(ctx context.Context, key *ecdsa.PrivateKey,
	medalsMetadataBaseURI string, revealWindowSeconds uint64) (Deployment, error) {

	var dep Deployment
	err := s.store.WithDeployLock(ctx, func() error {
		latest, err := s.store.GetLatestDeployment(ctx)
		switch {
		case errors.Is(err, store.ErrNotFound):
			// First start: nothing deployed yet.
		case err != nil:
			return err
		default:
			dep = Deployment{ID: latest.ID, WordGame: ethcommon.HexToAddress(latest.Address),
				Medals: ethcommon.HexToAddress(latest.Medals)}
			deployed, err := s.blockchain.HasContract(ctx, dep.WordGame)
			if err != nil {
				return err
			}
			if deployed {
				return nil
			}
			// The chain was wiped: the contract is gone, deploy it again.
		}

		bytecode, err := blockchain.DeploymentBytecode(medalsMetadataBaseURI, revealWindowSeconds)
		if err != nil {
			return err
		}
		receipt, err := s.blockchain.Send(ctx, key, nil, bytecode, nil)
		if err != nil {
			return fmt.Errorf("deploying WordGame: %w", err)
		}
		dep.WordGame = receipt.ContractAddress
		if dep.Medals, err = s.blockchain.GetMedalsAddress(ctx, dep.WordGame); err != nil {
			return fmt.Errorf("reading the Medals address: %w", err)
		}
		dep.ID, err = s.store.CreateDeployment(ctx, dep.WordGame.Hex(), dep.Medals.Hex())
		return err
	})
	return dep, err
}

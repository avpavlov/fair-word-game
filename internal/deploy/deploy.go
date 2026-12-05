// Package deploy makes sure the contracts are deployed: once, by one instance,
// and again after the chain is wiped.
package deploy

import (
	"context"
	"crypto/ecdsa"
	"errors"
	"fmt"

	ethcommon "github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/ethclient"

	"github.com/avpavlov/fair-word-game/internal/chain"
	"github.com/avpavlov/fair-word-game/internal/contract"
	"github.com/avpavlov/fair-word-game/internal/keystore"
	"github.com/avpavlov/fair-word-game/internal/store"
)

type Deployment struct {
	ID       int64
	WordGame ethcommon.Address
}

// GetOrCreateServiceKey returns the service account's private key, creating
// the account on first start.
func GetOrCreateServiceKey(ctx context.Context, st *store.Store, ks *keystore.Keystore) (*ecdsa.PrivateKey, error) {
	key, address, err := keystore.NewAccount()
	if err != nil {
		return nil, err
	}
	account, err := st.GetOrCreateServiceAccount(ctx, store.ServiceAccount{
		Address:      address.Hex(),
		EncryptedKey: ks.SealKey(key),
	})
	if err != nil {
		return nil, err
	}
	return ks.OpenKey(account.EncryptedKey, ethcommon.HexToAddress(account.Address))
}

// GetOrCreateDeployment returns the current deployment. It deploys the
// contracts if there is none yet, or if the chain no longer has the deployed
// contract (it was wiped). Instances that start together do this one at a
// time: the first deploys, the others then find its deployment.
func GetOrCreateDeployment(ctx context.Context, st *store.Store, eth *ethclient.Client, sender *chain.Sender,
	key *ecdsa.PrivateKey, medalsMetadataBaseURI string, revealWindowSeconds uint64) (Deployment, error) {

	var dep Deployment
	err := st.WithDeployLock(ctx, func() error {
		latest, err := st.GetLatestDeployment(ctx)
		switch {
		case errors.Is(err, store.ErrNotFound):
			// First start: nothing deployed yet.
		case err != nil:
			return err
		default:
			dep = Deployment{ID: latest.ID, WordGame: ethcommon.HexToAddress(latest.Address)}
			code, err := eth.CodeAt(ctx, dep.WordGame, nil)
			if err != nil {
				return err
			}
			if len(code) > 0 {
				return nil
			}
			// The chain was wiped: the contract is gone, and every account's
			// transaction count started again from zero.
			if err := st.ResetNonces(ctx); err != nil {
				return err
			}
		}

		bytecode, err := contract.DeploymentBytecode(medalsMetadataBaseURI, revealWindowSeconds)
		if err != nil {
			return err
		}
		receipt, err := sender.Send(ctx, key, nil, bytecode)
		if err != nil {
			return fmt.Errorf("deploying WordGame: %w", err)
		}
		dep.WordGame = receipt.ContractAddress
		dep.ID, err = st.CreateDeployment(ctx, dep.WordGame.Hex())
		return err
	})
	return dep, err
}

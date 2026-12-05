// Package blockchain talks to the chain. It encodes calls to the WordGame
// contract, signs every transaction itself and submits it with
// eth_sendRawTransaction: the node never sees a private key.
package blockchain

import (
	"context"
	"crypto/ecdsa"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/ethereum/go-ethereum"
	ethcommon "github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"

	"github.com/avpavlov/fair-word-game/internal/store"
)

// Blockchain sends transactions and looks them up.
type Blockchain struct {
	store   *store.Store
	eth     *ethclient.Client
	signer  types.Signer
	timeout time.Duration // how long to wait for a transaction to be mined
}

// New connects to the node at endpoint and reads the chain id, which goes into
// every signature so a transaction can't be replayed on another chain.
func New(ctx context.Context, st *store.Store, endpoint string, timeout time.Duration) (*Blockchain, error) {
	eth, err := ethclient.DialContext(ctx, endpoint)
	if err != nil {
		return nil, err
	}
	chainID, err := eth.ChainID(ctx)
	if err != nil {
		eth.Close()
		return nil, fmt.Errorf("reading chain id: %w", err)
	}
	return &Blockchain{store: st, eth: eth, signer: types.LatestSignerForChainID(chainID), timeout: timeout}, nil
}

// Close closes the connection to the node.
func (b *Blockchain) Close() {
	b.eth.Close()
}

// ChainID asks the node for the chain id, which also shows it can be reached.
func (b *Blockchain) ChainID(ctx context.Context) (*big.Int, error) {
	return b.eth.ChainID(ctx)
}

// HasContract tells whether there is contract code at address. A contract
// deployed before the chain was wiped is gone.
func (b *Blockchain) HasContract(ctx context.Context, address ethcommon.Address) (bool, error) {
	code, err := b.eth.CodeAt(ctx, address, nil)
	return len(code) > 0, err
}

// Send signs a transaction with key, submits it and waits until it is mined.
// to is the contract to call, or nil to deploy a contract (data = bytecode).
func (b *Blockchain) Send(ctx context.Context, key *ecdsa.PrivateKey, to *ethcommon.Address, data []byte) (*types.Receipt, error) {
	from := crypto.PubkeyToAddress(key.PublicKey)

	// Simulate first: this gives the gas needed, or an error if the contract
	// would reject the transaction, without sending anything.
	gas, err := b.eth.EstimateGas(ctx, ethereum.CallMsg{From: from, To: to, Data: data})
	if err != nil {
		return nil, err
	}
	gas += gas / 5 // 20% headroom: state can change between the estimate and mining

	hash, err := b.signAndSend(ctx, key, from, to, data, gas)
	if err != nil {
		return nil, err
	}
	receipt, err := b.waitMined(ctx, hash)
	if err != nil {
		return nil, err
	}
	if receipt.Status != types.ReceiptStatusSuccessful {
		return nil, fmt.Errorf("transaction %s reverted", hash.Hex())
	}
	return receipt, nil
}

// signAndSend picks the nonce and sends the transaction.
//
// Every transaction from an account carries a nonce: that account's transaction
// counter (0, 1, 2...). The chain accepts each number only once, in order: a
// transaction whose number comes after a missing one waits for it.
//
// The nonce is the node's count of the account's transactions, including those
// still waiting in its pool. If the node loses a transaction (e.g. it crashes),
// its count goes back and the next transaction reuses the lost number, so no gap
// is left. This relies on a single node: another node might not have seen a
// transaction just sent, and would give a number already used.
//
// The lock makes senders for the same account take turns, so two of them never
// read the same count.
func (b *Blockchain) signAndSend(ctx context.Context, key *ecdsa.PrivateKey, from ethcommon.Address,
	to *ethcommon.Address, data []byte, gas uint64) (ethcommon.Hash, error) {

	var hash ethcommon.Hash
	err := b.store.WithNonceLock(ctx, from.Hex(), func() error {
		nonce, err := b.eth.PendingNonceAt(ctx, from)
		if err != nil {
			return err
		}
		tx, err := b.sign(key, nonce, to, data, gas)
		if err != nil {
			return err
		}
		// SendTransaction encodes the signed transaction and calls eth_sendRawTransaction.
		if err := b.eth.SendTransaction(ctx, tx); err != nil {
			return fmt.Errorf("sending transaction: %w", err)
		}
		hash = tx.Hash()
		return nil
	})
	return hash, err
}

func (b *Blockchain) sign(key *ecdsa.PrivateKey, nonce uint64, to *ethcommon.Address, data []byte, gas uint64) (*types.Transaction, error) {
	return types.SignNewTx(key, b.signer, &types.LegacyTx{
		Nonce:    nonce,
		To:       to,
		Gas:      gas,
		GasPrice: big.NewInt(0), // this chain has zero gas price, so accounts need no ETH
		Data:     data,
	})
}

// waitMined polls for the receipt, which exists once the transaction is in a
// block. Blocks come every 2 seconds on the local chain.
func (b *Blockchain) waitMined(ctx context.Context, hash ethcommon.Hash) (*types.Receipt, error) {
	ctx, cancel := context.WithTimeout(ctx, b.timeout)
	defer cancel()
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for ctx.Err() == nil {
		receipt, err := b.eth.TransactionReceipt(ctx, hash)
		if err == nil {
			return receipt, nil
		}
		// NotFound means not mined yet. An error after the timeout comes from the
		// timeout itself, cutting the request short: that is not mined either.
		if !errors.Is(err, ethereum.NotFound) && ctx.Err() == nil {
			return nil, err
		}
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
	return nil, fmt.Errorf("%w: %s, waited %s", ErrNotMined, hash.Hex(), b.timeout)
}

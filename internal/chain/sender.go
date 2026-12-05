// Package chain sends transactions. It signs every transaction itself and submits
// it with eth_sendRawTransaction: the node never sees a private key.
package chain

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

type Sender struct {
	store   *store.Store
	eth     *ethclient.Client
	signer  types.Signer
	timeout time.Duration // how long to wait for a transaction to be mined
}

// NewSender reads the chain id, which goes into every signature so a transaction
// can't be replayed on another chain.
func NewSender(ctx context.Context, st *store.Store, eth *ethclient.Client, timeout time.Duration) (*Sender, error) {
	chainID, err := eth.ChainID(ctx)
	if err != nil {
		return nil, fmt.Errorf("reading chain id: %w", err)
	}
	return &Sender{store: st, eth: eth, signer: types.LatestSignerForChainID(chainID), timeout: timeout}, nil
}

// Send signs a transaction with key, submits it and waits until it is mined.
// to is the contract to call, or nil to deploy a contract (data = bytecode).
func (s *Sender) Send(ctx context.Context, key *ecdsa.PrivateKey, to *ethcommon.Address, data []byte) (*types.Receipt, error) {
	from := crypto.PubkeyToAddress(key.PublicKey)

	// Simulate first: this gives the gas needed, or an error if the contract
	// would reject the transaction, without sending anything.
	gas, err := s.eth.EstimateGas(ctx, ethereum.CallMsg{From: from, To: to, Data: data})
	if err != nil {
		return nil, err
	}
	gas += gas / 5 // 20% headroom: state can change between the estimate and mining

	hash, err := s.signAndSend(ctx, key, from, to, data, gas)
	if err != nil {
		return nil, err
	}
	receipt, err := s.waitMined(ctx, hash)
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
// counter (0, 1, 2...). The chain accepts each number only once, in order. The
// store keeps each account's next nonce under a lock shared by all instances.
func (s *Sender) signAndSend(ctx context.Context, key *ecdsa.PrivateKey, from ethcommon.Address,
	to *ethcommon.Address, data []byte, gas uint64) (ethcommon.Hash, error) {

	var hash ethcommon.Hash
	err := s.store.WithNonce(ctx, from.Hex(), func(stored uint64) (uint64, error) {
		// The chain's count of this account's transactions, including those
		// still waiting in the node's queue.
		pending, err := s.eth.PendingNonceAt(ctx, from)
		if err != nil {
			return 0, err
		}

		// Sign with the higher of the two.
		// 1) The stored nonce alone can fall behind the chain if saving the next
		// nonce fails after the transaction was sent
		// 2) The node's value can lag too with several instances sending through
		// several nodes, so node may not have seen a transaction just sent through
		// another node/instance.
		nonce := max(stored, pending)

		tx, err := s.sign(key, nonce, to, data, gas)
		if err != nil {
			return 0, err
		}
		// SendTransaction encodes the signed transaction and calls eth_sendRawTransaction.
		if err := s.eth.SendTransaction(ctx, tx); err != nil {
			return 0, fmt.Errorf("sending transaction: %w", err)
		}
		hash = tx.Hash()
		return nonce, nil
	})
	return hash, err
}

func (s *Sender) sign(key *ecdsa.PrivateKey, nonce uint64, to *ethcommon.Address, data []byte, gas uint64) (*types.Transaction, error) {
	return types.SignNewTx(key, s.signer, &types.LegacyTx{
		Nonce:    nonce,
		To:       to,
		Gas:      gas,
		GasPrice: big.NewInt(0), // this chain has zero gas price, so accounts need no ETH
		Data:     data,
	})
}

// waitMined polls for the receipt, which exists once the transaction is in a
// block. Blocks come every 2 seconds on the local chain.
func (s *Sender) waitMined(ctx context.Context, hash ethcommon.Hash) (*types.Receipt, error) {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		receipt, err := s.eth.TransactionReceipt(ctx, hash)
		if err == nil {
			return receipt, nil
		}
		if !errors.Is(err, ethereum.NotFound) {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("transaction %s not mined within %s", hash.Hex(), s.timeout)
		case <-ticker.C:
		}
	}
}

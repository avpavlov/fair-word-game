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
	"github.com/ethereum/go-ethereum/rpc"

	"github.com/avpavlov/fair-word-game/internal/store"
)

// Blockchain sends transactions and looks them up.
type Blockchain struct {
	store   *store.Store
	eth     *ethclient.Client
	signer  types.Signer
	timeout time.Duration // how long Send may take, mining included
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
// All of it must finish within the timeout, even if the node stops answering:
// a request is then always over when the reconciler looks at its leftovers.
//
// signed, if not nil, gets the transaction's hash after signing and before
// sending, to store it: then whatever happens to the request, the transaction
// can be looked up later (GetTxState). If it fails, nothing is sent.
func (b *Blockchain) Send(ctx context.Context, key *ecdsa.PrivateKey, to *ethcommon.Address, data []byte,
	signed func(hash ethcommon.Hash) error) (*types.Receipt, error) {
	ctx, cancel := context.WithTimeout(ctx, b.timeout)
	defer cancel()
	from := crypto.PubkeyToAddress(key.PublicKey)

	// Simulate first: this gives the gas needed, or an error if the contract
	// would reject the transaction, without sending anything. Against the latest
	// block (nil): by default Besu simulates a pending block timed 12-15 seconds
	// ahead, which turns transactions down that long before a deadline passes.
	gas, err := b.eth.EstimateGasAtBlock(ctx, ethereum.CallMsg{From: from, To: to, Data: data}, nil)
	if err != nil {
		return nil, revertError(err)
	}
	gas += gas / 5 // 20% headroom: state can change between the estimate and mining

	hash, err := b.signAndSend(ctx, key, from, to, data, gas, signed)
	if err != nil {
		return nil, err
	}
	receipt, err := b.waitMined(ctx, hash)
	if err != nil {
		return nil, err
	}
	if receipt.Status != types.ReceiptStatusSuccessful {
		// Accepted by the simulation, rejected when mined: the chain changed in
		// between (e.g. the deadline passed).
		return nil, &RevertError{}
	}
	return receipt, nil
}

// revertError turns the node's "execution reverted" answer, which carries the
// contract's error as hex, into a *RevertError. Other errors are returned as
// they are.
func revertError(err error) error {
	var dataErr rpc.DataError
	if errors.As(err, &dataErr) {
		if hexData, ok := dataErr.ErrorData().(string); ok {
			return &RevertError{Data: ethcommon.FromHex(hexData)}
		}
	}
	return err
}

// call runs a contract function that only reads (eth_call): no transaction, no
// signature. It returns the function's encoded result.
func (b *Blockchain) call(ctx context.Context, to ethcommon.Address, data []byte) ([]byte, error) {
	out, err := b.eth.CallContract(ctx, ethereum.CallMsg{To: &to, Data: data}, nil)
	if err != nil {
		return nil, revertError(err)
	}
	return out, nil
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
	to *ethcommon.Address, data []byte, gas uint64, signed func(hash ethcommon.Hash) error) (ethcommon.Hash, error) {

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
		if signed != nil {
			if err := signed(tx.Hash()); err != nil {
				return err
			}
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
// block. Blocks come every 2 seconds on the local chain. It gives up when ctx
// ends.
func (b *Blockchain) waitMined(ctx context.Context, hash ethcommon.Hash) (*types.Receipt, error) {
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

// TxState is what the chain knows about a sent transaction.
type TxState int

const (
	TxUnknown  TxState = iota // neither mined nor waiting: never sent, or dropped by the node
	TxWaiting                 // in the node's queue, not mined yet
	TxMined                   // mined and succeeded
	TxReverted                // mined, but the contract rejected it
)

// GetTxState looks up a transaction sent earlier, by its hash.
func (b *Blockchain) GetTxState(ctx context.Context, hash ethcommon.Hash) (TxState, error) {
	receipt, err := b.eth.TransactionReceipt(ctx, hash)
	switch {
	case err == nil && receipt.Status == types.ReceiptStatusSuccessful:
		return TxMined, nil
	case err == nil:
		return TxReverted, nil
	case !errors.Is(err, ethereum.NotFound):
		return TxUnknown, err
	}
	// No receipt: not mined. The node may still have it in its queue.
	_, isPending, err := b.eth.TransactionByHash(ctx, hash)
	switch {
	case errors.Is(err, ethereum.NotFound):
		return TxUnknown, nil
	case err != nil:
		return TxUnknown, err
	case isPending:
		return TxWaiting, nil
	}
	// Mined between the two calls: the next check sees its receipt.
	return TxWaiting, nil
}

// maxLogsRange is the most blocks Besu searches for logs in one request (its
// --rpc-max-logs-range, default 5000); it refuses a wider range.
const maxLogsRange = 5000

// GetAwardedMedals returns the medals minted when round roundID of wordGame was
// finalized, read from its MedalAwarded events in the last maxLogsRange blocks;
// none if it was voided, is not finalized yet, or was finalized longer ago.
func (b *Blockchain) GetAwardedMedals(ctx context.Context, wordGame ethcommon.Address, roundID uint64) ([]MedalAwarded, error) {
	latest, err := b.eth.BlockNumber(ctx)
	if err != nil {
		return nil, err
	}
	from := uint64(0)
	if latest >= maxLogsRange {
		from = latest - maxLogsRange + 1
	}
	logs, err := b.eth.FilterLogs(ctx, ethereum.FilterQuery{
		FromBlock: new(big.Int).SetUint64(from),
		ToBlock:   new(big.Int).SetUint64(latest),
		Addresses: []ethcommon.Address{wordGame},
		// Topics to match, by position: topic 0 is the event's id, topic 1 its
		// first indexed argument, the round id. Later topics match anything.
		Topics: [][]ethcommon.Hash{{medalAwardedEvent.ID}, {ethcommon.BigToHash(new(big.Int).SetUint64(roundID))}},
	})
	if err != nil {
		return nil, err
	}
	medals := make([]MedalAwarded, len(logs))
	for i, log := range logs {
		if medals[i], err = decodeMedalAwarded(log); err != nil {
			return nil, err
		}
	}
	return medals, nil
}

// GetMedalsAddress returns the address of the Medals contract that WordGame
// deployed in its constructor.
func (b *Blockchain) GetMedalsAddress(ctx context.Context, wordGame ethcommon.Address) (ethcommon.Address, error) {
	data, err := wordGameABI.Pack("medals")
	if err != nil {
		return ethcommon.Address{}, err
	}
	out, err := b.call(ctx, wordGame, data)
	if err != nil {
		return ethcommon.Address{}, err
	}
	values, err := wordGameABI.Unpack("medals", out)
	if err != nil {
		return ethcommon.Address{}, err
	}
	address, ok := values[0].(ethcommon.Address)
	if !ok {
		return ethcommon.Address{}, errors.New("medals(): not an address")
	}
	return address, nil
}

// GetMedalHolder returns who holds the medal tokenID now (ERC-721 ownerOf), or
// exists = false if there is no such token: never minted, or burned.
func (b *Blockchain) GetMedalHolder(ctx context.Context, medals ethcommon.Address, tokenID uint64) (holder ethcommon.Address, exists bool, err error) {
	data, err := medalsABI.Pack("ownerOf", new(big.Int).SetUint64(tokenID))
	if err != nil {
		return ethcommon.Address{}, false, err
	}
	out, err := b.call(ctx, medals, data)
	if RejectedBy(err) == "ERC721NonexistentToken" {
		return ethcommon.Address{}, false, nil
	}
	if err != nil {
		return ethcommon.Address{}, false, err
	}
	values, err := medalsABI.Unpack("ownerOf", out)
	if err != nil {
		return ethcommon.Address{}, false, err
	}
	holder, ok := values[0].(ethcommon.Address)
	if !ok {
		return ethcommon.Address{}, false, errors.New("ownerOf: not an address")
	}
	return holder, true, nil
}

package blockchain

import (
	"bytes"
	_ "embed"
	"errors"
	"math/big"
	"strings"

	"github.com/ethereum/go-ethereum/accounts/abi"
	ethcommon "github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

// The compiled contracts: their ABIs (the list of functions, events and errors,
// used to encode calls) and WordGame's bytecode (the code that is deployed;
// WordGame deploys Medals itself). The files come from `make contracts`.
var (
	//go:embed WordGame.abi.json
	wordGameABIJSON string
	//go:embed WordGame.bin
	wordGameBin string
	//go:embed Medals.abi.json
	medalsABIJSON string

	wordGameABI = mustParseABI(wordGameABIJSON)
	medalsABI   = mustParseABI(medalsABIJSON)
)

// DeploymentBytecode is what the transaction that deploys WordGame carries: the
// contract's bytecode followed by the encoded constructor arguments. WordGame's
// constructor deploys Medals itself.
func DeploymentBytecode(medalsMetadataBaseURI string, revealWindowSeconds uint64) ([]byte, error) {
	args, err := wordGameABI.Pack("", medalsMetadataBaseURI, revealWindowSeconds) // "" = constructor
	if err != nil {
		return nil, err
	}
	return append(ethcommon.FromHex(strings.TrimSpace(wordGameBin)), args...), nil
}

// SolutionCommitment is the hash startRound puts on chain:
// keccak256(abi.encode(word, salt, roundId)), computed exactly as
// WordGame.revealSolution checks it later.
func SolutionCommitment(word string, salt [32]byte, roundID uint64) ([32]byte, error) {
	encoded, err := abi.Arguments{{Type: stringType}, {Type: bytes32Type}, {Type: uint64Type}}.
		Pack(word, salt, roundID)
	if err != nil {
		return [32]byte{}, err
	}
	return crypto.Keccak256Hash(encoded), nil
}

// RoundStartData is the data of a transaction calling WordGame.startRound.
func RoundStartData(roundID uint64, solutionCommit [32]byte, deadline uint64) ([]byte, error) {
	return wordGameABI.Pack("startRound", roundID, solutionCommit, deadline)
}

// GuessCommitment is the hash commitGuess puts on chain:
// keccak256(abi.encode(word, salt, roundId, player)), computed exactly as
// WordGame.revealGuess checks it later. The player is part of it, so nobody
// can copy another player's commit.
func GuessCommitment(word string, salt [32]byte, roundID uint64, player ethcommon.Address) ([32]byte, error) {
	encoded, err := abi.Arguments{{Type: stringType}, {Type: bytes32Type}, {Type: uint64Type}, {Type: addressType}}.
		Pack(word, salt, roundID, player)
	if err != nil {
		return [32]byte{}, err
	}
	return crypto.Keccak256Hash(encoded), nil
}

// GuessCommitData is the data of a transaction calling WordGame.commitGuess.
func GuessCommitData(roundID uint64, guessCommit [32]byte) ([]byte, error) {
	return wordGameABI.Pack("commitGuess", roundID, guessCommit)
}

// SolutionRevealData is the data of a transaction calling WordGame.revealSolution.
func SolutionRevealData(roundID uint64, word string, salt [32]byte) ([]byte, error) {
	return wordGameABI.Pack("revealSolution", roundID, word, salt)
}

// GuessRevealData is the data of a transaction calling WordGame.revealGuess.
func GuessRevealData(roundID uint64, word string, salt [32]byte) ([]byte, error) {
	return wordGameABI.Pack("revealGuess", roundID, word, salt)
}

// RoundFinalizationData is the data of a transaction calling WordGame.finalize.
func RoundFinalizationData(roundID uint64) ([]byte, error) {
	return wordGameABI.Pack("finalize", roundID)
}

// MedalTransferData is the data of a transaction calling Medals.transferFrom:
// the medal tokenID goes from its holder from to to.
func MedalTransferData(from, to ethcommon.Address, tokenID uint64) ([]byte, error) {
	return medalsABI.Pack("transferFrom", from, to, new(big.Int).SetUint64(tokenID))
}

// MedalBurnData is the data of a transaction calling Medals.burn.
func MedalBurnData(tokenID uint64) ([]byte, error) {
	return medalsABI.Pack("burn", new(big.Int).SetUint64(tokenID))
}

// MedalAwarded is a WordGame.MedalAwarded event: a medal minted when a round
// was finalized.
type MedalAwarded struct {
	Rank    uint8 // 1 = gold, 2 = silver, 3 = bronze
	Player  ethcommon.Address
	TokenID uint64
}

var medalAwardedEvent = wordGameABI.Events["MedalAwarded"]

// decodeMedalAwarded reads a MedalAwarded event from its log.
func decodeMedalAwarded(log types.Log) (MedalAwarded, error) {
	// Parsed from
	//	event MedalAwarded(uint64 indexed roundId, uint8 indexed rank, address indexed player, uint256 tokenId);
	// see contracts/WordGame.sol
	if len(log.Topics) != 4 {
		return MedalAwarded{}, errors.New("not a MedalAwarded event")
	}
	eventID, rankTopic, playerTopic := log.Topics[0], log.Topics[2], log.Topics[3]
	if eventID != medalAwardedEvent.ID {
		return MedalAwarded{}, errors.New("not a MedalAwarded event")
	}
	// The argument not indexed, tokenId, is ABI-encoded in the log's data.
	values, err := medalAwardedEvent.Inputs.NonIndexed().Unpack(log.Data)
	if err != nil {
		return MedalAwarded{}, err
	}
	tokenID, ok := values[0].(*big.Int)
	if !ok {
		return MedalAwarded{}, errors.New("MedalAwarded: token id is not a number")
	}
	return MedalAwarded{
		Rank:    uint8(rankTopic.Big().Uint64()),
		Player:  ethcommon.BytesToAddress(playerTopic.Bytes()),
		TokenID: tokenID.Uint64(),
	}, nil
}

// DecodeError reads the error WordGame or Medals rejected a transaction or call
// with. data is a 4-byte selector naming the error, then its encoded arguments.
// It returns the error's name, e.g. "DeadlinePassed", and its arguments; the
// name is "" if data is not one of the contracts' errors, and args is nil if
// they can't be decoded.
func DecodeError(data []byte) (name string, args []any) {
	if len(data) < 4 {
		return "", nil
	}
	for _, contract := range []abi.ABI{wordGameABI, medalsABI} {
		for _, e := range contract.Errors {
			if !bytes.Equal(e.ID[:4], data[:4]) {
				continue
			}
			unpacked, err := e.Unpack(data)
			if values, ok := unpacked.([]any); err == nil && ok {
				return e.Name, values
			}
			return e.Name, nil
		}
	}
	return "", nil
}

// ABI types, for encoding values before hashing them.
var (
	stringType  = mustNewType("string")
	bytes32Type = mustNewType("bytes32")
	uint64Type  = mustNewType("uint64")
	addressType = mustNewType("address")
)

func mustNewType(name string) abi.Type {
	t, err := abi.NewType(name, "", nil)
	if err != nil {
		panic(err) // a fixed type name: a programming error, not a runtime one
	}
	return t
}

func mustParseABI(s string) abi.ABI {
	parsed, err := abi.JSON(strings.NewReader(s))
	if err != nil {
		panic(err) // the embedded file is broken: a build problem, not a runtime one
	}
	return parsed
}

package blockchain

import (
	_ "embed"
	"strings"

	"github.com/ethereum/go-ethereum/accounts/abi"
	ethcommon "github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

// The compiled WordGame contract: its ABI (the list of functions, events and
// errors, used to encode calls) and its bytecode (the code that is deployed).
// Both files come from `make contracts`.
var (
	//go:embed WordGame.abi.json
	wordGameABIJSON string
	//go:embed WordGame.bin
	wordGameBin string

	wordGameABI = mustParseABI(wordGameABIJSON)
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

// StartRoundData is the data of a transaction calling WordGame.startRound.
func StartRoundData(roundID uint64, solutionCommit [32]byte, deadline uint64) ([]byte, error) {
	return wordGameABI.Pack("startRound", roundID, solutionCommit, deadline)
}

// ABI types, for encoding values before hashing them.
var (
	stringType  = mustNewType("string")
	bytes32Type = mustNewType("bytes32")
	uint64Type  = mustNewType("uint64")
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

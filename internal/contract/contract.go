// Package contract holds the compiled WordGame contract: its ABI (the list of
// functions, events and errors, used to encode calls) and its bytecode (the code
// that is deployed). Both files come from `make contracts`.
package contract

import (
	_ "embed"
	"strings"

	"github.com/ethereum/go-ethereum/accounts/abi"
	ethcommon "github.com/ethereum/go-ethereum/common"
)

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

func mustParseABI(s string) abi.ABI {
	parsed, err := abi.JSON(strings.NewReader(s))
	if err != nil {
		panic(err) // the embedded file is broken: a build problem, not a runtime one
	}
	return parsed
}

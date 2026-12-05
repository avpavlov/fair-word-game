package blockchain

import (
	"bytes"
	"testing"

	ethcommon "github.com/ethereum/go-ethereum/common"
)

// The expected hash was computed with Foundry, independently of this code:
//
//	cast keccak $(cast abi-encode "f(string,bytes32,uint64)" crane 0x0101...01 12)
func TestSolutionCommitment(t *testing.T) {
	salt := [32]byte(bytes.Repeat([]byte{1}, 32))
	got, err := SolutionCommitment("crane", salt, 12)
	if err != nil {
		t.Fatal(err)
	}
	want := ethcommon.HexToHash("0x6eb17c0156646fa13f5606f8682383f51b75135a9eb4de6354a8e77fb4919736")
	if got != want {
		t.Fatalf("got %x, want %x", got, want)
	}
}

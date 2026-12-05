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

// Also computed with Foundry:
//
//	cast keccak $(cast abi-encode "f(string,bytes32,uint64,address)" crane 0x0101...01 12 0x1111...11)
func TestGuessCommitment(t *testing.T) {
	salt := [32]byte(bytes.Repeat([]byte{1}, 32))
	player := ethcommon.HexToAddress("0x1111111111111111111111111111111111111111")
	got, err := GuessCommitment("crane", salt, 12, player)
	if err != nil {
		t.Fatal(err)
	}
	want := ethcommon.HexToHash("0x2b51a0a6c0256c436732ac520929654abf4aaac571790e60a88272fd6d9d35d6")
	if got != want {
		t.Fatalf("got %x, want %x", got, want)
	}
}

func TestDecodeError(t *testing.T) {
	// What Besu returned for a guess after round 3's deadline:
	// DeadlinePassed(roundId 3, deadline 0x6b1398f1).
	data := ethcommon.FromHex("0xfdea5da1" +
		"0000000000000000000000000000000000000000000000000000000000000003" +
		"000000000000000000000000000000000000000000000000000000006b1398f1")
	name, args := DecodeError(data)
	if name != "DeadlinePassed" || len(args) != 2 || args[0] != uint64(3) || args[1] != uint64(0x6b1398f1) {
		t.Fatalf("got %s %v, want DeadlinePassed [3 %d]", name, args, 0x6b1398f1)
	}
	if name, args := DecodeError(nil); name != "" || args != nil {
		t.Fatalf("no data: got %q %v, want nothing", name, args)
	}
}

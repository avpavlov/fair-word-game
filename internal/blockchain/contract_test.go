package blockchain

import (
	"bytes"
	"math/big"
	"testing"

	ethcommon "github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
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

// The expected data was computed with Foundry:
//
//	cast calldata "revealSolution(uint64,string,bytes32)" 12 crane 0x0101...01
//	cast calldata "revealGuess(uint64,string,bytes32)" 12 slate 0x0101...01
func TestRevealData(t *testing.T) {
	salt := [32]byte(bytes.Repeat([]byte{1}, 32))
	tail := "000000000000000000000000000000000000000000000000000000000000000c" +
		"0000000000000000000000000000000000000000000000000000000000000060" +
		"0101010101010101010101010101010101010101010101010101010101010101" +
		"0000000000000000000000000000000000000000000000000000000000000005"
	solution, err := SolutionRevealData(12, "crane", salt)
	if err != nil {
		t.Fatal(err)
	}
	want := ethcommon.FromHex("0xb1c11f85" + tail + "6372616e65000000000000000000000000000000000000000000000000000000")
	if !bytes.Equal(solution, want) {
		t.Fatalf("revealSolution: got %x, want %x", solution, want)
	}
	guess, err := GuessRevealData(12, "slate", salt)
	if err != nil {
		t.Fatal(err)
	}
	want = ethcommon.FromHex("0xda3706e9" + tail + "736c617465000000000000000000000000000000000000000000000000000000")
	if !bytes.Equal(guess, want) {
		t.Fatalf("revealGuess: got %x, want %x", guess, want)
	}
}

// Computed with Foundry: cast calldata "finalize(uint64)" 12
func TestRoundFinalizationData(t *testing.T) {
	got, err := RoundFinalizationData(12)
	if err != nil {
		t.Fatal(err)
	}
	want := ethcommon.FromHex("0x359bc19e000000000000000000000000000000000000000000000000000000000000000c")
	if !bytes.Equal(got, want) {
		t.Fatalf("got %x, want %x", got, want)
	}
}

// Computed with Foundry:
//
//	cast calldata "transferFrom(address,address,uint256)" 0x1111...11 0x2222...22 122
//	cast calldata "burn(uint256)" 122
func TestMedalTransferDataAndMedalBurnData(t *testing.T) {
	from := ethcommon.HexToAddress("0x1111111111111111111111111111111111111111")
	to := ethcommon.HexToAddress("0x2222222222222222222222222222222222222222")
	transfer, err := MedalTransferData(from, to, 122)
	if err != nil {
		t.Fatal(err)
	}
	want := ethcommon.FromHex("0x23b872dd" +
		"0000000000000000000000001111111111111111111111111111111111111111" +
		"0000000000000000000000002222222222222222222222222222222222222222" +
		"000000000000000000000000000000000000000000000000000000000000007a")
	if !bytes.Equal(transfer, want) {
		t.Fatalf("transfer: got %x, want %x", transfer, want)
	}

	burn, err := MedalBurnData(122)
	if err != nil {
		t.Fatal(err)
	}
	want = ethcommon.FromHex("0x42966c68000000000000000000000000000000000000000000000000000000000000007a")
	if !bytes.Equal(burn, want) {
		t.Fatalf("burn: got %x, want %x", burn, want)
	}
}

// A MedalAwarded log for round 12, rank 2 (silver), player 0x1111...11 and token
// 122. The event id was computed with Foundry:
//
//	cast keccak "MedalAwarded(uint64,uint8,address,uint256)"
func TestDecodeMedalAwarded(t *testing.T) {
	player := ethcommon.HexToAddress("0x1111111111111111111111111111111111111111")
	log := types.Log{
		Topics: []ethcommon.Hash{
			ethcommon.HexToHash("0xa8a85d371cc00985c7331737e827304b1afdd3eea184b91c0fb9040396243668"),
			ethcommon.BigToHash(big.NewInt(12)),
			ethcommon.BigToHash(big.NewInt(2)),
			ethcommon.BytesToHash(player.Bytes()),
		},
		Data: ethcommon.BigToHash(big.NewInt(122)).Bytes(),
	}
	got, err := decodeMedalAwarded(log)
	if err != nil {
		t.Fatal(err)
	}
	want := MedalAwarded{Rank: 2, Player: player, TokenID: 122}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}

	log.Topics[0] = ethcommon.Hash{}
	if _, err := decodeMedalAwarded(log); err == nil {
		t.Fatal("another event must not decode as MedalAwarded")
	}
}

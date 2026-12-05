package services

import (
	"errors"
	"testing"

	ethcommon "github.com/ethereum/go-ethereum/common"
)

// The contract errors were encoded with Foundry, independently of this code:
//
//	cast calldata 'GuessAlreadyCommitted(uint64,address)' 3 0x1111...11
func TestRejection(t *testing.T) {
	tests := []struct {
		name string
		data string
		want string
	}{
		{"deadline passed, from Besu", "0xfdea5da1" +
			"0000000000000000000000000000000000000000000000000000000000000003" +
			"000000000000000000000000000000000000000000000000000000006b1398f1",
			"the deadline of round 3 has passed"},
		{"already guessed", "0x990d789b" +
			"0000000000000000000000000000000000000000000000000000000000000003" +
			"0000000000000000000000001111111111111111111111111111111111111111",
			ErrAlreadyGuessed.Error()},
		{"round not found", "0x384730c1" +
			"0000000000000000000000000000000000000000000000000000000000000007",
			ErrRoundNotFound.Error()},
		{"no reason, rejected when mined", "", "rejected by the contract"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := rejection(ethcommon.FromHex(tt.data)); got.Error() != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
	// The same errors the database check returns, so the API answers alike.
	if !errors.Is(rejection(ethcommon.FromHex(tests[1].data)), ErrAlreadyGuessed) {
		t.Fatal("GuessAlreadyCommitted is not ErrAlreadyGuessed")
	}
}

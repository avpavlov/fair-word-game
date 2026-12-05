package blockchain

import "errors"

// ErrNotMined means the transaction was sent but not mined within the timeout.
// It may still be mined later.
var ErrNotMined = errors.New("transaction not mined in time")

// RevertError means the contract rejected the transaction. Data is the
// contract's error, encoded (DecodeError reads it); it is empty if the
// transaction was rejected only when mined, where no reason is returned.
type RevertError struct {
	Data []byte
}

func (e *RevertError) Error() string { return "rejected by the contract" }

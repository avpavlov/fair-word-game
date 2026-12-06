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

func (e *RevertError) Error() string {
	if name, _ := DecodeError(e.Data); name != "" {
		return "rejected by the contract: " + name
	}
	return "rejected by the contract"
}

// RejectedBy returns the name of the contract error in err, e.g.
// "GuessAlreadyRevealed", or "" if err is not a rejection or carries no
// reason (a transaction rejected only when mined).
func RejectedBy(err error) string {
	var revert *RevertError
	if !errors.As(err, &revert) {
		return ""
	}
	name, _ := DecodeError(revert.Data)
	return name
}

package blockchain

import "errors"

// ErrNotMined means the transaction was sent but not mined within the timeout.
// It may still be mined later.
var ErrNotMined = errors.New("transaction not mined in time")

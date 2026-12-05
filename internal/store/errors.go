package store

import "errors"

// The errors the store returns, in place of Postgres's own.
var (
	// ErrDuplicate means a row with the same key already exists.
	ErrDuplicate = errors.New("already exists")
	// ErrNotFound means there is no such row.
	ErrNotFound = errors.New("not found")
)

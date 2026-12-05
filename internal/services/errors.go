// Package services holds the service's rules: who may do what, and what goes
// to the database and to the chain, in which order. Each area has its own
// service type; the api package calls them, and they use store and chain.
package services

import (
	"errors"
	"fmt"
)

// The errors the services return. Their text is written for API clients.
var (
	ErrInvalidUsername = errors.New("username must be 3-32 characters: lowercase letters, digits or _")
	ErrUsernameTaken   = errors.New("username is taken")
	ErrUnauthorized    = errors.New("missing or unknown API key")

	ErrInvalidWord    = errors.New("the word must be 5 letters")
	ErrInvalidSeconds = fmt.Errorf("seconds must be between %d and %d", minSeconds, maxSeconds)
	ErrRoundNotFound  = errors.New("round not found")

	// ErrNotMined means the transaction was sent but not mined in time.
	ErrNotMined = errors.New("the transaction was not mined in time; it may still be mined later")
)

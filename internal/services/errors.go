// Package services holds the service's rules: who may do what, and what goes
// to the database and to the chain, in which order. Each area has its own
// service type; the api package calls them, and they use store and chain.
package services

import (
	"errors"
)

// The errors the services return. Their text is written for API clients.
var (
	ErrInvalidUsername = errors.New("username must be 3-32 characters: lowercase letters, digits or _")
	ErrUsernameTaken   = errors.New("username is taken")
)

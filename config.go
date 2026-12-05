package main

import (
	"encoding/hex"
	"fmt"
	"os"
	"time"
)

// Config is the service's settings, read from environment variables.
type Config struct {
	HTTPAddr     string // where the API listens, e.g. ":8080"
	DatabaseURL  string // Postgres connection string
	BesuEndpoint string // Besu JSON-RPC endpoint

	// MasterKey encrypts every private key in the database (32 bytes, given as hex).
	MasterKey []byte
	// GamemasterAPIKey is the gamemaster's API key, chosen by the operator.
	GamemasterAPIKey string

	PublicURL    string        // where clients reach the API; medal metadata URLs start with it
	RevealWindow time.Duration // length of each round's reveal window, fixed at deployment
	TxTimeout    time.Duration // how long a write may wait for the chain, mining included
}

func loadConfig() (Config, error) {
	c := Config{
		HTTPAddr:     getenv("HTTP_ADDR", ":8080"),
		DatabaseURL:  os.Getenv("DATABASE_URL"),
		BesuEndpoint: os.Getenv("BESU_ENDPOINT"),
	}
	if c.DatabaseURL == "" {
		return c, fmt.Errorf("DATABASE_URL is not set")
	}
	if c.BesuEndpoint == "" {
		return c, fmt.Errorf("BESU_ENDPOINT is not set")
	}

	masterKey, err := hex.DecodeString(os.Getenv("MASTER_KEY"))
	if err != nil || len(masterKey) != 32 {
		return c, fmt.Errorf("MASTER_KEY must be 32 bytes as 64 hex characters")
	}
	c.MasterKey = masterKey

	c.GamemasterAPIKey = os.Getenv("GAMEMASTER_API_KEY")
	if len(c.GamemasterAPIKey) < 32 {
		return c, fmt.Errorf("GAMEMASTER_API_KEY must be at least 32 characters")
	}

	c.PublicURL = getenv("PUBLIC_URL", "http://localhost:8080")
	if c.RevealWindow, err = getDuration("REVEAL_WINDOW", "60s"); err != nil {
		return c, err
	}
	if c.TxTimeout, err = getDuration("TX_TIMEOUT", "30s"); err != nil {
		return c, err
	}
	return c, nil
}

// getDuration reads a duration such as "60s" or "2m".
func getDuration(name, fallback string) (time.Duration, error) {
	d, err := time.ParseDuration(getenv(name, fallback))
	if err != nil || d < time.Second {
		return 0, fmt.Errorf("%s must be a duration of at least 1s, e.g. %s", name, fallback)
	}
	return d, nil
}

func getenv(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

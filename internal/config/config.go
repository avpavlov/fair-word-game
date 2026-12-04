// Package config reads the service's settings from environment variables.
package config

import (
	"encoding/hex"
	"fmt"
	"os"
)

type Config struct {
	HTTPAddr     string // where the API listens, e.g. ":8080"
	DatabaseURL  string // Postgres connection string
	BesuEndpoint string // Besu JSON-RPC endpoint

	// MasterKey encrypts every private key in the database (32 bytes, given as hex).
	MasterKey []byte
	// GamemasterAPIKey is the gamemaster's API key, chosen by the operator.
	GamemasterAPIKey string
}

func Load() (Config, error) {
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
	return c, nil
}

func getenv(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

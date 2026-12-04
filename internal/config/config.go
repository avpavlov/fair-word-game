// Package config reads the service's settings from environment variables.
package config

import (
	"fmt"
	"os"
)

type Config struct {
	HTTPAddr     string // where the API listens, e.g. ":8080"
	DatabaseURL  string // Postgres connection string
	BesuEndpoint string // Besu JSON-RPC endpoint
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
	return c, nil
}

func getenv(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

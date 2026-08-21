// Package config loads all runtime configuration from the environment.
//
// CONSTRAINTS.md rule 1: configuration comes from environment variables only.
// Nothing here reads a file, and nothing has a hardcoded host, port, or credential.
package config

import (
	"fmt"
	"os"
)

type Config struct {
	// Port is the TCP port to listen on. Platforms inject this; rule 3.
	Port string

	// DatabaseURL is a single Postgres connection string; rule 2.
	DatabaseURL string

	// Env is a free-form label ("local", "production") used only in logs.
	Env string
}

func Load() (Config, error) {
	c := Config{
		Port:        getenv("PORT", "8080"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
		Env:         getenv("APP_ENV", "local"),
	}
	if c.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	return c, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

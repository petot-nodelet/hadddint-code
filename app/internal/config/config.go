// Package config loads environment-driven configuration for SUKAMOTO.
package config

import (
	"fmt"
	"net"
	"os"
	"strings"
)

// Config holds all runtime settings sourced from environment variables.
type Config struct {
	Address         string
	DatabasePath    string
	UploadDir       string
	Env             string
	StaticDir       string
	SessionName     string
	SessionTTLHours int
}

// Load reads configuration from the environment with safe defaults for dev.
func Load() (*Config, error) {
	c := &Config{
		Address:         getenv("SUKAMOTO_ADDR", ":8080"),
		DatabasePath:    getenv("DATABASE_PATH", "data/sukamoto.db"),
		UploadDir:       getenv("UPLOAD_DIR", "data/uploads/payment-proofs"),
		Env:             getenv("APP_ENV", "development"),
		StaticDir:       getenv("STATIC_DIR", ".."),
		SessionName:     "sukamoto_session",
		SessionTTLHours: 72,
	}
	if c.DatabasePath == "" {
		return nil, fmt.Errorf("config: DATABASE_PATH cannot be empty")
	}
	if c.UploadDir == "" {
		return nil, fmt.Errorf("config: UPLOAD_DIR cannot be empty")
	}
	c.Env = strings.ToLower(strings.TrimSpace(c.Env))
	if c.Env != "development" && c.Env != "production" {
		return nil, fmt.Errorf("config: APP_ENV must be development or production")
	}
	c.Address = strings.TrimSpace(c.Address)
	if c.Address == "" {
		return nil, fmt.Errorf("config: SUKAMOTO_ADDR cannot be empty")
	}
	if _, err := net.ResolveTCPAddr("tcp", c.Address); err != nil {
		return nil, fmt.Errorf("config: invalid SUKAMOTO_ADDR %q: %w", c.Address, err)
	}
	c.StaticDir = strings.TrimSpace(c.StaticDir)
	if c.StaticDir == "" {
		return nil, fmt.Errorf("config: STATIC_DIR cannot be empty")
	}
	return c, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

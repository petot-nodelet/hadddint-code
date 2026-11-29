package config

import (
	"os"
	"testing"
)

func TestLoadDefaults(t *testing.T) {
	clearFoundationEnvironment(t)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Address != ":8080" {
		t.Fatalf("address = %q, want :8080", cfg.Address)
	}
	if cfg.DatabasePath != "data/sukamoto.db" {
		t.Fatalf("database path = %q, want data/sukamoto.db", cfg.DatabasePath)
	}
	if cfg.Env != "development" {
		t.Fatalf("environment = %q, want development", cfg.Env)
	}
	if cfg.StaticDir != ".." {
		t.Fatalf("static dir = %q, want ..", cfg.StaticDir)
	}
}

func TestLoadRejectsInvalidEnvironment(t *testing.T) {
	clearFoundationEnvironment(t)
	if err := os.Setenv("APP_ENV", "staging"); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(); err == nil {
		t.Fatal("Load accepted invalid APP_ENV")
	}
}

func TestLoadRejectsInvalidAddress(t *testing.T) {
	clearFoundationEnvironment(t)
	if err := os.Setenv("SUKAMOTO_ADDR", "not an address"); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(); err == nil {
		t.Fatal("Load accepted invalid SUKAMOTO_ADDR")
	}
}

func clearFoundationEnvironment(t *testing.T) {
	t.Helper()
	for _, key := range []string{"SUKAMOTO_ADDR", "DATABASE_PATH", "UPLOAD_DIR", "APP_ENV", "STATIC_DIR"} {
		value, present := os.LookupEnv(key)
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if present {
				_ = os.Setenv(key, value)
			} else {
				_ = os.Unsetenv(key)
			}
		})
	}
}

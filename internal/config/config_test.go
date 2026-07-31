package config

import "testing"

func TestLoadDefaults(t *testing.T) {
	cfg := Load()
	if cfg.DatabaseURL == "" {
		t.Fatal("expected a default database URL")
	}
	if cfg.SessionTimeout <= 0 {
		t.Fatal("expected positive session timeout")
	}
	if cfg.LockoutThreshold <= 0 {
		t.Fatal("expected positive lockout threshold")
	}
}

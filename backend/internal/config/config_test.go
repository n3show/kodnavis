package config

import "testing"

func TestLoad(t *testing.T) {
	t.Run("valid configuration", func(t *testing.T) {
		t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/app?sslmode=disable")
		t.Setenv("BACKEND_ADDR", ":9090")
		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load() error = %v", err)
		}
		if cfg.DatabaseURL == "" || cfg.Addr != ":9090" {
			t.Fatalf("unexpected config: %+v", cfg)
		}
	})
	t.Run("missing database URL", func(t *testing.T) {
		t.Setenv("DATABASE_URL", "")
		if _, err := Load(); err == nil {
			t.Fatal("Load() error = nil, want validation error")
		}
	})
}

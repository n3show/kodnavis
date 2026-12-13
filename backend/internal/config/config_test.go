package config

import "testing"

func TestLoad(t *testing.T) {
	t.Run("valid configuration", func(t *testing.T) {
		t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/app?sslmode=disable")
		t.Setenv("BACKEND_ADDR", ":9090")
		t.Setenv("BACKEND_READ_TIMEOUT", "2s")
		t.Setenv("BACKEND_WRITE_TIMEOUT", "3s")
		t.Setenv("BACKEND_IDLE_TIMEOUT", "4s")
		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load() error = %v", err)
		}
		if cfg.DatabaseURL == "" || cfg.Addr != ":9090" || cfg.ReadTimeout.String() != "2s" || cfg.WriteTimeout.String() != "3s" || cfg.IdleTimeout.String() != "4s" {
			t.Fatalf("unexpected config: %+v", cfg)
		}
	})
	t.Run("invalid timeout", func(t *testing.T) {
		t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/app?sslmode=disable")
		t.Setenv("BACKEND_READ_TIMEOUT", "not-a-duration")
		if _, err := Load(); err == nil {
			t.Fatal("Load() error = nil, want timeout validation error")
		}
	})
	t.Run("non-positive timeout", func(t *testing.T) {
		t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/app?sslmode=disable")
		t.Setenv("BACKEND_READ_TIMEOUT", "0s")
		if _, err := Load(); err == nil {
			t.Fatal("Load() error = nil, want timeout validation error")
		}
	})
	t.Run("missing database URL", func(t *testing.T) {
		t.Setenv("DATABASE_URL", "")
		if _, err := Load(); err == nil {
			t.Fatal("Load() error = nil, want validation error")
		}
	})
}

package config

import "testing"

func TestLoad(t *testing.T) {
	t.Setenv("APP_ORIGIN", "http://localhost:5173")
	t.Setenv("CSRF_SECRET", "01234567890123456789012345678901")
	t.Run("valid configuration", func(t *testing.T) {
		t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/app?sslmode=disable")
		t.Setenv("APP_ORIGIN", "http://localhost:5173")
		t.Setenv("CSRF_SECRET", "01234567890123456789012345678901")
		t.Setenv("BACKEND_ADDR", ":9090")
		t.Setenv("BACKEND_READ_TIMEOUT", "2s")
		t.Setenv("BACKEND_WRITE_TIMEOUT", "3s")
		t.Setenv("BACKEND_IDLE_TIMEOUT", "4s")
		t.Setenv("SESSION_CLEANUP_INTERVAL", "5m")
		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load() error = %v", err)
		}
		if cfg.DatabaseURL == "" || cfg.Addr != ":9090" ||
			cfg.ReadTimeout.String() != "2s" || cfg.WriteTimeout.String() != "3s" ||
			cfg.IdleTimeout.String() != "4s" {
			t.Fatalf("unexpected config: %+v", cfg)
		}
		if cfg.SessionCleanupInterval.String() != "5m0s" {
			t.Fatalf("cleanup interval = %s, want 5m0s", cfg.SessionCleanupInterval)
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
		t.Setenv("APP_ORIGIN", "http://localhost:5173")
		t.Setenv("CSRF_SECRET", "01234567890123456789012345678901")
		if _, err := Load(); err == nil {
			t.Fatal("Load() error = nil, want validation error")
		}
	})
	t.Run("invalid origin", func(t *testing.T) {
		t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/app?sslmode=disable")
		t.Setenv("APP_ORIGIN", "http://localhost:5173/path")
		if _, err := Load(); err == nil {
			t.Fatal("Load() error = nil, want origin validation error")
		}
	})
	t.Run("short CSRF secret", func(t *testing.T) {
		t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/app?sslmode=disable")
		t.Setenv("CSRF_SECRET", "short")
		if _, err := Load(); err == nil {
			t.Fatal("Load() error = nil, want secret validation error")
		}
	})
	t.Run("invalid cleanup interval", func(t *testing.T) {
		t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/app?sslmode=disable")
		t.Setenv("SESSION_CLEANUP_INTERVAL", "0s")
		if _, err := Load(); err == nil {
			t.Fatal("Load() error = nil, want cleanup interval validation error")
		}
	})
}

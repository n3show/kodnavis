package store_test

import (
	"context"
	"crypto/sha256"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kodnavis/kodnavis/internal/store"
)

func TestExpiredSessionCleanupAgainstPostgres(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL not set; requires real PostgreSQL and migrations")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("create database pool: %v", err)
	}
	defer pool.Close()

	repository := store.NewAuthRepository(pool)
	email := "cleanup-test-" + time.Now().Format("20060102150405.000000000") + "@example.com"
	user, err := repository.CreateUser(ctx, email, "test-password-hash", "student")
	if err != nil {
		t.Fatalf("create test user: %v", err)
	}
	tokenHash := sha256.Sum256([]byte(email))
	_, err = repository.RotateSession(
		ctx,
		user.ID,
		tokenHash[:],
		time.Now().Add(-time.Hour),
		"127.0.0.1",
		"",
		nil,
		"",
		false,
	)
	if err != nil {
		t.Fatalf("create expired session: %v", err)
	}

	deleted, err := repository.DeleteExpiredSessions(ctx)
	if err != nil {
		t.Fatalf("delete expired sessions: %v", err)
	}
	if deleted < 1 {
		t.Fatalf("deleted expired session count = %d, want at least 1", deleted)
	}
	deleted, err = repository.DeleteExpiredSessions(ctx)
	if err != nil {
		t.Fatalf("repeat expired session cleanup: %v", err)
	}
	if deleted != 0 {
		t.Fatalf("second cleanup deleted %d sessions, want 0", deleted)
	}
}

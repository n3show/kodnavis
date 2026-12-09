package http

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresIntegration(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set; requires real PostgreSQL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Fatalf("connect PostgreSQL: %v", err)
	}
	defer pool.Close()
	var version string
	if err := pool.QueryRow(ctx, "SELECT current_database()::text").Scan(&version); err != nil {
		t.Fatalf("query real PostgreSQL: %v", err)
	}
	if version == "" {
		t.Fatal("current_database() returned empty name")
	}
}

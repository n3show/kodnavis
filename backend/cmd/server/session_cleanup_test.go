package main

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"
)

type cleanupTestRepository struct {
	calls chan struct{}
}

func (r cleanupTestRepository) DeleteExpiredSessions(context.Context) (int64, error) {
	r.calls <- struct{}{}
	return 0, nil
}

func TestSessionCleanupStopsWithServerContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	repository := cleanupTestRepository{calls: make(chan struct{}, 2)}
	startSessionCleanup(
		ctx,
		20*time.Millisecond,
		repository,
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)
	select {
	case <-repository.calls:
	case <-time.After(time.Second):
		t.Fatal("cleanup worker did not run at the configured interval")
	}
	cancel()
	select {
	case <-repository.calls:
		t.Fatal("cleanup worker ran again after cancellation")
	case <-time.After(2 * 20 * time.Millisecond):
	}
}

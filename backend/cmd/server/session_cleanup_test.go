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
	block <-chan struct{}
}

func (r cleanupTestRepository) DeleteExpiredSessions(context.Context) (int64, error) {
	r.calls <- struct{}{}
	if r.block != nil {
		<-r.block
	}
	return 0, nil
}

func TestSessionCleanupStopsWithServerContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	repository := cleanupTestRepository{calls: make(chan struct{}, 2)}
	done := startSessionCleanup(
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
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("cleanup worker did not stop after cancellation")
	}
}

func TestSessionCleanupWaitsForInFlightQuery(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	block := make(chan struct{})
	repository := cleanupTestRepository{
		calls: make(chan struct{}, 1),
		block: block,
	}
	done := startSessionCleanup(
		ctx,
		10*time.Millisecond,
		repository,
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)
	select {
	case <-repository.calls:
	case <-time.After(time.Second):
		t.Fatal("cleanup query did not start")
	}
	cancel()
	select {
	case <-done:
		t.Fatal("worker completed before the in-flight query returned")
	case <-time.After(20 * time.Millisecond):
	}
	close(block)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("worker did not signal completion after the query returned")
	}
}

package main

import (
	"context"
	"log/slog"
	"time"
)

type expiredSessionCleaner interface {
	DeleteExpiredSessions(ctx context.Context) (int64, error)
}

func startSessionCleanup(
	ctx context.Context,
	interval time.Duration,
	cleaner expiredSessionCleaner,
	logger *slog.Logger,
) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				cleanupCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
				deleted, err := cleaner.DeleteExpiredSessions(cleanupCtx)
				cancel()
				if err != nil {
					logger.ErrorContext(ctx, "auth.session_cleanup.failure", "error", err)
					continue
				}
				if deleted > 0 {
					logger.InfoContext(ctx, "auth.session_cleanup.success", "deleted", deleted)
				}
			}
		}
	}()
	return done
}

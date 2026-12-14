package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kodnavis/kodnavis/internal/auth"
	"github.com/kodnavis/kodnavis/internal/config"
	apphttp "github.com/kodnavis/kodnavis/internal/http"
	"github.com/kodnavis/kodnavis/internal/store"
	"golang.org/x/term"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "seed-admin" {
		if err := seedAdmin(); err != nil {
			slog.Error("seed admin failed", "error", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "-healthcheck" {
		addr := os.Getenv("BACKEND_ADDR")
		if addr == "" {
			addr = ":8080"
		}
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			os.Exit(1)
		}
		if host == "" || host == "0.0.0.0" || host == "::" {
			host = "127.0.0.1"
		}
		resp, err := http.Get("http://" + net.JoinHostPort(host, port) + "/api/health")
		if err != nil {
			os.Exit(1)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			os.Exit(1)
		}
		return
	}
	cfg, err := config.Load()
	if err != nil {
		slog.Error("load config", "error", err)
		os.Exit(1)
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)
	pool, err := pgxpool.New(context.Background(), cfg.DatabaseURL)
	if err != nil {
		logger.Error("create database pool", "error", err)
		os.Exit(1)
	}
	defer pool.Close()
	startupCtx, cancelStartup := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelStartup()
	if err := pool.Ping(startupCtx); err != nil {
		logger.Error("connect to database", "error", err)
		os.Exit(1)
	}

	server := &http.Server{
		Addr: cfg.Addr,
		Handler: apphttp.NewAuthRouter(
			pool,
			newAuthService(pool, logger, cfg.CSRFSecret),
			cfg.AppOrigin,
			cfg.CookieSecure,
			apphttp.NewRateLimiter(nil),
		),
		ReadTimeout:  cfg.ReadTimeout,
		WriteTimeout: cfg.WriteTimeout,
		IdleTimeout:  cfg.IdleTimeout,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cleanupDone := startSessionCleanup(
		ctx,
		cfg.SessionCleanupInterval,
		store.NewAuthRepository(pool),
		logger,
	)

	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			logger.Error("shutdown server", "error", err)
		}
	}()

	logger.Info("server starting", "addr", cfg.Addr)

	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		stop()
		<-shutdownDone
		<-cleanupDone
		logger.Error("server failed", "error", err)
		os.Exit(1)
	}
	<-shutdownDone
	stop()
	<-cleanupDone
}

func newAuthService(pool *pgxpool.Pool, logger *slog.Logger, secret string) *auth.Service {
	service, err := auth.NewService(store.NewAuthRepository(pool), secret, logger)
	if err != nil {
		logger.Error("initialize auth service", "error", err)
		os.Exit(1)
	}
	return service
}

func seedAdmin() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	email := os.Getenv("ADMIN_EMAIL")
	if len(os.Args) > 2 && os.Args[2] == "--email" && len(os.Args) > 3 {
		email = os.Args[3]
	}
	if strings.TrimSpace(email) == "" {
		return fmt.Errorf("provide ADMIN_EMAIL or --email")
	}
	password := os.Getenv("ADMIN_PASSWORD")
	if password == "" {
		password, err = readAdminPassword()
		if err != nil {
			return fmt.Errorf("read admin password: %w", err)
		}
	}
	if len(password) < 12 || len(password) > 128 {
		return fmt.Errorf("admin password must be 12 to 128 bytes")
	}
	pool, err := pgxpool.New(context.Background(), cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("create database pool: %w", err)
	}
	defer pool.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	service := newAuthService(pool, logger, cfg.CSRFSecret)
	if _, err := service.SeedAdmin(ctx, email, password); err != nil {
		return fmt.Errorf("create initial admin: %w", err)
	}
	return nil
}

func readAdminPassword() (string, error) {
	if term.IsTerminal(int(os.Stdin.Fd())) {
		fmt.Fprint(os.Stderr, "Admin password: ")
		password, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr)
		return string(password), err
	}
	fmt.Fprintln(os.Stderr, "Admin password (read from redirected stdin):")
	password, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && len(password) == 0 {
		return "", err
	}
	password = strings.TrimSuffix(strings.TrimSuffix(password, "\n"), "\r")
	return password, nil
}

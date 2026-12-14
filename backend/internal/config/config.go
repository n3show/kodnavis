package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"time"
)

type Config struct {
	Addr, DatabaseURL, AppOrigin, CSRFSecret string
	CookieSecure                             bool
	ReadTimeout, WriteTimeout, IdleTimeout   time.Duration
	SessionCleanupInterval                   time.Duration
}

func Load() (Config, error) {
	readTimeout, err := duration("BACKEND_READ_TIMEOUT", 5*time.Second)
	if err != nil {
		return Config{}, err
	}
	writeTimeout, err := duration("BACKEND_WRITE_TIMEOUT", 10*time.Second)
	if err != nil {
		return Config{}, err
	}
	idleTimeout, err := duration("BACKEND_IDLE_TIMEOUT", 60*time.Second)
	if err != nil {
		return Config{}, err
	}
	sessionCleanupInterval, err := duration("SESSION_CLEANUP_INTERVAL", time.Hour)
	if err != nil {
		return Config{}, err
	}
	c := Config{
		Addr:                   value("BACKEND_ADDR", ":8080"),
		DatabaseURL:            os.Getenv("DATABASE_URL"),
		ReadTimeout:            readTimeout,
		WriteTimeout:           writeTimeout,
		IdleTimeout:            idleTimeout,
		SessionCleanupInterval: sessionCleanupInterval,
		AppOrigin:              os.Getenv("APP_ORIGIN"),
		CSRFSecret:             os.Getenv("CSRF_SECRET"),
	}
	c.CookieSecure, err = strconv.ParseBool(value("COOKIE_SECURE", "false"))
	if err != nil {
		return Config{}, fmt.Errorf("COOKIE_SECURE must be true or false: %w", err)
	}

	if c.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	if err := validateOrigin(c.AppOrigin); err != nil {
		return Config{}, err
	}
	if len(c.CSRFSecret) < 32 {
		return Config{}, fmt.Errorf("CSRF_SECRET must be at least 32 bytes")
	}
	return c, nil
}

func validateOrigin(origin string) error {
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" || parsed.Path != "" ||
		parsed.RawQuery != "" || parsed.Fragment != "" || parsed.User != nil {
		return fmt.Errorf("APP_ORIGIN must be an absolute origin without path, query, or fragment")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return fmt.Errorf("APP_ORIGIN scheme must be http or https")
	}
	return nil
}

func duration(key string, fallback time.Duration) (time.Duration, error) {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback, nil
	}
	parsed, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("%s must be a valid duration: %w", key, err)
	}
	if parsed <= 0 {
		return 0, fmt.Errorf("%s must be greater than zero", key)
	}
	return parsed, nil
}

func value(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

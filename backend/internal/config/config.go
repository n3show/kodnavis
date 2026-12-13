package config

import (
	"fmt"
	"os"
	"time"
)

type Config struct {
	Addr, DatabaseURL                      string
	ReadTimeout, WriteTimeout, IdleTimeout time.Duration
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
	c := Config{
		Addr:         value("BACKEND_ADDR", ":8080"),
		DatabaseURL:  os.Getenv("DATABASE_URL"),
		ReadTimeout:  readTimeout,
		WriteTimeout: writeTimeout,
		IdleTimeout:  idleTimeout,
	}

	if c.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	return c, nil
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

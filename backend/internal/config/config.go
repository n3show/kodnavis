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
	c := Config{
		Addr:         value("BACKEND_ADDR", ":8080"),
		DatabaseURL:  os.Getenv("DATABASE_URL"),
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	if c.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	return c, nil
}

func value(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

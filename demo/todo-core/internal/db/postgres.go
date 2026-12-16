// Package db opens the PostgreSQL connection pool.
package db

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"os"
	"time"

	_ "github.com/lib/pq"
)

// Config holds connection settings, read from DB_* environment variables.
type Config struct {
	Host     string
	Port     string
	User     string
	Password string
	Name     string
	SSLMode  string
}

func ConfigFromEnv() Config {
	return Config{
		Host:     getEnv("DB_HOST", "localhost"),
		Port:     getEnv("DB_PORT", "5432"),
		User:     getEnv("DB_USER", "postgres"),
		Password: getEnv("DB_PASSWORD", "postgres"),
		Name:     getEnv("DB_NAME", "todo"),
		// "disable" keeps local development simple; the Kubernetes
		// deployment sets DB_SSLMODE=require.
		SSLMode: getEnv("DB_SSLMODE", "disable"),
	}
}

// DSN builds a URL-style connection string. Using net/url escapes
// passwords that contain spaces, quotes or other special characters.
func (c Config) DSN() string {
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(c.User, c.Password),
		Host:     net.JoinHostPort(c.Host, c.Port),
		Path:     "/" + c.Name,
		RawQuery: url.Values{"sslmode": {c.SSLMode}}.Encode(),
	}
	return u.String()
}

const (
	maxAttempts = 10
	baseDelay   = time.Second
	maxDelay    = 10 * time.Second
)

// Connect opens one pool and pings it with exponential backoff until the
// database answers, maxAttempts is reached, or ctx is cancelled (SIGTERM).
//
// In Kubernetes the wait-for-db init container already guarantees the
// database is up, so this retry only absorbs short blips such as a
// pooler restart or a primary failover happening at the same moment.
func Connect(ctx context.Context, cfg Config) (*sql.DB, error) {
	// sql.Open only validates the DSN; it does not touch the network,
	// so it is called once and the same pool is reused for every retry.
	pool, err := sql.Open("postgres", cfg.DSN())
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	pool.SetMaxOpenConns(10)
	pool.SetMaxIdleConns(10)
	pool.SetConnMaxLifetime(5 * time.Minute)
	pool.SetConnMaxIdleTime(time.Minute)

	delay := baseDelay
	for attempt := 1; ; attempt++ {
		pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		err = pool.PingContext(pingCtx)
		cancel()
		if err == nil {
			slog.Info("database connected", "host", cfg.Host, "database", cfg.Name)
			return pool, nil
		}
		if attempt == maxAttempts {
			pool.Close()
			return nil, fmt.Errorf("database unreachable after %d attempts: %w", maxAttempts, err)
		}

		slog.Warn("database not ready, retrying",
			"attempt", attempt, "max_attempts", maxAttempts, "retry_in", delay.String(), "err", err)

		select {
		case <-ctx.Done():
			pool.Close()
			return nil, ctx.Err()
		case <-time.After(delay):
		}
		delay = min(delay*2, maxDelay)
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

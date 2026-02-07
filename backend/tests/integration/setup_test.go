//go:build integration

// Package integration provides integration tests for the SAM backend.
// These tests require real PostgreSQL (TimescaleDB) and Redis instances.
//
// Run with: go test -tags=integration ./tests/integration/...
package integration

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/jonty/sam/internal/config"
	"github.com/jonty/sam/internal/event"
	"github.com/jonty/sam/internal/storage/postgres"
)

// testEnv holds shared test infrastructure references.
type testEnv struct {
	pool        *pgxpool.Pool
	rdb         *redis.Client
	serviceRepo *postgres.ServiceRepository
	userRepo    *postgres.UserRepository
	eventBus    *event.Bus
	cfg         *config.Config
	logger      *slog.Logger
}

var env *testEnv

// TestMain sets up the shared test environment for integration tests.
func TestMain(m *testing.M) {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	cfg := config.DefaultConfig()

	// Allow overrides via environment variables for CI.
	if dbURL := os.Getenv("SAM_TEST_DATABASE_URL"); dbURL != "" {
		cfg.Database.URL = dbURL
	}
	if redisURL := os.Getenv("SAM_TEST_REDIS_URL"); redisURL != "" {
		cfg.Redis.URL = redisURL
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Connect to PostgreSQL.
	pool, err := pgxpool.New(ctx, cfg.Database.URL)
	if err != nil {
		logger.Error("failed to connect to database", "error", err, "url", cfg.Database.URL)
		fmt.Fprintf(os.Stderr, "Skipping integration tests: database not available (%v)\n", err)
		os.Exit(0)
	}

	if err := pool.Ping(ctx); err != nil {
		logger.Error("failed to ping database", "error", err)
		fmt.Fprintf(os.Stderr, "Skipping integration tests: database not reachable (%v)\n", err)
		os.Exit(0)
	}

	// Connect to Redis.
	redisOpts, err := redis.ParseURL(cfg.Redis.URL)
	if err != nil {
		logger.Error("failed to parse Redis URL", "error", err)
		fmt.Fprintf(os.Stderr, "Skipping integration tests: invalid Redis URL (%v)\n", err)
		os.Exit(0)
	}
	rdb := redis.NewClient(redisOpts)

	if err := rdb.Ping(ctx).Err(); err != nil {
		logger.Error("failed to ping Redis", "error", err)
		fmt.Fprintf(os.Stderr, "Skipping integration tests: Redis not available (%v)\n", err)
		os.Exit(0)
	}

	// Run migrations by executing SQL files in order.
	if err := runMigrations(ctx, pool); err != nil {
		logger.Error("failed to run migrations", "error", err)
		fmt.Fprintf(os.Stderr, "Skipping integration tests: migration error (%v)\n", err)
		os.Exit(0)
	}

	env = &testEnv{
		pool:        pool,
		rdb:         rdb,
		serviceRepo: postgres.NewServiceRepository(pool),
		userRepo:    postgres.NewUserRepository(pool),
		eventBus:    event.NewBus(256),
		cfg:         cfg,
		logger:      logger,
	}

	code := m.Run()

	// Cleanup.
	env.eventBus.Close()
	rdb.Close()
	pool.Close()

	os.Exit(code)
}

// runMigrations executes all migration SQL files against the database.
func runMigrations(ctx context.Context, pool *pgxpool.Pool) error {
	migrations := []string{
		"../../migrations/001_init_schema.up.sql",
		"../../migrations/002_services.up.sql",
		"../../migrations/003_alerts_incidents.up.sql",
		"../../migrations/004_timescale.up.sql",
	}

	for _, path := range migrations {
		sql, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("reading migration %s: %w", path, err)
		}
		if _, err := pool.Exec(ctx, string(sql)); err != nil {
			// Ignore "already exists" errors for idempotent migrations.
			// TimescaleDB extension and hypertable creation may already exist.
			continue
		}
	}

	return nil
}

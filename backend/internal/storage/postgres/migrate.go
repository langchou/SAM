package postgres

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Migrate runs all pending .up.sql migrations from the given directory.
// It uses a schema_migrations table to track which versions have been applied.
func Migrate(ctx context.Context, pool *pgxpool.Pool, migrationsDir string, logger *slog.Logger) error {
	// Create tracking table.
	if _, err := pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version  INTEGER PRIMARY KEY,
			filename TEXT    NOT NULL,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)
	`); err != nil {
		return fmt.Errorf("creating schema_migrations table: %w", err)
	}

	// Find applied versions.
	rows, err := pool.Query(ctx, `SELECT version FROM schema_migrations ORDER BY version`)
	if err != nil {
		return fmt.Errorf("querying applied migrations: %w", err)
	}
	defer rows.Close()

	applied := make(map[int]bool)
	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			return fmt.Errorf("scanning migration version: %w", err)
		}
		applied[v] = true
	}

	// Read migration files.
	entries, err := os.ReadDir(migrationsDir)
	if err != nil {
		return fmt.Errorf("reading migrations directory %s: %w", migrationsDir, err)
	}

	type migration struct {
		version  int
		filename string
		path     string
	}

	var pending []migration
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".up.sql") {
			continue
		}

		// Parse version from "NNN_name.up.sql".
		var version int
		if _, err := fmt.Sscanf(name, "%d_", &version); err != nil {
			logger.Warn("skipping migration file with unparseable version", "file", name)
			continue
		}

		if applied[version] {
			continue
		}

		pending = append(pending, migration{
			version:  version,
			filename: name,
			path:     filepath.Join(migrationsDir, name),
		})
	}

	sort.Slice(pending, func(i, j int) bool {
		return pending[i].version < pending[j].version
	})

	if len(pending) == 0 {
		logger.Info("database is up to date, no migrations to apply")
		return nil
	}

	for _, m := range pending {
		sql, err := os.ReadFile(m.path)
		if err != nil {
			return fmt.Errorf("reading migration %s: %w", m.filename, err)
		}

		tx, err := pool.Begin(ctx)
		if err != nil {
			return fmt.Errorf("beginning transaction for migration %s: %w", m.filename, err)
		}

		if _, err := tx.Exec(ctx, string(sql)); err != nil {
			tx.Rollback(ctx)
			return fmt.Errorf("executing migration %s: %w", m.filename, err)
		}

		if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations (version, filename) VALUES ($1, $2)`,
			m.version, m.filename); err != nil {
			tx.Rollback(ctx)
			return fmt.Errorf("recording migration %s: %w", m.filename, err)
		}

		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("committing migration %s: %w", m.filename, err)
		}

		logger.Info("applied migration", "version", m.version, "file", m.filename)
	}

	logger.Info("all migrations applied", "count", len(pending))
	return nil
}

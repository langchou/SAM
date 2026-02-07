package timescale

import (
	"context"
	"fmt"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// validTableName matches only simple SQL identifiers (letters, digits, underscores).
var validTableName = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

// PgRetentionExecutor implements RetentionExecutor using a pgxpool connection.
type PgRetentionExecutor struct {
	pool *pgxpool.Pool
}

// NewPgRetentionExecutor creates a new retention executor backed by the given pool.
func NewPgRetentionExecutor(pool *pgxpool.Pool) *PgRetentionExecutor {
	return &PgRetentionExecutor{pool: pool}
}

// DropChunks executes the TimescaleDB drop_chunks function for the given table
// and cutoff time. Returns the number of chunks dropped.
func (e *PgRetentionExecutor) DropChunks(ctx context.Context, table string, olderThan time.Time) (int64, error) {
	// Validate table name to prevent SQL injection. Only simple identifiers are allowed.
	if !validTableName.MatchString(table) {
		return 0, fmt.Errorf("drop_chunks: invalid table name %q", table)
	}

	// drop_chunks returns a set of dropped chunk names.
	// We count them by using a subquery.
	query := fmt.Sprintf(
		`SELECT count(*) FROM (SELECT drop_chunks('%s', $1::timestamptz)) AS dropped`,
		table,
	)

	var count int64
	err := e.pool.QueryRow(ctx, query, olderThan).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("drop_chunks for %s: %w", table, err)
	}

	return count, nil
}

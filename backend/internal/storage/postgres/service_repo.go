package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jonty/sam/internal/domain"
)

// ServiceRepository implements domain.ServiceRepository using PostgreSQL.
type ServiceRepository struct {
	pool *pgxpool.Pool
	sb   sq.StatementBuilderType
}

// NewServiceRepository creates a new ServiceRepository backed by the given connection pool.
func NewServiceRepository(pool *pgxpool.Pool) *ServiceRepository {
	return &ServiceRepository{
		pool: pool,
		sb:   sq.StatementBuilder.PlaceholderFormat(sq.Dollar),
	}
}

// Create inserts a new service into the database.
func (r *ServiceRepository) Create(ctx context.Context, svc *domain.Service) error {
	httpConfigJSON, err := json.Marshal(svc.HTTPConfig)
	if err != nil {
		return fmt.Errorf("marshaling http_config: %w", err)
	}

	tagsJSON, err := json.Marshal(svc.Tags)
	if err != nil {
		return fmt.Errorf("marshaling tags: %w", err)
	}

	query, args, err := r.sb.Insert("services").
		Columns(
			"name", "description", "probe_type", "target_url",
			"probe_interval", "timeout", "http_config",
			"is_active", "current_status", "group_name", "tags",
			"owner_id", "team_id",
		).
		Values(
			svc.Name, svc.Description, string(svc.ProbeType), svc.TargetURL,
			fmt.Sprintf("%d seconds", int(svc.ProbeInterval.Seconds())),
			fmt.Sprintf("%d seconds", int(svc.Timeout.Seconds())),
			httpConfigJSON,
			svc.IsActive, string(svc.CurrentStatus), svc.GroupName, tagsJSON,
			nullableString(svc.OwnerID), nullableString(svc.TeamID),
		).
		Suffix("RETURNING id, created_at, updated_at").
		ToSql()
	if err != nil {
		return fmt.Errorf("building insert query: %w", err)
	}

	err = r.pool.QueryRow(ctx, query, args...).Scan(&svc.ID, &svc.CreatedAt, &svc.UpdatedAt)
	if err != nil {
		return fmt.Errorf("inserting service: %w", err)
	}

	return nil
}

// GetByID retrieves a service by its unique identifier.
func (r *ServiceRepository) GetByID(ctx context.Context, id string) (*domain.Service, error) {
	query, args, err := r.sb.Select(serviceColumns()...).
		From("services").
		Where(sq.Eq{"id": id}).
		ToSql()
	if err != nil {
		return nil, fmt.Errorf("building select query: %w", err)
	}

	row := r.pool.QueryRow(ctx, query, args...)
	svc, err := scanService(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("querying service by id: %w", err)
	}

	return svc, nil
}

// List returns services matching the given filter criteria along with the total count.
func (r *ServiceRepository) List(ctx context.Context, filter domain.ServiceFilter) ([]*domain.Service, int, error) {
	// Build the base query with filters.
	builder := r.sb.Select(serviceColumns()...).From("services")
	builder = applyServiceFilters(builder, filter)

	// Count query.
	countBuilder := r.sb.Select("COUNT(*)").From("services")
	countBuilder = applyServiceFilters(countBuilder, filter)

	countQuery, countArgs, err := countBuilder.ToSql()
	if err != nil {
		return nil, 0, fmt.Errorf("building count query: %w", err)
	}

	var total int
	if err := r.pool.QueryRow(ctx, countQuery, countArgs...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("counting services: %w", err)
	}

	// Apply pagination.
	if filter.Limit > 0 {
		builder = builder.Limit(uint64(filter.Limit))
	} else {
		builder = builder.Limit(50)
	}
	if filter.Offset > 0 {
		builder = builder.Offset(uint64(filter.Offset))
	}

	builder = builder.OrderBy("created_at DESC")

	query, args, err := builder.ToSql()
	if err != nil {
		return nil, 0, fmt.Errorf("building list query: %w", err)
	}

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("querying services: %w", err)
	}
	defer rows.Close()

	var services []*domain.Service
	for rows.Next() {
		svc, err := scanService(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("scanning service row: %w", err)
		}
		services = append(services, svc)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterating service rows: %w", err)
	}

	return services, total, nil
}

// Update persists changes to an existing service.
func (r *ServiceRepository) Update(ctx context.Context, svc *domain.Service) error {
	httpConfigJSON, err := json.Marshal(svc.HTTPConfig)
	if err != nil {
		return fmt.Errorf("marshaling http_config: %w", err)
	}

	tagsJSON, err := json.Marshal(svc.Tags)
	if err != nil {
		return fmt.Errorf("marshaling tags: %w", err)
	}

	query, args, err := r.sb.Update("services").
		Set("name", svc.Name).
		Set("description", svc.Description).
		Set("probe_type", string(svc.ProbeType)).
		Set("target_url", svc.TargetURL).
		Set("probe_interval", fmt.Sprintf("%d seconds", int(svc.ProbeInterval.Seconds()))).
		Set("timeout", fmt.Sprintf("%d seconds", int(svc.Timeout.Seconds()))).
		Set("http_config", httpConfigJSON).
		Set("is_active", svc.IsActive).
		Set("current_status", string(svc.CurrentStatus)).
		Set("group_name", svc.GroupName).
		Set("tags", tagsJSON).
		Set("owner_id", nullableString(svc.OwnerID)).
		Set("team_id", nullableString(svc.TeamID)).
		Set("updated_at", time.Now().UTC()).
		Where(sq.Eq{"id": svc.ID}).
		Suffix("RETURNING updated_at").
		ToSql()
	if err != nil {
		return fmt.Errorf("building update query: %w", err)
	}

	err = r.pool.QueryRow(ctx, query, args...).Scan(&svc.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("service not found: %s", svc.ID)
		}
		return fmt.Errorf("updating service: %w", err)
	}

	return nil
}

// Delete removes a service by its unique identifier.
func (r *ServiceRepository) Delete(ctx context.Context, id string) error {
	query, args, err := r.sb.Delete("services").
		Where(sq.Eq{"id": id}).
		ToSql()
	if err != nil {
		return fmt.Errorf("building delete query: %w", err)
	}

	result, err := r.pool.Exec(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("deleting service: %w", err)
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("service not found: %s", id)
	}

	return nil
}

func serviceColumns() []string {
	return []string{
		"id", "name", "description", "probe_type", "target_url",
		"probe_interval", "timeout", "http_config",
		"is_active", "current_status", "group_name", "tags",
		"owner_id", "team_id", "created_at", "updated_at",
	}
}

func applyServiceFilters(builder sq.SelectBuilder, filter domain.ServiceFilter) sq.SelectBuilder {
	if filter.GroupName != "" {
		builder = builder.Where(sq.Eq{"group_name": filter.GroupName})
	}
	if filter.Status != "" {
		builder = builder.Where(sq.Eq{"current_status": string(filter.Status)})
	}
	if filter.IsActive != nil {
		builder = builder.Where(sq.Eq{"is_active": *filter.IsActive})
	}
	if filter.TeamID != "" {
		builder = builder.Where(sq.Eq{"team_id": filter.TeamID})
	}
	if len(filter.Tags) > 0 {
		for _, tag := range filter.Tags {
			builder = builder.Where("tags @> ?::jsonb", fmt.Sprintf(`[%q]`, tag))
		}
	}
	return builder
}

// scanner is an interface satisfied by both pgx.Row and pgx.Rows.
type scanner interface {
	Scan(dest ...any) error
}

// scanService scans a single service from a pgx.Row or pgx.Rows.
func scanService(row scanner) (*domain.Service, error) {
	var svc domain.Service
	var httpConfigJSON, tagsJSON []byte
	var probeInterval, timeout time.Duration
	var ownerID, teamID *string

	err := row.Scan(
		&svc.ID, &svc.Name, &svc.Description,
		&svc.ProbeType, &svc.TargetURL,
		&probeInterval, &timeout,
		&httpConfigJSON,
		&svc.IsActive, &svc.CurrentStatus,
		&svc.GroupName, &tagsJSON,
		&ownerID, &teamID,
		&svc.CreatedAt, &svc.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}

	svc.ProbeInterval = probeInterval
	svc.Timeout = timeout

	if ownerID != nil {
		svc.OwnerID = *ownerID
	}
	if teamID != nil {
		svc.TeamID = *teamID
	}

	if len(httpConfigJSON) > 0 {
		var hc domain.HTTPConfig
		if err := json.Unmarshal(httpConfigJSON, &hc); err != nil {
			return nil, fmt.Errorf("unmarshaling http_config: %w", err)
		}
		svc.HTTPConfig = &hc
	}

	if len(tagsJSON) > 0 {
		if err := json.Unmarshal(tagsJSON, &svc.Tags); err != nil {
			return nil, fmt.Errorf("unmarshaling tags: %w", err)
		}
	}

	return &svc, nil
}

// nullableString returns nil for empty strings, otherwise a pointer to the string.
func nullableString(s string) any {
	if s == "" {
		return nil
	}
	return s
}

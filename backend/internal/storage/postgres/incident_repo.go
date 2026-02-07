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

// IncidentRepository implements domain.IncidentRepository using PostgreSQL.
type IncidentRepository struct {
	pool *pgxpool.Pool
	sb   sq.StatementBuilderType
}

// NewIncidentRepository creates a new IncidentRepository backed by the given connection pool.
func NewIncidentRepository(pool *pgxpool.Pool) *IncidentRepository {
	return &IncidentRepository{
		pool: pool,
		sb:   sq.StatementBuilder.PlaceholderFormat(sq.Dollar),
	}
}

// Create inserts a new incident into the database.
func (r *IncidentRepository) Create(ctx context.Context, incident *domain.Incident) error {
	notesJSON, err := json.Marshal(incident.Notes)
	if err != nil {
		return fmt.Errorf("marshaling notes: %w", err)
	}

	query, args, err := r.sb.Insert("incidents").
		Columns(
			"service_id", "alert_rule_id", "title",
			"status", "severity", "started_at",
			"acknowledged_at", "resolved_at", "notes",
		).
		Values(
			incident.ServiceID, nullableString(incident.AlertRuleID), incident.Title,
			string(incident.Status), string(incident.Severity), incident.StartedAt,
			incident.AcknowledgedAt, incident.ResolvedAt, notesJSON,
		).
		Suffix("RETURNING id, created_at, updated_at").
		ToSql()
	if err != nil {
		return fmt.Errorf("building insert query: %w", err)
	}

	err = r.pool.QueryRow(ctx, query, args...).Scan(&incident.ID, &incident.CreatedAt, &incident.UpdatedAt)
	if err != nil {
		return fmt.Errorf("inserting incident: %w", err)
	}

	return nil
}

// GetByID retrieves an incident by its unique identifier.
func (r *IncidentRepository) GetByID(ctx context.Context, id string) (*domain.Incident, error) {
	query, args, err := r.sb.Select(incidentColumns()...).
		From("incidents").
		Where(sq.Eq{"id": id}).
		ToSql()
	if err != nil {
		return nil, fmt.Errorf("building select query: %w", err)
	}

	row := r.pool.QueryRow(ctx, query, args...)
	incident, err := scanIncident(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("querying incident by id: %w", err)
	}

	return incident, nil
}

// List returns incidents with optional filtering by status.
func (r *IncidentRepository) List(ctx context.Context, status domain.IncidentStatus, limit, offset int) ([]*domain.Incident, int, error) {
	builder := r.sb.Select(incidentColumns()...).From("incidents")
	countBuilder := r.sb.Select("COUNT(*)").From("incidents")

	if status != "" {
		builder = builder.Where(sq.Eq{"status": string(status)})
		countBuilder = countBuilder.Where(sq.Eq{"status": string(status)})
	}

	// Count query.
	countQuery, countArgs, err := countBuilder.ToSql()
	if err != nil {
		return nil, 0, fmt.Errorf("building count query: %w", err)
	}

	var total int
	if err := r.pool.QueryRow(ctx, countQuery, countArgs...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("counting incidents: %w", err)
	}

	// Apply pagination.
	if limit > 0 {
		builder = builder.Limit(uint64(limit))
	} else {
		builder = builder.Limit(50)
	}
	if offset > 0 {
		builder = builder.Offset(uint64(offset))
	}

	builder = builder.OrderBy("created_at DESC")

	query, args, err := builder.ToSql()
	if err != nil {
		return nil, 0, fmt.Errorf("building list query: %w", err)
	}

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("querying incidents: %w", err)
	}
	defer rows.Close()

	var incidents []*domain.Incident
	for rows.Next() {
		incident, err := scanIncident(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("scanning incident row: %w", err)
		}
		incidents = append(incidents, incident)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterating incident rows: %w", err)
	}

	return incidents, total, nil
}

// ListByService returns incidents for a given service.
func (r *IncidentRepository) ListByService(ctx context.Context, serviceID string) ([]*domain.Incident, error) {
	query, args, err := r.sb.Select(incidentColumns()...).
		From("incidents").
		Where(sq.Eq{"service_id": serviceID}).
		OrderBy("created_at DESC").
		ToSql()
	if err != nil {
		return nil, fmt.Errorf("building list query: %w", err)
	}

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("querying incidents: %w", err)
	}
	defer rows.Close()

	var incidents []*domain.Incident
	for rows.Next() {
		incident, err := scanIncident(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning incident row: %w", err)
		}
		incidents = append(incidents, incident)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating incident rows: %w", err)
	}

	return incidents, nil
}

// Update persists changes to an existing incident.
func (r *IncidentRepository) Update(ctx context.Context, incident *domain.Incident) error {
	notesJSON, err := json.Marshal(incident.Notes)
	if err != nil {
		return fmt.Errorf("marshaling notes: %w", err)
	}

	query, args, err := r.sb.Update("incidents").
		Set("title", incident.Title).
		Set("status", string(incident.Status)).
		Set("severity", string(incident.Severity)).
		Set("acknowledged_at", incident.AcknowledgedAt).
		Set("resolved_at", incident.ResolvedAt).
		Set("notes", notesJSON).
		Set("updated_at", time.Now().UTC()).
		Where(sq.Eq{"id": incident.ID}).
		Suffix("RETURNING updated_at").
		ToSql()
	if err != nil {
		return fmt.Errorf("building update query: %w", err)
	}

	err = r.pool.QueryRow(ctx, query, args...).Scan(&incident.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("incident not found: %s", incident.ID)
		}
		return fmt.Errorf("updating incident: %w", err)
	}

	return nil
}

func incidentColumns() []string {
	return []string{
		"id", "service_id", "alert_rule_id", "title",
		"status", "severity", "started_at",
		"acknowledged_at", "resolved_at", "notes",
		"created_at", "updated_at",
	}
}

func scanIncident(row scanner) (*domain.Incident, error) {
	var incident domain.Incident
	var notesJSON []byte
	var alertRuleID *string

	err := row.Scan(
		&incident.ID, &incident.ServiceID, &alertRuleID,
		&incident.Title, &incident.Status, &incident.Severity,
		&incident.StartedAt, &incident.AcknowledgedAt, &incident.ResolvedAt,
		&notesJSON, &incident.CreatedAt, &incident.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}

	if alertRuleID != nil {
		incident.AlertRuleID = *alertRuleID
	}

	if len(notesJSON) > 0 {
		if err := json.Unmarshal(notesJSON, &incident.Notes); err != nil {
			return nil, fmt.Errorf("unmarshaling notes: %w", err)
		}
	}

	return &incident, nil
}

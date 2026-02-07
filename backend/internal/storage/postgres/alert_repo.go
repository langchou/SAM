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

// AlertRuleRepository implements domain.AlertRuleRepository using PostgreSQL.
type AlertRuleRepository struct {
	pool *pgxpool.Pool
	sb   sq.StatementBuilderType
}

// NewAlertRuleRepository creates a new AlertRuleRepository backed by the given connection pool.
func NewAlertRuleRepository(pool *pgxpool.Pool) *AlertRuleRepository {
	return &AlertRuleRepository{
		pool: pool,
		sb:   sq.StatementBuilder.PlaceholderFormat(sq.Dollar),
	}
}

// Create inserts a new alert rule into the database.
func (r *AlertRuleRepository) Create(ctx context.Context, rule *domain.AlertRule) error {
	configJSON, err := json.Marshal(rule.Config)
	if err != nil {
		return fmt.Errorf("marshaling config: %w", err)
	}

	channelsJSON, err := json.Marshal(rule.NotifyChannels)
	if err != nil {
		return fmt.Errorf("marshaling notify_channels: %w", err)
	}

	query, args, err := r.sb.Insert("alert_rules").
		Columns(
			"service_id", "name", "rule_type", "config",
			"notify_channels", "cooldown", "is_enabled",
		).
		Values(
			rule.ServiceID, rule.Name, string(rule.RuleType), configJSON,
			channelsJSON,
			fmt.Sprintf("%d seconds", int(rule.Cooldown.Seconds())),
			rule.IsEnabled,
		).
		Suffix("RETURNING id, created_at, updated_at").
		ToSql()
	if err != nil {
		return fmt.Errorf("building insert query: %w", err)
	}

	err = r.pool.QueryRow(ctx, query, args...).Scan(&rule.ID, &rule.CreatedAt, &rule.UpdatedAt)
	if err != nil {
		return fmt.Errorf("inserting alert rule: %w", err)
	}

	return nil
}

// GetByID retrieves an alert rule by its unique identifier.
func (r *AlertRuleRepository) GetByID(ctx context.Context, id string) (*domain.AlertRule, error) {
	query, args, err := r.sb.Select(alertRuleColumns()...).
		From("alert_rules").
		Where(sq.Eq{"id": id}).
		ToSql()
	if err != nil {
		return nil, fmt.Errorf("building select query: %w", err)
	}

	row := r.pool.QueryRow(ctx, query, args...)
	rule, err := scanAlertRule(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("querying alert rule by id: %w", err)
	}

	return rule, nil
}

// ListByService returns alert rules for a given service.
func (r *AlertRuleRepository) ListByService(ctx context.Context, serviceID string) ([]*domain.AlertRule, error) {
	query, args, err := r.sb.Select(alertRuleColumns()...).
		From("alert_rules").
		Where(sq.Eq{"service_id": serviceID}).
		OrderBy("created_at DESC").
		ToSql()
	if err != nil {
		return nil, fmt.Errorf("building list query: %w", err)
	}

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("querying alert rules: %w", err)
	}
	defer rows.Close()

	var rules []*domain.AlertRule
	for rows.Next() {
		rule, err := scanAlertRule(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning alert rule row: %w", err)
		}
		rules = append(rules, rule)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating alert rule rows: %w", err)
	}

	return rules, nil
}

// Update persists changes to an existing alert rule.
func (r *AlertRuleRepository) Update(ctx context.Context, rule *domain.AlertRule) error {
	configJSON, err := json.Marshal(rule.Config)
	if err != nil {
		return fmt.Errorf("marshaling config: %w", err)
	}

	channelsJSON, err := json.Marshal(rule.NotifyChannels)
	if err != nil {
		return fmt.Errorf("marshaling notify_channels: %w", err)
	}

	query, args, err := r.sb.Update("alert_rules").
		Set("name", rule.Name).
		Set("rule_type", string(rule.RuleType)).
		Set("config", configJSON).
		Set("notify_channels", channelsJSON).
		Set("cooldown", fmt.Sprintf("%d seconds", int(rule.Cooldown.Seconds()))).
		Set("is_enabled", rule.IsEnabled).
		Set("updated_at", time.Now().UTC()).
		Where(sq.Eq{"id": rule.ID}).
		Suffix("RETURNING updated_at").
		ToSql()
	if err != nil {
		return fmt.Errorf("building update query: %w", err)
	}

	err = r.pool.QueryRow(ctx, query, args...).Scan(&rule.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("alert rule not found: %s", rule.ID)
		}
		return fmt.Errorf("updating alert rule: %w", err)
	}

	return nil
}

// Delete removes an alert rule by its unique identifier.
func (r *AlertRuleRepository) Delete(ctx context.Context, id string) error {
	query, args, err := r.sb.Delete("alert_rules").
		Where(sq.Eq{"id": id}).
		ToSql()
	if err != nil {
		return fmt.Errorf("building delete query: %w", err)
	}

	result, err := r.pool.Exec(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("deleting alert rule: %w", err)
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("alert rule not found: %s", id)
	}

	return nil
}

func alertRuleColumns() []string {
	return []string{
		"id", "service_id", "name", "rule_type", "config",
		"notify_channels", "cooldown", "is_enabled",
		"created_at", "updated_at",
	}
}

func scanAlertRule(row scanner) (*domain.AlertRule, error) {
	var rule domain.AlertRule
	var configJSON, channelsJSON []byte
	var cooldown time.Duration

	err := row.Scan(
		&rule.ID, &rule.ServiceID, &rule.Name,
		&rule.RuleType, &configJSON,
		&channelsJSON, &cooldown, &rule.IsEnabled,
		&rule.CreatedAt, &rule.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}

	rule.Cooldown = cooldown

	if len(configJSON) > 0 {
		if err := json.Unmarshal(configJSON, &rule.Config); err != nil {
			return nil, fmt.Errorf("unmarshaling config: %w", err)
		}
	}

	if len(channelsJSON) > 0 {
		if err := json.Unmarshal(channelsJSON, &rule.NotifyChannels); err != nil {
			return nil, fmt.Errorf("unmarshaling notify_channels: %w", err)
		}
	}

	return &rule, nil
}

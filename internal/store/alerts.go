package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/1solomonwakhungu/kfleet/pkg/types"
)

const createAlertRulesTable = `
CREATE TABLE IF NOT EXISTS alert_rules (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	health TEXT NOT NULL,
	severity TEXT NOT NULL,
	cooldown_seconds INTEGER NOT NULL CHECK (cooldown_seconds >= 0),
	enabled INTEGER NOT NULL CHECK (enabled IN (0, 1)),
	created_at TIMESTAMP NOT NULL,
	updated_at TIMESTAMP NOT NULL
)`

const createAlertsTable = `
CREATE TABLE IF NOT EXISTS alerts (
	id TEXT PRIMARY KEY,
	tenant_id TEXT NOT NULL DEFAULT 'default',
	rule_id TEXT NOT NULL,
	rule_name TEXT NOT NULL,
	cluster_id TEXT NOT NULL,
	cluster_name TEXT NOT NULL,
	dedupe_key TEXT NOT NULL,
	health TEXT NOT NULL,
	severity TEXT NOT NULL,
	summary TEXT NOT NULL,
	status TEXT NOT NULL,
	triggered_at TIMESTAMP NOT NULL,
	updated_at TIMESTAMP NOT NULL,
	acknowledged_at TIMESTAMP,
	acknowledged_by TEXT NOT NULL DEFAULT '',
	resolved_at TIMESTAMP,
	delivery_status TEXT NOT NULL,
	delivery_attempts INTEGER NOT NULL DEFAULT 0,
	next_delivery_at TIMESTAMP,
	last_delivery_error TEXT NOT NULL DEFAULT '',
	delivered_at TIMESTAMP,
	dead_lettered_at TIMESTAMP,
	FOREIGN KEY (rule_id) REFERENCES alert_rules(id)
)`

const createAlertHistoryIndex = `
CREATE INDEX IF NOT EXISTS idx_alerts_history
ON alerts(triggered_at DESC, id DESC)`

const createAlertTenantHistoryIndex = `
CREATE INDEX IF NOT EXISTS idx_alerts_tenant_history
ON alerts(tenant_id, triggered_at DESC, id DESC)`

const createAlertDeliveryIndex = `
CREATE INDEX IF NOT EXISTS idx_alerts_delivery
ON alerts(delivery_status, next_delivery_at)`

func seedDefaultAlertRules(db *sql.DB, now time.Time) error {
	defaults := []types.AlertRule{
		{
			ID:              "fleet-health-degraded",
			Name:            "Cluster health degraded",
			Health:          types.HealthDegraded,
			Severity:        types.AlertSeverityWarning,
			CooldownSeconds: int64((15 * time.Minute) / time.Second),
			Enabled:         true,
		},
		{
			ID:              "fleet-health-unreachable",
			Name:            "Cluster unreachable",
			Health:          types.HealthUnreachable,
			Severity:        types.AlertSeverityCritical,
			CooldownSeconds: int64((15 * time.Minute) / time.Second),
			Enabled:         true,
		},
	}
	for _, rule := range defaults {
		if _, err := db.Exec(`
			INSERT OR IGNORE INTO alert_rules (
				id, name, health, severity, cooldown_seconds, enabled, created_at, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			rule.ID, rule.Name, rule.Health, rule.Severity, rule.CooldownSeconds, rule.Enabled, now, now,
		); err != nil {
			return fmt.Errorf("insert %s: %w", rule.ID, err)
		}
	}
	return nil
}

func (s *sqliteStore) ListAlertRules(ctx context.Context) ([]types.AlertRule, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, health, severity, cooldown_seconds, enabled, created_at, updated_at
		FROM alert_rules
		ORDER BY severity DESC, name`)
	if err != nil {
		return nil, fmt.Errorf("list alert rules: %w", err)
	}
	defer rows.Close()

	rules := make([]types.AlertRule, 0)
	for rows.Next() {
		var rule types.AlertRule
		if err := rows.Scan(
			&rule.ID, &rule.Name, &rule.Health, &rule.Severity, &rule.CooldownSeconds,
			&rule.Enabled, &rule.CreatedAt, &rule.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan alert rule: %w", err)
		}
		rules = append(rules, rule)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list alert rules: %w", err)
	}
	return rules, nil
}

func (s *sqliteStore) UpsertAlertRule(ctx context.Context, rule types.AlertRule) error {
	now := rule.UpdatedAt
	if now.IsZero() {
		now = time.Now().UTC()
	}
	createdAt := rule.CreatedAt
	if createdAt.IsZero() {
		createdAt = now
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO alert_rules (
			id, name, health, severity, cooldown_seconds, enabled, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name,
			health = excluded.health,
			severity = excluded.severity,
			cooldown_seconds = excluded.cooldown_seconds,
			enabled = excluded.enabled,
			updated_at = excluded.updated_at`,
		rule.ID, rule.Name, rule.Health, rule.Severity, rule.CooldownSeconds,
		rule.Enabled, createdAt, now,
	)
	if err != nil {
		return fmt.Errorf("upsert alert rule: %w", err)
	}
	return nil
}

func (s *sqliteStore) LastAlertTriggeredAt(ctx context.Context, tenantID, dedupeKey string) (time.Time, error) {
	var triggeredAt time.Time
	err := s.db.QueryRowContext(ctx, `
		SELECT triggered_at
		FROM alerts
		WHERE tenant_id = ? AND dedupe_key = ?
		ORDER BY triggered_at DESC
		LIMIT 1`, normalizeTenantID(tenantID), dedupeKey).Scan(&triggeredAt)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, fmt.Errorf("read last alert: %w", err)
	}
	return triggeredAt, nil
}

func (s *sqliteStore) CreateAlertIfDue(
	ctx context.Context,
	alert types.Alert,
	cooldown time.Duration,
) (created bool, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("begin create alert transaction: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	var lastID string
	var lastTriggered time.Time
	err = tx.QueryRowContext(ctx, `
		SELECT id, triggered_at
		FROM alerts
		WHERE tenant_id = ? AND dedupe_key = ?
		ORDER BY triggered_at DESC
		LIMIT 1`, normalizeTenantID(alert.TenantID), alert.DedupeKey).Scan(&lastID, &lastTriggered)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, fmt.Errorf("read alert cooldown: %w", err)
	}
	if err == nil && alert.TriggeredAt.Before(lastTriggered.Add(cooldown)) {
		// A relapse sends no second webhook, but the alert must not keep
		// saying the problem is over.
		if _, err = tx.ExecContext(ctx, `
			UPDATE alerts
			SET status = ?, resolved_at = NULL, acknowledged_at = NULL, acknowledged_by = '', updated_at = ?
			WHERE id = ? AND status = ?`,
			types.AlertStatusFiring, alert.TriggeredAt, lastID, types.AlertStatusResolved,
		); err != nil {
			return false, fmt.Errorf("reopen alert: %w", err)
		}
		if commitErr := tx.Commit(); commitErr != nil {
			return false, fmt.Errorf("commit alert cooldown check: %w", commitErr)
		}
		return false, nil
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO alerts (
			id, tenant_id, rule_id, rule_name, cluster_id, cluster_name, dedupe_key,
			health, severity, summary, status, triggered_at, updated_at,
			delivery_status, delivery_attempts, next_delivery_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		alert.ID, normalizeTenantID(alert.TenantID), alert.RuleID, alert.RuleName, alert.ClusterID, alert.ClusterName, alert.DedupeKey,
		alert.Health, alert.Severity, alert.Summary, alert.Status, alert.TriggeredAt, alert.UpdatedAt,
		alert.DeliveryStatus, alert.DeliveryAttempts, alert.NextDeliveryAt,
	)
	if err != nil {
		return false, fmt.Errorf("create alert: %w", err)
	}
	if err = tx.Commit(); err != nil {
		return false, fmt.Errorf("commit alert: %w", err)
	}
	return true, nil
}

func (s *sqliteStore) ResolveClusterAlerts(
	ctx context.Context,
	clusterID string,
	health types.ClusterHealth,
	resolvedAt time.Time,
) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE alerts
		SET status = ?, resolved_at = ?, updated_at = ?
		WHERE cluster_id = ?
		  AND health <> ?
		  AND status IN (?, ?)`,
		types.AlertStatusResolved, resolvedAt, resolvedAt, clusterID, health,
		types.AlertStatusFiring, types.AlertStatusAcknowledged,
	)
	if err != nil {
		return fmt.Errorf("resolve cluster alerts: %w", err)
	}
	return nil
}

func (s *sqliteStore) ListAlerts(
	ctx context.Context,
	status types.AlertStatus,
	limit int,
) ([]types.Alert, error) {
	return s.listAlerts(ctx, "", status, limit)
}

func (s *sqliteStore) ListAlertsForTenant(
	ctx context.Context,
	tenantID string,
	status types.AlertStatus,
	limit int,
) ([]types.Alert, error) {
	return s.listAlerts(ctx, normalizeTenantID(tenantID), status, limit)
}

func (s *sqliteStore) listAlerts(
	ctx context.Context,
	tenantID string,
	status types.AlertStatus,
	limit int,
) ([]types.Alert, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	query := alertSelect + `
		FROM alerts`
	args := make([]any, 0, 3)
	where := " WHERE "
	if tenantID != "" {
		query += where + `tenant_id = ?`
		args = append(args, tenantID)
		where = " AND "
	}
	if status != "" {
		query += where + `status = ?`
		args = append(args, status)
	}
	query += ` ORDER BY triggered_at DESC, id DESC LIMIT ?`
	args = append(args, limit)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list alerts: %w", err)
	}
	defer rows.Close()

	alerts := make([]types.Alert, 0)
	for rows.Next() {
		alert, err := scanAlert(rows)
		if err != nil {
			return nil, fmt.Errorf("scan alert: %w", err)
		}
		alerts = append(alerts, alert)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list alerts: %w", err)
	}
	return alerts, nil
}

func (s *sqliteStore) GetAlert(ctx context.Context, id string) (types.Alert, error) {
	row := s.db.QueryRowContext(ctx, alertSelect+` FROM alerts WHERE id = ?`, id)
	return readAlert(row)
}

func (s *sqliteStore) GetAlertForTenant(ctx context.Context, tenantID, id string) (types.Alert, error) {
	row := s.db.QueryRowContext(
		ctx,
		alertSelect+` FROM alerts WHERE tenant_id = ? AND id = ?`,
		normalizeTenantID(tenantID),
		id,
	)
	return readAlert(row)
}

func readAlert(row alertScanner) (types.Alert, error) {
	alert, err := scanAlert(row)
	if errors.Is(err, sql.ErrNoRows) {
		return types.Alert{}, ErrNotFound
	}
	if err != nil {
		return types.Alert{}, fmt.Errorf("get alert: %w", err)
	}
	return alert, nil
}

func (s *sqliteStore) AcknowledgeAlert(
	ctx context.Context,
	id, acknowledgedBy string,
	acknowledgedAt time.Time,
) error {
	return s.acknowledgeAlert(ctx, "", id, acknowledgedBy, acknowledgedAt)
}

func (s *sqliteStore) AcknowledgeAlertForTenant(
	ctx context.Context,
	tenantID, id, acknowledgedBy string,
	acknowledgedAt time.Time,
) error {
	return s.acknowledgeAlert(ctx, normalizeTenantID(tenantID), id, acknowledgedBy, acknowledgedAt)
}

func (s *sqliteStore) acknowledgeAlert(
	ctx context.Context,
	tenantID, id, acknowledgedBy string,
	acknowledgedAt time.Time,
) error {
	query := `
		UPDATE alerts
		SET status = ?, acknowledged_at = ?, acknowledged_by = ?, updated_at = ?
		WHERE id = ? AND status = ?`
	args := []any{
		types.AlertStatusAcknowledged, acknowledgedAt, acknowledgedBy, acknowledgedAt,
		id, types.AlertStatusFiring,
	}
	if tenantID != "" {
		query += ` AND tenant_id = ?`
		args = append(args, tenantID)
	}
	result, err := s.db.ExecContext(ctx, `
		`+query, args...)
	if err != nil {
		return fmt.Errorf("acknowledge alert: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read acknowledge result: %w", err)
	}
	if affected == 1 {
		return nil
	}
	var getErr error
	if tenantID == "" {
		_, getErr = s.GetAlert(ctx, id)
	} else {
		_, getErr = s.GetAlertForTenant(ctx, tenantID, id)
	}
	if errors.Is(getErr, ErrNotFound) {
		return ErrNotFound
	} else if getErr != nil {
		return getErr
	}
	return ErrInvalidState
}

// CountDeadLetteredAlerts returns the number of alerts that exhausted their
// delivery attempts and sit in the dead-letter state.
func (s *sqliteStore) CountDeadLetteredAlerts(ctx context.Context) (int64, error) {
	var count int64
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM alerts
		WHERE delivery_status = ?`, types.AlertDeliveryDeadLetter,
	).Scan(&count); err != nil {
		return 0, fmt.Errorf("count dead-lettered alerts: %w", err)
	}
	return count, nil
}

func (s *sqliteStore) ListDueAlertDeliveries(
	ctx context.Context,
	now time.Time,
	limit int,
) ([]types.Alert, error) {
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	rows, err := s.db.QueryContext(ctx, alertSelect+`
		FROM alerts
		WHERE delivery_status IN (?, ?)
		  AND next_delivery_at IS NOT NULL
		  AND next_delivery_at <= ?
		ORDER BY next_delivery_at, triggered_at
		LIMIT ?`,
		types.AlertDeliveryPending, types.AlertDeliveryRetrying, now, limit,
	)
	if err != nil {
		return nil, fmt.Errorf("list due alert deliveries: %w", err)
	}
	defer rows.Close()

	alerts := make([]types.Alert, 0)
	for rows.Next() {
		alert, err := scanAlert(rows)
		if err != nil {
			return nil, fmt.Errorf("scan due alert: %w", err)
		}
		alerts = append(alerts, alert)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list due alert deliveries: %w", err)
	}
	return alerts, nil
}

func (s *sqliteStore) RecordAlertDelivered(
	ctx context.Context,
	id string,
	attempts int,
	deliveredAt time.Time,
) error {
	result, err := s.db.ExecContext(ctx, `
		UPDATE alerts
		SET delivery_status = ?, delivery_attempts = ?, next_delivery_at = NULL,
		    last_delivery_error = '', delivered_at = ?, updated_at = ?
		WHERE id = ?`,
		types.AlertDeliveryDelivered, attempts, deliveredAt, deliveredAt, id,
	)
	if err != nil {
		return fmt.Errorf("record alert delivered: %w", err)
	}
	return requireAffectedRow(result)
}

func (s *sqliteStore) RecordAlertDeliveryFailure(
	ctx context.Context,
	id string,
	attempts int,
	nextAttemptAt *time.Time,
	deliveryError string,
	failedAt time.Time,
) error {
	status := types.AlertDeliveryRetrying
	var deadLetteredAt *time.Time
	if nextAttemptAt == nil {
		status = types.AlertDeliveryDeadLetter
		deadLetteredAt = &failedAt
	}
	result, err := s.db.ExecContext(ctx, `
		UPDATE alerts
		SET delivery_status = ?, delivery_attempts = ?, next_delivery_at = ?,
		    last_delivery_error = ?, dead_lettered_at = ?, updated_at = ?
		WHERE id = ?`,
		status, attempts, nextAttemptAt, deliveryError, deadLetteredAt, failedAt, id,
	)
	if err != nil {
		return fmt.Errorf("record alert delivery failure: %w", err)
	}
	return requireAffectedRow(result)
}

const alertSelect = `
	SELECT id, tenant_id, rule_id, rule_name, cluster_id, cluster_name, dedupe_key,
	       health, severity, summary, status, triggered_at, updated_at,
	       acknowledged_at, acknowledged_by, resolved_at, delivery_status,
	       delivery_attempts, next_delivery_at, last_delivery_error,
	       delivered_at, dead_lettered_at`

type alertScanner interface {
	Scan(dest ...any) error
}

func scanAlert(scanner alertScanner) (types.Alert, error) {
	var alert types.Alert
	var acknowledgedAt, resolvedAt, nextDeliveryAt, deliveredAt, deadLetteredAt sql.NullTime
	err := scanner.Scan(
		&alert.ID, &alert.TenantID, &alert.RuleID, &alert.RuleName, &alert.ClusterID, &alert.ClusterName, &alert.DedupeKey,
		&alert.Health, &alert.Severity, &alert.Summary, &alert.Status, &alert.TriggeredAt, &alert.UpdatedAt,
		&acknowledgedAt, &alert.AcknowledgedBy, &resolvedAt, &alert.DeliveryStatus,
		&alert.DeliveryAttempts, &nextDeliveryAt, &alert.LastDeliveryError,
		&deliveredAt, &deadLetteredAt,
	)
	if err != nil {
		return types.Alert{}, err
	}
	alert.AcknowledgedAt = nullTimePointer(acknowledgedAt)
	alert.ResolvedAt = nullTimePointer(resolvedAt)
	alert.NextDeliveryAt = nullTimePointer(nextDeliveryAt)
	alert.DeliveredAt = nullTimePointer(deliveredAt)
	alert.DeadLetteredAt = nullTimePointer(deadLetteredAt)
	return alert, nil
}

func nullTimePointer(value sql.NullTime) *time.Time {
	if !value.Valid {
		return nil
	}
	return &value.Time
}

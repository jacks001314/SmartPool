package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/syntropy/model-gateway/internal/store"
)

func scanRequestEvent(row rowScanner) (*store.RequestEvent, error) {
	var event store.RequestEvent
	var errorClass, usageSource *string
	err := row.Scan(
		&event.RequestID, &event.TenantID, &event.UserID, &event.AccessKeyID, &event.AccessKeyName,
		&event.ConnectionID, &event.Provider, &event.PublicModelID, &event.UpstreamModelID,
		&event.StartedAt, &event.CompletedAt, &event.StatusCode, &errorClass, &usageSource,
		&event.InputTokens, &event.CachedInputTokens, &event.OutputTokens, &event.CostMicros,
		&event.FirstTokenMS, &event.DurationMS, &event.ClientIPHash,
	)
	if err != nil {
		return nil, mapErr(err)
	}
	if errorClass != nil {
		event.ErrorClass = *errorClass
	}
	if usageSource != nil {
		event.UsageSource = *usageSource
	}
	event.ClientIPHash = append([]byte(nil), event.ClientIPHash...)
	return &event, nil
}

const requestEventColumns = `request_id, tenant_id, user_id, access_key_id, access_key_name, connection_id,
	provider, public_model_id, upstream_model_id, started_at, completed_at, status_code, error_class, usage_source,
	input_tokens, cached_input_tokens, output_tokens, cost_micros, first_token_ms, duration_ms, client_ip_hash`

func (s *Store) CreateRequestEvent(ctx context.Context, event *store.RequestEvent) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO request_events (`+requestEventColumns+`)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21)
		ON CONFLICT (request_id) DO NOTHING`,
		event.RequestID, event.TenantID, event.UserID, event.AccessKeyID, event.AccessKeyName,
		event.ConnectionID, event.Provider, event.PublicModelID, event.UpstreamModelID,
		event.StartedAt, event.CompletedAt, event.StatusCode, nullableString(event.ErrorClass),
		nullableString(event.UsageSource), event.InputTokens, event.CachedInputTokens, event.OutputTokens,
		event.CostMicros, event.FirstTokenMS, event.DurationMS, event.ClientIPHash)
	return mapErr(err)
}

func (s *Store) FinishRequestEvent(ctx context.Context, event *store.RequestEvent) error {
	tag, err := s.pool.Exec(ctx, `UPDATE request_events SET
		completed_at=$3, status_code=$4, error_class=$5, usage_source=$6, input_tokens=$7,
		cached_input_tokens=$8, output_tokens=$9, cost_micros=$10, first_token_ms=$11, duration_ms=$12
		WHERE request_id=$1 AND tenant_id=$2`,
		event.RequestID, event.TenantID, event.CompletedAt, event.StatusCode, nullableString(event.ErrorClass),
		nullableString(event.UsageSource), event.InputTokens, event.CachedInputTokens, event.OutputTokens,
		event.CostMicros, event.FirstTokenMS, event.DurationMS)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *Store) GetRequestEvent(ctx context.Context, tenantID, requestID string) (*store.RequestEvent, error) {
	return scanRequestEvent(s.pool.QueryRow(ctx, `SELECT `+requestEventColumns+` FROM request_events
		WHERE tenant_id=$1 AND request_id=$2`, tenantID, requestID))
}

func (s *Store) ListRequestEvents(ctx context.Context, tenantID string, filter store.RequestFilter) ([]store.RequestEvent, string, error) {
	args := []any{tenantID}
	where := []string{"tenant_id=$1"}
	add := func(clause string, value any) {
		args = append(args, value)
		where = append(where, fmt.Sprintf(clause, len(args)))
	}
	if filter.From != nil {
		add("started_at >= $%d", *filter.From)
	}
	if filter.To != nil {
		add("started_at < $%d", *filter.To)
	}
	if filter.Provider != "" {
		add("provider = $%d", filter.Provider)
	}
	if filter.Model != "" {
		add("public_model_id = $%d", filter.Model)
	}
	if filter.ConnectionID != "" {
		add("connection_id = $%d", filter.ConnectionID)
	}
	if filter.AccessKeyID != "" {
		add("access_key_id = $%d", filter.AccessKeyID)
	}
	if filter.Status == "success" {
		where = append(where, "status_code >= 200 AND status_code < 300")
	} else if filter.Status == "error" {
		where = append(where, "(status_code < 200 OR status_code >= 300)")
	}
	if filter.Cursor != "" {
		args = append(args, filter.Cursor)
		where = append(where, fmt.Sprintf("(started_at, request_id) < (SELECT started_at, request_id FROM request_events WHERE tenant_id=$1 AND request_id=$%d)", len(args)))
	}
	limit := filter.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	args = append(args, limit+1)
	query := `SELECT ` + requestEventColumns + ` FROM request_events WHERE ` + strings.Join(where, " AND ") +
		fmt.Sprintf(` ORDER BY started_at DESC, request_id DESC LIMIT $%d`, len(args))
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	var events []store.RequestEvent
	for rows.Next() {
		event, err := scanRequestEvent(rows)
		if err != nil {
			return nil, "", err
		}
		events = append(events, *event)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	next := ""
	if len(events) > limit {
		next = events[limit-1].RequestID
		events = events[:limit]
	}
	return events, next, nil
}

func (s *Store) ConnectionMetrics(ctx context.Context, tenantID string, since time.Time) ([]store.ConnectionMetrics, error) {
	rows, err := s.pool.Query(ctx, `SELECT connection_id, COUNT(*),
		COUNT(*) FILTER (WHERE status_code < 200 OR status_code >= 300),
		COALESCE(PERCENTILE_CONT(0.95) WITHIN GROUP (ORDER BY duration_ms), 0),
		MAX(started_at)
		FROM request_events WHERE tenant_id=$1 AND started_at >= $2 AND connection_id <> ''
		GROUP BY connection_id`, tenantID, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var metrics []store.ConnectionMetrics
	for rows.Next() {
		var item store.ConnectionMetrics
		var p95 float64
		var last time.Time
		if err := rows.Scan(&item.ConnectionID, &item.Requests, &item.Errors, &p95, &last); err != nil {
			return nil, err
		}
		item.LatencyP95 = int64(p95)
		item.LastRequestedAt = &last
		metrics = append(metrics, item)
	}
	return metrics, rows.Err()
}

func (s *Store) UsageSummary(ctx context.Context, tenantID string, from, to time.Time) (*store.UsageSummary, error) {
	return s.usageSummary(ctx, tenantID, from, to)
}

func (s *Store) usageSummary(ctx context.Context, tenantID string, from, to time.Time) (*store.UsageSummary, error) {
	where, args := usageScope(tenantID, from, to)
	var summary store.UsageSummary
	var p95 float64
	query := `SELECT
		COUNT(*),
		COUNT(*) FILTER (WHERE status_code BETWEEN 200 AND 299),
		COUNT(*) FILTER (WHERE status_code < 200 OR status_code >= 300),
		COALESCE(SUM(input_tokens),0), COALESCE(SUM(output_tokens),0), COALESCE(SUM(cost_micros),0),
		COALESCE(ROUND(AVG(duration_ms))::bigint,0),
		COALESCE(PERCENTILE_CONT(0.95) WITHIN GROUP (ORDER BY duration_ms),0),
		COUNT(DISTINCT access_key_id) FILTER (WHERE access_key_id <> ''),
		COUNT(DISTINCT connection_id) FILTER (WHERE connection_id <> '')
		FROM request_events WHERE ` + where
	err := s.pool.QueryRow(ctx, query, args...).Scan(
		&summary.Requests, &summary.Successes, &summary.Errors, &summary.InputTokens,
		&summary.OutputTokens, &summary.CostMicros, &summary.AvgLatencyMS, &p95,
		&summary.ActiveKeys, &summary.ActiveConnections,
	)
	if err != nil {
		return nil, err
	}
	summary.P95LatencyMS = int64(p95)
	return &summary, nil
}

func (s *Store) UsageTimeseries(ctx context.Context, tenantID string, from, to time.Time) ([]store.TrendPoint, error) {
	return s.usageTimeseries(ctx, tenantID, from, to)
}

func (s *Store) usageTimeseries(ctx context.Context, tenantID string, from, to time.Time) ([]store.TrendPoint, error) {
	where, args := usageScope(tenantID, from, to)
	query := `SELECT to_char(date_trunc('day', started_at AT TIME ZONE 'UTC'), 'MM/DD'),
		COUNT(*), COALESCE(SUM(input_tokens),0), COALESCE(SUM(output_tokens),0), COALESCE(SUM(cost_micros),0),
		COUNT(*) FILTER (WHERE status_code < 200 OR status_code >= 300)
		FROM request_events WHERE ` + where + `
		GROUP BY 1 ORDER BY MIN(started_at)`
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var points []store.TrendPoint
	for rows.Next() {
		var point store.TrendPoint
		if err := rows.Scan(&point.Label, &point.Requests, &point.InputTokens, &point.OutputTokens, &point.CostMicros, &point.Errors); err != nil {
			return nil, err
		}
		points = append(points, point)
	}
	return points, rows.Err()
}

func (s *Store) UsageBreakdown(ctx context.Context, tenantID string, from, to time.Time) ([]store.Breakdown, error) {
	return s.usageBreakdown(ctx, tenantID, from, to)
}

func (s *Store) usageBreakdown(ctx context.Context, tenantID string, from, to time.Time) ([]store.Breakdown, error) {
	where, args := usageScope(tenantID, from, to)
	query := `SELECT public_model_id, public_model_id, COUNT(*),
		COALESCE(SUM(input_tokens+output_tokens),0), COALESCE(SUM(cost_micros),0)
		FROM request_events WHERE ` + where + `
		GROUP BY public_model_id ORDER BY COUNT(*) DESC`
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []store.Breakdown
	for rows.Next() {
		var item store.Breakdown
		if err := rows.Scan(&item.Key, &item.Label, &item.Requests, &item.Tokens, &item.CostMicros); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) AdminUsageOverview(ctx context.Context, from, to time.Time, userLimit int) (*store.AdminUsageOverview, error) {
	if userLimit <= 0 {
		userLimit = 20
	}
	if userLimit > 100 {
		userLimit = 100
	}
	summary, err := s.usageSummary(ctx, "", from, to)
	if err != nil {
		return nil, err
	}
	timeseries, err := s.usageTimeseries(ctx, "", from, to)
	if err != nil {
		return nil, err
	}
	models, err := s.usageBreakdown(ctx, "", from, to)
	if err != nil {
		return nil, err
	}
	providers, err := s.adminUsageProviders(ctx, from, to)
	if err != nil {
		return nil, err
	}
	users, err := s.adminUsageUsers(ctx, from, to, userLimit)
	if err != nil {
		return nil, err
	}
	return &store.AdminUsageOverview{
		Summary: summary, Timeseries: timeseries, Models: models, Providers: providers, Users: users,
	}, nil
}

func (s *Store) adminUsageProviders(ctx context.Context, from, to time.Time) ([]store.Breakdown, error) {
	where, args := usageScope("", from, to)
	query := `SELECT provider, provider, COUNT(*),
		COALESCE(SUM(input_tokens+output_tokens),0), COALESCE(SUM(cost_micros),0)
		FROM request_events WHERE ` + where + `
		GROUP BY provider ORDER BY COUNT(*) DESC`
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []store.Breakdown
	for rows.Next() {
		var item store.Breakdown
		if err := rows.Scan(&item.Key, &item.Label, &item.Requests, &item.Tokens, &item.CostMicros); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) adminUsageUsers(ctx context.Context, from, to time.Time, limit int) ([]store.AdminUsageUser, error) {
	rows, err := s.pool.Query(ctx, `SELECT e.user_id, e.tenant_id,
		COALESCE(u.email,''), COALESCE(u.display_name,''), COALESCE(t.name,''),
		COUNT(*), COUNT(*) FILTER (WHERE e.status_code < 200 OR e.status_code >= 300),
		COALESCE(SUM(e.input_tokens),0), COALESCE(SUM(e.output_tokens),0),
		COALESCE(SUM(e.cost_micros),0), MAX(e.started_at)
		FROM request_events e
		LEFT JOIN users u ON u.id = e.user_id
		LEFT JOIN tenants t ON t.id = e.tenant_id
		WHERE e.started_at >= $1 AND e.started_at < $2
		GROUP BY e.user_id, e.tenant_id, u.email, u.display_name, t.name
		ORDER BY SUM(e.cost_micros) DESC, COUNT(*) DESC, e.user_id
		LIMIT $3`, from, to, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []store.AdminUsageUser
	for rows.Next() {
		var item store.AdminUsageUser
		var lastRequestAt time.Time
		if err := rows.Scan(
			&item.UserID, &item.TenantID, &item.UserEmail, &item.UserDisplayName, &item.TenantName,
			&item.Requests, &item.Errors, &item.InputTokens, &item.OutputTokens, &item.CostMicros,
			&lastRequestAt,
		); err != nil {
			return nil, err
		}
		item.LastRequestAt = &lastRequestAt
		items = append(items, item)
	}
	return items, rows.Err()
}

func usageScope(tenantID string, from, to time.Time) (string, []any) {
	if tenantID == "" {
		return "started_at >= $1 AND started_at < $2", []any{from, to}
	}
	return "tenant_id=$1 AND started_at >= $2 AND started_at < $3", []any{tenantID, from, to}
}

func (s *Store) CreateAuditLog(ctx context.Context, log *store.AuditLog) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO admin_audit_logs
		(id, actor_user_id, action, target_type, target_id, summary, request_id, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		log.ID, log.ActorUserID, log.Action, log.TargetType, log.TargetID, log.Summary, nullableString(log.RequestID), log.CreatedAt)
	return mapErr(err)
}

func (s *Store) ListAuditLogs(ctx context.Context, limit int) ([]store.AuditLog, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.pool.Query(ctx, `SELECT id, actor_user_id, action, target_type, target_id, summary, COALESCE(request_id,''), created_at
		FROM admin_audit_logs ORDER BY created_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var logs []store.AuditLog
	for rows.Next() {
		var log store.AuditLog
		if err := rows.Scan(&log.ID, &log.ActorUserID, &log.Action, &log.TargetType, &log.TargetID, &log.Summary, &log.RequestID, &log.CreatedAt); err != nil {
			return nil, err
		}
		logs = append(logs, log)
	}
	return logs, rows.Err()
}

func (s *Store) AdminStats(ctx context.Context, since time.Time) (*store.AdminStats, error) {
	var stats store.AdminStats
	err := s.pool.QueryRow(ctx, `SELECT
		(SELECT COUNT(*) FROM users WHERE status <> 'deleted'),
		(SELECT COUNT(*) FROM users WHERE status='active'),
		(SELECT COUNT(*) FROM provider_connections WHERE status <> 'deleted'),
		(SELECT COUNT(*) FROM provider_connections WHERE enabled=true AND status='active'),
		(SELECT COUNT(*) FROM request_events WHERE started_at >= $1),
		(SELECT COUNT(*) FROM request_events WHERE started_at >= $1 AND status_code >= 200 AND status_code < 300),
		(SELECT COUNT(*) FROM request_events WHERE started_at >= $1 AND (status_code < 200 OR status_code >= 300)),
		(SELECT COALESCE(SUM(input_tokens),0) FROM request_events WHERE started_at >= $1),
		(SELECT COALESCE(SUM(output_tokens),0) FROM request_events WHERE started_at >= $1),
		(SELECT COALESCE(SUM(cost_micros),0) FROM request_events WHERE started_at >= $1),
		(SELECT COALESCE(ROUND(AVG(duration_ms)),0)::bigint FROM request_events WHERE started_at >= $1 AND duration_ms IS NOT NULL),
		(SELECT COUNT(*) FROM feedback WHERE status='open'),
		(SELECT COUNT(*) FROM feedback WHERE status='in_progress'),
		(SELECT COUNT(*) FROM feedback WHERE status='resolved'),
		(SELECT COUNT(*) FROM feedback)`, since).
		Scan(&stats.Users, &stats.ActiveUsers, &stats.Connections, &stats.ActiveConnections,
			&stats.Requests24h, &stats.Successes24h, &stats.Errors24h,
			&stats.InputTokens24h, &stats.OutputTokens24h, &stats.CostMicros24h, &stats.AvgLatencyMS24h,
			&stats.OpenFeedback, &stats.InProgressFeedback, &stats.ResolvedFeedback, &stats.FeedbackTotal)
	if err != nil {
		return nil, err
	}
	return &stats, nil
}

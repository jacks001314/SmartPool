package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/syntropy/model-gateway/internal/store"
)

func (s *Store) CreateFeedback(ctx context.Context, item *store.Feedback) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO feedback
		(id, tenant_id, user_id, category, message, page_url, status, admin_note,
		delivery_status, external_issue_number, external_issue_url, delivery_error,
		created_at, updated_at, resolved_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`,
		item.ID, item.TenantID, item.UserID, item.Category, item.Message, nullableString(item.PageURL),
		item.Status, nullableString(item.AdminNote), item.DeliveryStatus, nullableInt64(item.ExternalIssueNumber),
		nullableString(item.ExternalIssueURL), nullableString(item.DeliveryError),
		item.CreatedAt, item.UpdatedAt, item.ResolvedAt)
	return mapErr(err)
}

func (s *Store) GetFeedback(ctx context.Context, id string) (*store.Feedback, error) {
	row := s.pool.QueryRow(ctx, feedbackSelect+` WHERE f.id=$1`, id)
	var item store.Feedback
	if err := row.Scan(feedbackScanTargets(&item)...); err != nil {
		return nil, mapErr(err)
	}
	return &item, nil
}

func (s *Store) ListFeedback(ctx context.Context, status string, limit int) ([]store.Feedback, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := s.pool.Query(ctx, feedbackSelect+` WHERE ($1='' OR f.status=$1)
		ORDER BY f.created_at DESC LIMIT $2`, status, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]store.Feedback, 0)
	for rows.Next() {
		var item store.Feedback
		if err := rows.Scan(feedbackScanTargets(&item)...); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

const feedbackSelect = `SELECT f.id, f.tenant_id, COALESCE(t.name,''), f.user_id,
	COALESCE(u.email,''), COALESCE(u.display_name,''), f.category, f.message, COALESCE(f.page_url,''),
	f.status, COALESCE(f.admin_note,''), f.delivery_status, COALESCE(f.external_issue_number,0),
	COALESCE(f.external_issue_url,''), COALESCE(f.delivery_error,''), f.created_at, f.updated_at, f.resolved_at
	FROM feedback f
	LEFT JOIN users u ON u.id=f.user_id
	LEFT JOIN tenants t ON t.id=f.tenant_id`

func feedbackScanTargets(item *store.Feedback) []any {
	return []any{
		&item.ID, &item.TenantID, &item.TenantName, &item.UserID, &item.UserEmail, &item.UserDisplayName,
		&item.Category, &item.Message, &item.PageURL, &item.Status, &item.AdminNote,
		&item.DeliveryStatus, &item.ExternalIssueNumber, &item.ExternalIssueURL, &item.DeliveryError,
		&item.CreatedAt, &item.UpdatedAt, &item.ResolvedAt,
	}
}

func (s *Store) UpdateFeedback(ctx context.Context, id, status, adminNote string, at time.Time, resolvedAt *time.Time) error {
	tag, err := s.pool.Exec(ctx, `UPDATE feedback
		SET status=$2, admin_note=$3, updated_at=$4, resolved_at=$5
		WHERE id=$1`, id, status, nullableString(adminNote), at, resolvedAt)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *Store) UpdateFeedbackDelivery(ctx context.Context, id, deliveryStatus string, issueNumber int64, issueURL, deliveryError string, at time.Time) error {
	tag, err := s.pool.Exec(ctx, `UPDATE feedback
		SET delivery_status=$2, external_issue_number=$3, external_issue_url=$4,
			delivery_error=$5, updated_at=$6
		WHERE id=$1`, id, deliveryStatus, nullableInt64(issueNumber), nullableString(issueURL),
		nullableString(deliveryError), at)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *Store) AdminUserUsage(ctx context.Context, since time.Time) (map[string]store.UserUsageSummary, error) {
	rows, err := s.pool.Query(ctx, `SELECT user_id, COUNT(*),
		COUNT(*) FILTER (WHERE status_code < 200 OR status_code >= 300),
		COALESCE(SUM(input_tokens),0), COALESCE(SUM(output_tokens),0),
		COALESCE(SUM(cost_micros),0), MAX(started_at)
		FROM request_events WHERE started_at >= $1 GROUP BY user_id`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[string]store.UserUsageSummary)
	for rows.Next() {
		var userID string
		var item store.UserUsageSummary
		if err := rows.Scan(&userID, &item.Requests, &item.Errors, &item.InputTokens, &item.OutputTokens, &item.CostMicros, &item.LastRequestAt); err != nil {
			return nil, err
		}
		result[userID] = item
	}
	return result, rows.Err()
}

func (s *Store) ListAdminRequestLogs(ctx context.Context, filter store.AdminRequestLogFilter) ([]store.AdminRequestLog, error) {
	limit := filter.Limit
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	args := make([]any, 0, 7)
	placeholder := func(value any) string {
		args = append(args, value)
		return fmt.Sprintf("$%d", len(args))
	}
	where := []string{"TRUE"}
	if filter.From != nil {
		where = append(where, "re.started_at >= "+placeholder(*filter.From))
	}
	if filter.To != nil {
		where = append(where, "re.started_at < "+placeholder(*filter.To))
	}
	if filter.Provider != "" {
		where = append(where, "re.provider = "+placeholder(filter.Provider))
	}
	switch filter.Outcome {
	case "", "all":
	case "success":
		where = append(where, "re.status_code >= 200 AND re.status_code < 300")
	case "errors":
		where = append(where, "(re.status_code < 200 OR re.status_code >= 300)")
	case "rate_limited":
		where = append(where, "re.status_code = 429")
	case "canceled":
		where = append(where, "re.status_code = 499")
	default:
		return nil, fmt.Errorf("unsupported request log outcome %q", filter.Outcome)
	}
	if query := strings.TrimSpace(filter.Query); query != "" {
		pattern := "%" + query + "%"
		param := placeholder(pattern)
		where = append(where, fmt.Sprintf(`(
			re.request_id ILIKE %[1]s OR re.connection_id ILIKE %[1]s OR re.public_model_id ILIKE %[1]s OR
			re.upstream_model_id ILIKE %[1]s OR re.error_class ILIKE %[1]s OR
			COALESCE(re.access_key_name,'') ILIKE %[1]s OR
			COALESCE(u.email,'') ILIKE %[1]s OR COALESCE(t.name,'') ILIKE %[1]s
		)`, param))
	}
	limitParam := placeholder(limit)
	statement := `SELECT re.request_id, re.tenant_id, COALESCE(t.name,''),
		re.user_id, COALESCE(u.email,''), COALESCE(re.access_key_name,''), re.connection_id, re.provider,
		re.public_model_id, re.upstream_model_id, re.started_at, re.completed_at, re.status_code,
		COALESCE(re.error_class,''), re.input_tokens, re.output_tokens, re.cost_micros,
		re.first_token_ms, re.duration_ms
		FROM request_events re
		LEFT JOIN users u ON u.id=re.user_id
		LEFT JOIN tenants t ON t.id=re.tenant_id
		WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY re.started_at DESC LIMIT ` + limitParam
	rows, err := s.pool.Query(ctx, statement, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]store.AdminRequestLog, 0)
	for rows.Next() {
		var item store.AdminRequestLog
		if err := rows.Scan(
			&item.RequestID, &item.TenantID, &item.TenantName, &item.UserID, &item.UserEmail,
			&item.AccessKeyName, &item.ConnectionID, &item.Provider, &item.PublicModelID, &item.UpstreamModelID,
			&item.StartedAt, &item.CompletedAt, &item.StatusCode, &item.ErrorClass,
			&item.InputTokens, &item.OutputTokens, &item.CostMicros, &item.FirstTokenMS, &item.DurationMS,
		); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

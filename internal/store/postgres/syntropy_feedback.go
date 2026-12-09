package postgres

import (
	"context"
	"encoding/json"
	"time"

	"github.com/syntropy/model-gateway/internal/store"
)

func (s *Store) CreateSyntropyFeedback(ctx context.Context, item *store.SyntropyFeedback) (bool, error) {
	values := item.Attributes
	if values == nil {
		values = map[string]string{}
	}
	attributes, err := json.Marshal(values)
	if err != nil {
		return false, err
	}
	tag, err := s.pool.Exec(ctx, `INSERT INTO syntropy_feedback_events
		(report_id, schema_version, fingerprint, occurrence_count, event_id, tenant_id, user_id,
		 access_key_id, access_key_name, source, kind, severity, component, error_code, message, stack,
		 route, window_id, node_id, agent_id, task_id, thread_id, trace_id, app_version, build_version,
		 platform, architecture, occurred_at, attributes, master_id, master_app_version,
		 master_platform, master_architecture, received_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,
			$24,$25,$26,$27,$28,$29,$30,$31,$32,$33,$34)
		ON CONFLICT (report_id) DO NOTHING`,
		item.ReportID, item.SchemaVersion, item.Fingerprint, item.OccurrenceCount, item.EventID,
		item.TenantID, item.UserID, item.AccessKeyID, item.AccessKeyName, item.Source, item.Kind,
		item.Severity, nullableString(item.Component), nullableString(item.ErrorCode),
		nullableString(item.Message), nullableString(item.Stack), nullableString(item.Route),
		nullableString(item.WindowID), nullableString(item.NodeID), nullableString(item.AgentID),
		nullableString(item.TaskID), nullableString(item.ThreadID), nullableString(item.TraceID),
		nullableString(item.AppVersion), nullableString(item.BuildVersion), nullableString(item.Platform),
		nullableString(item.Architecture), item.OccurredAt, attributes, nullableString(item.MasterID),
		nullableString(item.MasterAppVersion), nullableString(item.MasterPlatform),
		nullableString(item.MasterArchitecture), item.ReceivedAt)
	if err != nil {
		return false, mapErr(err)
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Store) ListSyntropyFeedback(ctx context.Context, limit int) ([]store.SyntropyFeedback, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := s.pool.Query(ctx, `SELECT
			sf.report_id, sf.schema_version, sf.fingerprint, sf.occurrence_count, sf.event_id,
			sf.tenant_id, COALESCE(t.name,''), sf.user_id, COALESCE(u.email,''), COALESCE(u.display_name,''),
			sf.access_key_id, sf.access_key_name, sf.source, sf.kind, sf.severity,
			COALESCE(sf.component,''), COALESCE(sf.error_code,''), COALESCE(sf.message,''),
			COALESCE(sf.stack,''), COALESCE(sf.route,''), COALESCE(sf.window_id,''),
			COALESCE(sf.node_id,''), COALESCE(sf.agent_id,''), COALESCE(sf.task_id,''),
			COALESCE(sf.thread_id,''), COALESCE(sf.trace_id,''), COALESCE(sf.app_version,''),
			COALESCE(sf.build_version,''), COALESCE(sf.platform,''), COALESCE(sf.architecture,''),
			sf.occurred_at, sf.attributes, COALESCE(sf.master_id,''), COALESCE(sf.master_app_version,''),
			COALESCE(sf.master_platform,''), COALESCE(sf.master_architecture,''), sf.received_at
		FROM syntropy_feedback_events sf
		LEFT JOIN users u ON u.id=sf.user_id
		LEFT JOIN tenants t ON t.id=sf.tenant_id
		ORDER BY sf.received_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]store.SyntropyFeedback, 0)
	for rows.Next() {
		var item store.SyntropyFeedback
		var attributes []byte
		if err := rows.Scan(
			&item.ReportID, &item.SchemaVersion, &item.Fingerprint, &item.OccurrenceCount, &item.EventID,
			&item.TenantID, &item.TenantName, &item.UserID, &item.UserEmail, &item.UserDisplayName,
			&item.AccessKeyID, &item.AccessKeyName, &item.Source, &item.Kind, &item.Severity,
			&item.Component, &item.ErrorCode, &item.Message, &item.Stack, &item.Route, &item.WindowID,
			&item.NodeID, &item.AgentID, &item.TaskID, &item.ThreadID, &item.TraceID, &item.AppVersion,
			&item.BuildVersion, &item.Platform, &item.Architecture, &item.OccurredAt, &attributes,
			&item.MasterID, &item.MasterAppVersion, &item.MasterPlatform, &item.MasterArchitecture,
			&item.ReceivedAt,
		); err != nil {
			return nil, err
		}
		if len(attributes) > 0 {
			_ = json.Unmarshal(attributes, &item.Attributes)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) SyntropyFeedbackStats(ctx context.Context, since time.Time) (*store.SyntropyFeedbackStats, error) {
	var stats store.SyntropyFeedbackStats
	err := s.pool.QueryRow(ctx, `SELECT
			COUNT(*),
			COUNT(*) FILTER (WHERE received_at >= $1),
			COUNT(*) FILTER (WHERE received_at >= $1 AND severity IN ('error','fatal')),
			COUNT(*) FILTER (WHERE kind='feedback.test'),
			MAX(received_at)
		FROM syntropy_feedback_events`, since).
		Scan(&stats.Total, &stats.Last24h, &stats.Errors24h, &stats.Tests, &stats.LastReceivedAt)
	if err != nil {
		return nil, err
	}
	return &stats, nil
}

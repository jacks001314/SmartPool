package consoleapi

import (
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/syntropy/model-gateway/internal/apperr"
	"github.com/syntropy/model-gateway/internal/store"
)

func (s *Server) handleUsageSummary(w http.ResponseWriter, r *http.Request) {
	rc, _ := s.requestContext(r)
	from, to, err := parseRange(r, 30*24*time.Hour)
	if err != nil {
		writeError(w, r, err)
		return
	}
	summary, err := s.store.UsageSummary(r.Context(), rc.Session.Tenant.ID, from, to)
	if err != nil {
		writeError(w, r, apperr.ErrInternal)
		return
	}
	writeJSON(w, http.StatusOK, usageSummaryView(summary))
}

func (s *Server) handleUsageTimeseries(w http.ResponseWriter, r *http.Request) {
	rc, _ := s.requestContext(r)
	from, to, err := parseRange(r, 30*24*time.Hour)
	if err != nil {
		writeError(w, r, err)
		return
	}
	points, err := s.store.UsageTimeseries(r.Context(), rc.Session.Tenant.ID, from, to)
	if err != nil {
		writeError(w, r, apperr.ErrInternal)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": trendPointsView(points)})
}

func (s *Server) handleUsageBreakdown(w http.ResponseWriter, r *http.Request) {
	rc, _ := s.requestContext(r)
	from, to, err := parseRange(r, 30*24*time.Hour)
	if err != nil {
		writeError(w, r, err)
		return
	}
	items, err := s.store.UsageBreakdown(r.Context(), rc.Session.Tenant.ID, from, to)
	if err != nil {
		writeError(w, r, apperr.ErrInternal)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": usageBreakdownView(items)})
}

func (s *Server) handleListRequests(w http.ResponseWriter, r *http.Request) {
	rc, _ := s.requestContext(r)
	from, to, err := parseRange(r, 30*24*time.Hour)
	if err != nil {
		writeError(w, r, err)
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	events, next, err := s.store.ListRequestEvents(r.Context(), rc.Session.Tenant.ID, store.RequestFilter{
		From: &from, To: &to, Provider: r.URL.Query().Get("provider"), Model: r.URL.Query().Get("model"),
		ConnectionID: r.URL.Query().Get("connection_id"), AccessKeyID: r.URL.Query().Get("access_key_id"),
		Status: r.URL.Query().Get("status"), Limit: limit, Cursor: r.URL.Query().Get("cursor"),
	})
	if err != nil {
		writeError(w, r, apperr.ErrInternal)
		return
	}
	data := make([]requestDTO, 0, len(events))
	for _, event := range events {
		data = append(data, requestView(event))
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": data, "next_cursor": next})
}

func (s *Server) handleGetRequest(w http.ResponseWriter, r *http.Request) {
	rc, _ := s.requestContext(r)
	event, err := s.store.GetRequestEvent(r.Context(), rc.Session.Tenant.ID, r.PathValue("id"))
	if err != nil {
		writeError(w, r, apperr.ErrNotFound)
		return
	}
	writeJSON(w, http.StatusOK, requestView(*event))
}

func parseRange(r *http.Request, fallback time.Duration) (time.Time, time.Time, error) {
	now := time.Now().UTC()
	to := now
	from := now.Add(-fallback)
	query := r.URL.Query()
	if raw := strings.TrimSpace(query.Get("to")); raw != "" {
		parsed, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return time.Time{}, time.Time{}, apperr.WithParam(400, "invalid_range", "The to timestamp must be RFC3339.", "to")
		}
		to = parsed.UTC()
	}
	if raw := strings.TrimSpace(query.Get("from")); raw != "" {
		parsed, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return time.Time{}, time.Time{}, apperr.WithParam(400, "invalid_range", "The from timestamp must be RFC3339.", "from")
		}
		from = parsed.UTC()
	} else if raw := strings.TrimSpace(query.Get("range")); raw != "" {
		duration, err := parseDayDuration(raw)
		if err != nil {
			return time.Time{}, time.Time{}, apperr.WithParam(400, "invalid_range", "Use 24h, 7d, 30d or 90d.", "range")
		}
		from = to.Add(-duration)
	}
	if !from.Before(to) {
		return time.Time{}, time.Time{}, apperr.WithParam(400, "invalid_range", "The from timestamp must be before to.", "from")
	}
	if to.Sub(from) > 366*24*time.Hour {
		return time.Time{}, time.Time{}, apperr.WithParam(400, "invalid_range", "The range cannot exceed 366 days.", "from")
	}
	return from, to, nil
}

func parseDayDuration(raw string) (time.Duration, error) {
	raw = strings.TrimSpace(raw)
	if strings.HasSuffix(raw, "d") {
		days, err := strconv.Atoi(strings.TrimSuffix(raw, "d"))
		if err != nil || days < 1 || days > 366 {
			return 0, apperr.ErrInvalidRequest
		}
		return time.Duration(days) * 24 * time.Hour, nil
	}
	duration, err := time.ParseDuration(raw)
	if err != nil || duration <= 0 {
		return 0, apperr.ErrInvalidRequest
	}
	return duration, nil
}

func usageSummaryView(summary *store.UsageSummary) map[string]any {
	return map[string]any{
		"requests": summary.Requests, "successes": summary.Successes, "errors": summary.Errors,
		"input_tokens": summary.InputTokens, "output_tokens": summary.OutputTokens,
		"cost": float64(summary.CostMicros) / 1_000_000, "avg_latency_ms": summary.AvgLatencyMS,
		"p95_latency_ms": summary.P95LatencyMS, "active_keys": summary.ActiveKeys,
		"active_connections": summary.ActiveConnections,
	}
}

func trendPointsView(points []store.TrendPoint) []map[string]any {
	data := make([]map[string]any, 0, len(points))
	for _, point := range points {
		data = append(data, map[string]any{
			"label": point.Label, "requests": point.Requests,
			"tokens":      float64(point.InputTokens+point.OutputTokens) / 1_000_000,
			"inputTokens": point.InputTokens, "outputTokens": point.OutputTokens,
			"cost": float64(point.CostMicros) / 1_000_000, "errors": point.Errors,
		})
	}
	return data
}

func usageBreakdownView(items []store.Breakdown) []map[string]any {
	data := make([]map[string]any, 0, len(items))
	for _, item := range items {
		data = append(data, map[string]any{
			"key": item.Key, "label": item.Label, "requests": item.Requests,
			"tokens": item.Tokens, "cost": float64(item.CostMicros) / 1_000_000,
		})
	}
	return data
}

func summarizeEvents(events []store.RequestEvent) map[string]any {
	summary := &store.UsageSummary{}
	keys := map[string]bool{}
	connections := map[string]bool{}
	var latencies []int64
	for _, event := range events {
		summary.Requests++
		if event.StatusCode >= 200 && event.StatusCode < 300 {
			summary.Successes++
		} else {
			summary.Errors++
		}
		summary.InputTokens += event.InputTokens
		summary.OutputTokens += event.OutputTokens
		summary.CostMicros += event.CostMicros
		if event.DurationMS != nil {
			latencies = append(latencies, int64(*event.DurationMS))
		}
		keys[event.AccessKeyID] = true
		connections[event.ConnectionID] = true
	}
	if len(latencies) > 0 {
		sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
		var total int64
		for _, latency := range latencies {
			total += latency
		}
		summary.AvgLatencyMS = total / int64(len(latencies))
		summary.P95LatencyMS = latencies[int(float64(len(latencies)-1)*0.95)]
	}
	summary.ActiveKeys = int64(len(keys))
	summary.ActiveConnections = int64(len(connections))
	return usageSummaryView(summary)
}

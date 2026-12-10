package memory

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/syntropy/model-gateway/internal/store"
)

func (s *Store) ListActiveConnectionsForModel(_ context.Context, tenantID, provider, upstreamModelID string) ([]store.ProviderConnection, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	type candidate struct {
		connection store.ProviderConnection
		exact      bool
	}
	items := make([]candidate, 0)
	for _, connection := range s.connections {
		if !connection.Enabled || connection.Status != store.ConnectionActive || connection.Provider != provider {
			continue
		}
		if tenantID == "" {
			if connection.Scope != store.ConnectionScopePlatform {
				continue
			}
		} else if connection.TenantID != tenantID || connection.Scope != store.ConnectionScopeUser {
			continue
		}
		models := s.connectionModels[connection.ID]
		exact := false
		for modelID := range models {
			if modelID == upstreamModelID {
				exact = true
				break
			}
		}
		if len(models) > 0 && !exact {
			continue
		}
		items = append(items, candidate{connection: cloneConnection(connection), exact: exact})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].exact != items[j].exact {
			return items[i].exact
		}
		if items[i].connection.RoutingPriority != items[j].connection.RoutingPriority {
			return items[i].connection.RoutingPriority > items[j].connection.RoutingPriority
		}
		return items[i].connection.CreatedAt.After(items[j].connection.CreatedAt)
	})
	result := make([]store.ProviderConnection, 0, len(items))
	for _, item := range items {
		result = append(result, item.connection)
	}
	return result, nil
}

func (s *Store) UpdateConnectionRouting(_ context.Context, id string, priority, weight int, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	connection, ok := s.connections[id]
	if !ok || connection.Scope != store.ConnectionScopePlatform || connection.Status == "deleted" {
		return store.ErrNotFound
	}
	connection.RoutingPriority = priority
	connection.RoutingWeight = weight
	connection.UpdatedAt = at
	s.connections[id] = connection
	return nil
}

func (s *Store) CreateFeedback(_ context.Context, item *store.Feedback) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.feedback[item.ID] = *item
	return nil
}

func (s *Store) GetFeedback(_ context.Context, id string) (*store.Feedback, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	original, ok := s.feedback[id]
	if !ok {
		return nil, store.ErrNotFound
	}
	item := original
	if user, ok := s.users[item.UserID]; ok {
		item.UserEmail = user.Email
		item.UserDisplayName = user.DisplayName
	}
	if tenant, ok := s.tenants[item.TenantID]; ok {
		item.TenantName = tenant.Name
	}
	return &item, nil
}

func (s *Store) ListFeedback(_ context.Context, status string, limit int) ([]store.Feedback, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	items := make([]store.Feedback, 0, len(s.feedback))
	for _, original := range s.feedback {
		if status != "" && original.Status != status {
			continue
		}
		item := original
		if user, ok := s.users[item.UserID]; ok {
			item.UserEmail = user.Email
			item.UserDisplayName = user.DisplayName
		}
		if tenant, ok := s.tenants[item.TenantID]; ok {
			item.TenantName = tenant.Name
		}
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].CreatedAt.After(items[j].CreatedAt) })
	if len(items) > limit {
		items = items[:limit]
	}
	return items, nil
}

func (s *Store) UpdateFeedbackDelivery(_ context.Context, id, deliveryStatus string, issueNumber int64, issueURL, deliveryError string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.feedback[id]
	if !ok {
		return store.ErrNotFound
	}
	item.DeliveryStatus = deliveryStatus
	item.ExternalIssueNumber = issueNumber
	item.ExternalIssueURL = issueURL
	item.DeliveryError = deliveryError
	item.UpdatedAt = at
	s.feedback[id] = item
	return nil
}

func (s *Store) UpdateFeedback(_ context.Context, id, status, adminNote string, at time.Time, resolvedAt *time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.feedback[id]
	if !ok {
		return store.ErrNotFound
	}
	item.Status = status
	item.AdminNote = adminNote
	item.UpdatedAt = at
	item.ResolvedAt = resolvedAt
	s.feedback[id] = item
	return nil
}

func (s *Store) AdminUserUsage(_ context.Context, since time.Time) (map[string]store.UserUsageSummary, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	usage := make(map[string]store.UserUsageSummary)
	for _, event := range s.events {
		if event.StartedAt.Before(since) {
			continue
		}
		item := usage[event.UserID]
		item.Requests++
		if event.StatusCode < 200 || event.StatusCode >= 300 {
			item.Errors++
		}
		item.InputTokens += event.InputTokens
		item.OutputTokens += event.OutputTokens
		item.CostMicros += event.CostMicros
		if item.LastRequestAt == nil || event.StartedAt.After(*item.LastRequestAt) {
			startedAt := event.StartedAt
			item.LastRequestAt = &startedAt
		}
		usage[event.UserID] = item
	}
	return usage, nil
}

func (s *Store) ListAdminRequestLogs(_ context.Context, filter store.AdminRequestLogFilter) ([]store.AdminRequestLog, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	limit := filter.Limit
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	query := strings.ToLower(strings.TrimSpace(filter.Query))
	events := make([]store.RequestEvent, 0, len(s.events))
	for _, event := range s.events {
		if filter.From != nil && event.StartedAt.Before(*filter.From) {
			continue
		}
		if filter.To != nil && !event.StartedAt.Before(*filter.To) {
			continue
		}
		if filter.Provider != "" && event.Provider != filter.Provider {
			continue
		}
		if !matchesAdminRequestOutcome(event.StatusCode, filter.Outcome) {
			continue
		}
		events = append(events, event)
	}
	sort.Slice(events, func(i, j int) bool { return events[i].StartedAt.After(events[j].StartedAt) })
	if len(events) > limit {
		events = events[:limit]
	}
	result := make([]store.AdminRequestLog, 0, len(events))
	for _, event := range events {
		item := store.AdminRequestLog{
			RequestID: event.RequestID, TenantID: event.TenantID, UserID: event.UserID,
			AccessKeyName: event.AccessKeyName, ConnectionID: event.ConnectionID, Provider: event.Provider,
			PublicModelID: event.PublicModelID, UpstreamModelID: event.UpstreamModelID,
			StartedAt: event.StartedAt, CompletedAt: event.CompletedAt, StatusCode: event.StatusCode,
			ErrorClass: event.ErrorClass, InputTokens: event.InputTokens, OutputTokens: event.OutputTokens,
			CostMicros: event.CostMicros, FirstTokenMS: event.FirstTokenMS, DurationMS: event.DurationMS,
		}
		if user, ok := s.users[event.UserID]; ok {
			item.UserEmail = user.Email
		}
		if tenant, ok := s.tenants[event.TenantID]; ok {
			item.TenantName = tenant.Name
		}
		if query != "" && !adminRequestMatchesQuery(item, query) {
			continue
		}
		result = append(result, item)
	}
	return result, nil
}

func matchesAdminRequestOutcome(statusCode int, outcome string) bool {
	switch outcome {
	case "", "all":
		return true
	case "success":
		return statusCode >= 200 && statusCode < 300
	case "errors":
		return statusCode < 200 || statusCode >= 300
	case "rate_limited":
		return statusCode == 429
	case "canceled":
		return statusCode == 499
	default:
		return false
	}
}

func adminRequestMatchesQuery(item store.AdminRequestLog, query string) bool {
	haystack := strings.ToLower(strings.Join([]string{
		item.RequestID, item.TenantName, item.UserEmail, item.AccessKeyName, item.ConnectionID,
		item.Provider, item.PublicModelID, item.UpstreamModelID, item.ErrorClass,
	}, " "))
	return strings.Contains(haystack, query)
}

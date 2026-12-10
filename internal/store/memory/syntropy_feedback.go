package memory

import (
	"context"
	"sort"
	"time"

	"github.com/syntropy/model-gateway/internal/store"
)

func (s *Store) CreateSyntropyFeedback(_ context.Context, item *store.SyntropyFeedback) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.syntropyFeedback[item.ReportID]; exists {
		return false, nil
	}
	clone := *item
	clone.Attributes = cloneStringMap(item.Attributes)
	s.syntropyFeedback[item.ReportID] = clone
	return true, nil
}

func (s *Store) ListSyntropyFeedback(_ context.Context, limit int) ([]store.SyntropyFeedback, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	items := make([]store.SyntropyFeedback, 0, len(s.syntropyFeedback))
	for _, original := range s.syntropyFeedback {
		item := original
		item.Attributes = cloneStringMap(original.Attributes)
		if user, ok := s.users[item.UserID]; ok {
			item.UserEmail = user.Email
			item.UserDisplayName = user.DisplayName
		}
		if tenant, ok := s.tenants[item.TenantID]; ok {
			item.TenantName = tenant.Name
		}
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ReceivedAt.After(items[j].ReceivedAt) })
	if len(items) > limit {
		items = items[:limit]
	}
	return items, nil
}

func (s *Store) SyntropyFeedbackStats(_ context.Context, since time.Time) (*store.SyntropyFeedbackStats, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	stats := &store.SyntropyFeedbackStats{}
	for _, item := range s.syntropyFeedback {
		stats.Total++
		if item.Kind == "feedback.test" {
			stats.Tests++
		}
		if !item.ReceivedAt.Before(since) {
			stats.Last24h++
			if item.Severity == "error" || item.Severity == "fatal" {
				stats.Errors24h++
			}
		}
		if stats.LastReceivedAt == nil || item.ReceivedAt.After(*stats.LastReceivedAt) {
			receivedAt := item.ReceivedAt
			stats.LastReceivedAt = &receivedAt
		}
	}
	return stats, nil
}

func cloneStringMap(input map[string]string) map[string]string {
	if len(input) == 0 {
		return nil
	}
	output := make(map[string]string, len(input))
	for key, value := range input {
		output[key] = value
	}
	return output
}

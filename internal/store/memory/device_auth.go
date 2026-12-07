package memory

import (
	"context"
	"encoding/hex"
	"sort"
	"time"

	"github.com/syntropy/model-gateway/internal/store"
)

func cloneDeviceAuthorization(item store.DeviceAuthorization) store.DeviceAuthorization {
	item.CodeHash = append([]byte(nil), item.CodeHash...)
	return item
}

func cloneDesktopGrant(item store.DesktopGrant) store.DesktopGrant {
	item.RefreshTokenHash = append([]byte(nil), item.RefreshTokenHash...)
	return item
}

func (s *Store) ListPlatformConnections(_ context.Context) ([]store.ProviderConnection, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]store.ProviderConnection, 0)
	for _, connection := range s.connections {
		if connection.Scope == store.ConnectionScopePlatform && connection.Status != "deleted" {
			items = append(items, cloneConnection(connection))
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].CreatedAt.After(items[j].CreatedAt) })
	return items, nil
}

func (s *Store) FindActivePlatformConnectionForModel(_ context.Context, provider, upstreamModelID string) (*store.ProviderConnection, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var exact *store.ProviderConnection
	var fallback *store.ProviderConnection
	for id, connection := range s.connections {
		if connection.Scope != store.ConnectionScopePlatform || connection.Provider != provider ||
			!connection.Enabled || connection.Status != store.ConnectionActive {
			continue
		}
		models := s.connectionModels[id]
		if _, ok := models[upstreamModelID]; ok {
			if exact == nil || connection.CreatedAt.After(exact.CreatedAt) {
				copy := cloneConnection(connection)
				exact = &copy
			}
			continue
		}
		if len(models) == 0 && (fallback == nil || connection.CreatedAt.After(fallback.CreatedAt)) {
			copy := cloneConnection(connection)
			fallback = &copy
		}
	}
	if exact != nil {
		return exact, nil
	}
	if fallback != nil {
		return fallback, nil
	}
	return nil, store.ErrNotFound
}

func (s *Store) ListPlatformConnectionModels(_ context.Context) (map[string][]string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := map[string][]string{}
	for connectionID, models := range s.connectionModels {
		connection, ok := s.connections[connectionID]
		if !ok || connection.Scope != store.ConnectionScopePlatform || connection.Status == "deleted" {
			continue
		}
		items := make([]string, 0, len(models))
		for modelID := range models {
			items = append(items, modelID)
		}
		sort.Strings(items)
		result[connectionID] = items
	}
	return result, nil
}

func (s *Store) CreateDeviceAuthorization(_ context.Context, item *store.DeviceAuthorization) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.deviceAuthorizations[item.ID]; exists {
		return store.ErrConflict
	}
	s.deviceAuthorizations[item.ID] = cloneDeviceAuthorization(*item)
	return nil
}

func (s *Store) GetDeviceAuthorization(_ context.Context, id string) (*store.DeviceAuthorization, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	item, ok := s.deviceAuthorizations[id]
	if !ok {
		return nil, store.ErrNotFound
	}
	copy := cloneDeviceAuthorization(item)
	return &copy, nil
}

func (s *Store) ApproveDeviceAuthorization(_ context.Context, id, userID, tenantID string, codeHash []byte,
	codeExpiresAt, at time.Time,
) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.deviceAuthorizations[id]
	if !ok || item.Status != store.DeviceAuthorizationPending || !item.ExpiresAt.After(at) {
		return store.ErrNotFound
	}
	item.Status = store.DeviceAuthorizationApproved
	item.UserID = userID
	item.TenantID = tenantID
	item.CodeHash = append([]byte(nil), codeHash...)
	item.CodeExpiresAt = &codeExpiresAt
	item.ApprovedAt = &at
	item.UpdatedAt = at
	s.deviceAuthorizations[id] = item
	return nil
}

func (s *Store) DenyDeviceAuthorization(_ context.Context, id, status string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.deviceAuthorizations[id]
	if !ok || (item.Status != store.DeviceAuthorizationPending && item.Status != store.DeviceAuthorizationApproved) {
		return store.ErrNotFound
	}
	item.Status = status
	item.UpdatedAt = at
	s.deviceAuthorizations[id] = item
	return nil
}

func (s *Store) ConsumeDeviceAuthorization(_ context.Context, id string, codeHash []byte, at time.Time) (*store.DeviceAuthorization, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.deviceAuthorizations[id]
	if !ok || item.Status != store.DeviceAuthorizationApproved || item.CodeExpiresAt == nil ||
		!item.CodeExpiresAt.After(at) || !secureEqual(item.CodeHash, codeHash) {
		return nil, store.ErrNotFound
	}
	item.Status = store.DeviceAuthorizationConsumed
	item.ConsumedAt = &at
	item.UpdatedAt = at
	s.deviceAuthorizations[id] = item
	copy := cloneDeviceAuthorization(item)
	return &copy, nil
}

func (s *Store) CreateDesktopGrant(_ context.Context, item *store.DesktopGrant) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.desktopGrants[item.ID]; exists {
		return store.ErrConflict
	}
	hash := hex.EncodeToString(item.RefreshTokenHash)
	if _, exists := s.grantByRefresh[hash]; exists {
		return store.ErrConflict
	}
	s.desktopGrants[item.ID] = cloneDesktopGrant(*item)
	s.grantByRefresh[hash] = item.ID
	return nil
}

func (s *Store) GetDesktopGrantByRefreshHash(_ context.Context, hash []byte) (*store.DesktopGrant, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	id, ok := s.grantByRefresh[hex.EncodeToString(hash)]
	if !ok {
		return nil, store.ErrNotFound
	}
	item, ok := s.desktopGrants[id]
	if !ok {
		return nil, store.ErrNotFound
	}
	copy := cloneDesktopGrant(item)
	return &copy, nil
}

func (s *Store) RotateDesktopGrant(_ context.Context, grantID string, oldRefreshHash []byte,
	newAccessKeyID string, newRefreshHash []byte, refreshExpiresAt, at time.Time,
) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.desktopGrants[grantID]
	if !ok || item.RevokedAt != nil || !item.RefreshExpiresAt.After(at) ||
		!secureEqual(item.RefreshTokenHash, oldRefreshHash) {
		return store.ErrNotFound
	}
	newHash := hex.EncodeToString(newRefreshHash)
	if existing, exists := s.grantByRefresh[newHash]; exists && existing != grantID {
		return store.ErrConflict
	}
	oldAccessKeyID := item.AccessKeyID
	delete(s.grantByRefresh, hex.EncodeToString(item.RefreshTokenHash))
	item.AccessKeyID = newAccessKeyID
	item.RefreshTokenHash = append([]byte(nil), newRefreshHash...)
	item.RefreshExpiresAt = refreshExpiresAt
	item.LastUsedAt = &at
	item.UpdatedAt = at
	s.desktopGrants[grantID] = item
	s.grantByRefresh[newHash] = grantID
	if key, exists := s.accessKeys[oldAccessKeyID]; exists {
		key.RevokedAt = &at
		key.UpdatedAt = at
		s.accessKeys[oldAccessKeyID] = key
	}
	return nil
}

func (s *Store) RevokeDesktopGrant(_ context.Context, grantID string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.desktopGrants[grantID]
	if !ok {
		return store.ErrNotFound
	}
	if item.RevokedAt == nil {
		item.RevokedAt = &at
		item.UpdatedAt = at
		s.desktopGrants[grantID] = item
	}
	if key, exists := s.accessKeys[item.AccessKeyID]; exists {
		key.RevokedAt = &at
		key.UpdatedAt = at
		s.accessKeys[item.AccessKeyID] = key
	}
	return nil
}

func (s *Store) ListDesktopGrants(_ context.Context, userID string) ([]store.DesktopGrant, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]store.DesktopGrant, 0)
	for _, item := range s.desktopGrants {
		if item.UserID == userID {
			items = append(items, cloneDesktopGrant(item))
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].CreatedAt.After(items[j].CreatedAt) })
	return items, nil
}

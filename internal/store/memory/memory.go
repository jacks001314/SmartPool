package memory

import (
	"context"
	"encoding/hex"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/syntropy/model-gateway/internal/store"
)

type Store struct {
	mu                   sync.RWMutex
	users                map[string]store.User
	userByEmail          map[string]string
	externalIdentities   map[string]store.ExternalIdentity
	tenants              map[string]store.Tenant
	tenantByUser         map[string]string
	members              map[string]store.TenantMember
	tokens               map[string]store.OneTimeToken
	sessions             map[string]store.Session
	connections          map[string]store.ProviderConnection
	connectionModels     map[string]map[string]time.Time
	accessKeys           map[string]store.AccessKey
	keyByHash            map[string]string
	routes               map[string]store.ModelRoute
	events               map[string]store.RequestEvent
	deviceAuthorizations map[string]store.DeviceAuthorization
	desktopGrants        map[string]store.DesktopGrant
	grantByRefresh       map[string]string
	audits               []store.AuditLog
	feedback             map[string]store.Feedback
	syntropyFeedback     map[string]store.SyntropyFeedback
}

func New() *Store {
	return &Store{
		users:                map[string]store.User{},
		userByEmail:          map[string]string{},
		externalIdentities:   map[string]store.ExternalIdentity{},
		tenants:              map[string]store.Tenant{},
		tenantByUser:         map[string]string{},
		members:              map[string]store.TenantMember{},
		tokens:               map[string]store.OneTimeToken{},
		sessions:             map[string]store.Session{},
		connections:          map[string]store.ProviderConnection{},
		connectionModels:     map[string]map[string]time.Time{},
		accessKeys:           map[string]store.AccessKey{},
		keyByHash:            map[string]string{},
		routes:               map[string]store.ModelRoute{},
		events:               map[string]store.RequestEvent{},
		deviceAuthorizations: map[string]store.DeviceAuthorization{},
		desktopGrants:        map[string]store.DesktopGrant{},
		grantByRefresh:       map[string]string{},
		feedback:             map[string]store.Feedback{},
		syntropyFeedback:     map[string]store.SyntropyFeedback{},
	}
}

func (s *Store) Ping(context.Context) error { return nil }
func (s *Store) Close()                     {}

func (s *Store) CreateUser(_ context.Context, user *store.User, tenant *store.Tenant, member *store.TenantMember) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.userByEmail[user.Email]; exists {
		return store.ErrConflict
	}
	s.users[user.ID] = *user
	s.userByEmail[user.Email] = user.ID
	s.tenants[tenant.ID] = *tenant
	s.tenantByUser[user.ID] = tenant.ID
	s.members[tenant.ID+"|"+user.ID] = *member
	return nil
}

func (s *Store) CreateExternalUser(_ context.Context, identity *store.ExternalIdentity, user *store.User, tenant *store.Tenant, member *store.TenantMember) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if identity == nil || identity.UserID != user.ID {
		return store.ErrConflict
	}
	if _, exists := s.userByEmail[user.Email]; exists {
		return store.ErrConflict
	}
	if _, exists := s.externalIdentities[externalIdentityKey(identity.Provider, identity.Subject)]; exists {
		return store.ErrConflict
	}
	for _, existing := range s.externalIdentities {
		if existing.Provider == identity.Provider && existing.UserID == identity.UserID {
			return store.ErrConflict
		}
	}
	s.users[user.ID] = *user
	s.userByEmail[user.Email] = user.ID
	s.tenants[tenant.ID] = *tenant
	s.tenantByUser[user.ID] = tenant.ID
	s.members[tenant.ID+"|"+user.ID] = *member
	s.externalIdentities[externalIdentityKey(identity.Provider, identity.Subject)] = *identity
	return nil
}

func (s *Store) GetExternalIdentity(_ context.Context, provider, subject string) (*store.ExternalIdentity, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	identity, ok := s.externalIdentities[externalIdentityKey(provider, subject)]
	if !ok {
		return nil, store.ErrNotFound
	}
	return &identity, nil
}

func (s *Store) CreateExternalIdentity(_ context.Context, identity *store.ExternalIdentity) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.externalIdentities[externalIdentityKey(identity.Provider, identity.Subject)]; exists {
		return store.ErrConflict
	}
	for _, existing := range s.externalIdentities {
		if existing.Provider == identity.Provider && existing.UserID == identity.UserID {
			return store.ErrConflict
		}
	}
	s.externalIdentities[externalIdentityKey(identity.Provider, identity.Subject)] = *identity
	return nil
}

func (s *Store) UpdateExternalIdentity(_ context.Context, identity *store.ExternalIdentity) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := externalIdentityKey(identity.Provider, identity.Subject)
	if _, exists := s.externalIdentities[key]; !exists {
		return store.ErrNotFound
	}
	s.externalIdentities[key] = *identity
	return nil
}

func (s *Store) GetUserByEmail(_ context.Context, email string) (*store.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	id, ok := s.userByEmail[email]
	if !ok {
		return nil, store.ErrNotFound
	}
	user := s.users[id]
	return &user, nil
}

func (s *Store) GetUserByID(_ context.Context, id string) (*store.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	user, ok := s.users[id]
	if !ok {
		return nil, store.ErrNotFound
	}
	return &user, nil
}

func (s *Store) GetPersonalTenant(_ context.Context, userID string) (*store.Tenant, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	id, ok := s.tenantByUser[userID]
	if !ok {
		return nil, store.ErrNotFound
	}
	tenant := s.tenants[id]
	return &tenant, nil
}

func (s *Store) UpdateLastLogin(_ context.Context, userID string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	user, ok := s.users[userID]
	if !ok {
		return store.ErrNotFound
	}
	user.LastLoginAt = &at
	user.UpdatedAt = at
	s.users[userID] = user
	return nil
}

func (s *Store) MarkEmailVerified(_ context.Context, userID string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	user, ok := s.users[userID]
	if !ok {
		return store.ErrNotFound
	}
	user.EmailVerifiedAt = &at
	user.Status = store.UserActive
	user.UpdatedAt = at
	s.users[userID] = user
	return nil
}

func (s *Store) UpdateUserProfile(_ context.Context, userID, displayName string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	user, ok := s.users[userID]
	if !ok {
		return store.ErrNotFound
	}
	user.DisplayName = displayName
	user.UpdatedAt = at
	s.users[userID] = user
	return nil
}

func (s *Store) UpdateUserPassword(_ context.Context, userID, passwordHash string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	user, ok := s.users[userID]
	if !ok {
		return store.ErrNotFound
	}
	user.PasswordHash = passwordHash
	user.UpdatedAt = at
	s.users[userID] = user
	return nil
}

func (s *Store) SetUserStatus(_ context.Context, userID, status string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	user, ok := s.users[userID]
	if !ok {
		return store.ErrNotFound
	}
	user.Status = status
	user.UpdatedAt = at
	s.users[userID] = user
	return nil
}

func (s *Store) SetUserPlatformAdmin(_ context.Context, userID string, enabled bool, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	user, ok := s.users[userID]
	if !ok {
		return store.ErrNotFound
	}
	user.IsPlatformAdmin = enabled
	user.UpdatedAt = at
	s.users[userID] = user
	return nil
}

func (s *Store) SetUserExternalAccessKeys(_ context.Context, userID string, enabled bool, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	user, ok := s.users[userID]
	if !ok {
		return store.ErrNotFound
	}
	user.ExternalAccessKeysEnabled = enabled
	user.UpdatedAt = at
	s.users[userID] = user
	return nil
}

func (s *Store) ListUsers(_ context.Context, query string, limit int) ([]store.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	query = strings.ToLower(strings.TrimSpace(query))
	users := make([]store.User, 0, len(s.users))
	for _, user := range s.users {
		if query != "" && !strings.Contains(strings.ToLower(user.Email), query) && !strings.Contains(strings.ToLower(user.DisplayName), query) {
			continue
		}
		user.PasswordHash = ""
		users = append(users, user)
	}
	sort.Slice(users, func(i, j int) bool { return users[i].CreatedAt.After(users[j].CreatedAt) })
	if limit > 0 && len(users) > limit {
		users = users[:limit]
	}
	return users, nil
}

func (s *Store) CreateOneTimeToken(_ context.Context, token *store.OneTimeToken) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for key, existing := range s.tokens {
		if existing.UserID == token.UserID && existing.Purpose == token.Purpose && existing.UsedAt == nil {
			delete(s.tokens, key)
		}
	}
	key := hex.EncodeToString(token.TokenHash)
	s.tokens[key] = *token
	return nil
}

func (s *Store) ConsumeOneTimeToken(_ context.Context, tokenHash []byte, purpose string, now time.Time) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := hex.EncodeToString(tokenHash)
	token, ok := s.tokens[key]
	if !ok || token.Purpose != purpose || token.UsedAt != nil || now.After(token.ExpiresAt) {
		return "", store.ErrNotFound
	}
	token.UsedAt = &now
	s.tokens[key] = token
	return token.UserID, nil
}

func (s *Store) CreateSession(_ context.Context, session *store.Session) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions[session.ID] = cloneSession(*session)
	return nil
}

func (s *Store) GetSession(_ context.Context, tokenHash []byte, now time.Time) (*store.SessionContext, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, session := range s.sessions {
		if !secureEqual(session.TokenHash, tokenHash) || session.RevokedAt != nil || now.After(session.ExpiresAt) {
			continue
		}
		user, ok := s.users[session.UserID]
		if !ok {
			return nil, store.ErrNotFound
		}
		tenantID, ok := s.tenantByUser[session.UserID]
		if !ok {
			return nil, store.ErrNotFound
		}
		user.PasswordHash = ""
		return &store.SessionContext{Session: cloneSession(session), User: user, Tenant: s.tenants[tenantID]}, nil
	}
	return nil, store.ErrNotFound
}

func (s *Store) TouchSession(_ context.Context, sessionID string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	session, ok := s.sessions[sessionID]
	if !ok {
		return store.ErrNotFound
	}
	session.LastSeenAt = at
	s.sessions[sessionID] = session
	return nil
}

func (s *Store) RevokeSession(_ context.Context, sessionID string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	session, ok := s.sessions[sessionID]
	if !ok {
		return nil
	}
	session.RevokedAt = &at
	s.sessions[sessionID] = session
	return nil
}

func (s *Store) RevokeOtherSessions(_ context.Context, userID, keepSessionID string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, session := range s.sessions {
		if session.UserID == userID && id != keepSessionID && session.RevokedAt == nil {
			session.RevokedAt = &at
			s.sessions[id] = session
		}
	}
	return nil
}

func (s *Store) ListSessions(_ context.Context, userID string) ([]store.Session, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var sessions []store.Session
	for _, session := range s.sessions {
		if session.UserID == userID && session.RevokedAt == nil {
			sessions = append(sessions, cloneSession(session))
		}
	}
	sort.Slice(sessions, func(i, j int) bool { return sessions[i].CreatedAt.After(sessions[j].CreatedAt) })
	return sessions, nil
}

func (s *Store) ListConnections(_ context.Context, tenantID string) ([]store.ProviderConnection, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var connections []store.ProviderConnection
	for _, connection := range s.connections {
		if connection.TenantID == tenantID && connection.Scope == store.ConnectionScopeUser && connection.Status != "deleted" {
			connections = append(connections, cloneConnection(connection))
		}
	}
	sort.Slice(connections, func(i, j int) bool { return connections[i].CreatedAt.After(connections[j].CreatedAt) })
	return connections, nil
}

func (s *Store) GetConnection(_ context.Context, tenantID, id string) (*store.ProviderConnection, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	connection, ok := s.connections[id]
	if !ok || connection.TenantID != tenantID || connection.Status == "deleted" {
		return nil, store.ErrNotFound
	}
	copy := cloneConnection(connection)
	return &copy, nil
}

func (s *Store) CreateConnection(_ context.Context, connection *store.ProviderConnection) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	copy := cloneConnection(*connection)
	if copy.Scope == "" {
		copy.Scope = store.ConnectionScopeUser
	}
	s.connections[copy.ID] = copy
	return nil
}

func (s *Store) UpdateConnection(_ context.Context, tenantID, id string, update store.ConnectionUpdate, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	connection, ok := s.connections[id]
	if !ok || connection.TenantID != tenantID || connection.Status == "deleted" {
		return store.ErrNotFound
	}
	connection.Label = update.Label
	connection.BaseURL = update.BaseURL
	connection.Enabled = update.Enabled
	connection.UpdatedAt = at
	s.connections[id] = connection
	return nil
}

func (s *Store) SetConnectionStatus(_ context.Context, tenantID, id, status string, enabled bool, verifiedAt *time.Time, errorClass string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	connection, ok := s.connections[id]
	if !ok || connection.TenantID != tenantID || connection.Status == "deleted" {
		return store.ErrNotFound
	}
	connection.Status = status
	connection.Enabled = enabled
	connection.LastVerifiedAt = verifiedAt
	connection.LastErrorClass = errorClass
	connection.UpdatedAt = at
	s.connections[id] = connection
	return nil
}

func (s *Store) RotateConnectionSecret(_ context.Context, tenantID, id string, ciphertext, nonce []byte, version int, prefix, last4 string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	connection, ok := s.connections[id]
	if !ok || connection.TenantID != tenantID || connection.Status == "deleted" {
		return store.ErrNotFound
	}
	connection.EncryptedSecret = append([]byte(nil), ciphertext...)
	connection.SecretNonce = append([]byte(nil), nonce...)
	connection.EncryptionKeyVersion = version
	connection.SecretPrefix = prefix
	connection.SecretLast4 = last4
	connection.Status = store.ConnectionActive
	connection.Enabled = true
	connection.LastVerifiedAt = &at
	connection.LastErrorClass = ""
	connection.UpdatedAt = at
	s.connections[id] = connection
	return nil
}

func (s *Store) DeleteConnection(_ context.Context, tenantID, id string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	connection, ok := s.connections[id]
	if !ok || connection.TenantID != tenantID || connection.Status == "deleted" {
		return store.ErrNotFound
	}
	connection.Enabled = false
	connection.Status = "deleted"
	connection.EncryptedSecret = nil
	connection.SecretNonce = nil
	connection.UpdatedAt = at
	s.connections[id] = connection
	delete(s.connectionModels, id)
	return nil
}

func (s *Store) FindActiveConnectionForModel(_ context.Context, tenantID, provider, upstreamModelID string) (*store.ProviderConnection, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var exact *store.ProviderConnection
	var fallback *store.ProviderConnection
	for id, connection := range s.connections {
		if connection.TenantID != tenantID || connection.Scope != store.ConnectionScopeUser || connection.Provider != provider || !connection.Enabled || connection.Status != store.ConnectionActive {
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

func (s *Store) ReplaceConnectionModels(_ context.Context, connectionID string, models []string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	replaced := make(map[string]time.Time, len(models))
	for _, modelID := range models {
		replaced[modelID] = at
	}
	s.connectionModels[connectionID] = replaced
	return nil
}

func (s *Store) ListConnectionModels(_ context.Context, tenantID string) (map[string][]string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := map[string][]string{}
	for connectionID, models := range s.connectionModels {
		connection, ok := s.connections[connectionID]
		if !ok || connection.TenantID != tenantID || connection.Scope != store.ConnectionScopeUser || connection.Status == "deleted" {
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

func (s *Store) ListAccessKeys(_ context.Context, tenantID string, monthStart time.Time) ([]store.AccessKey, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var keys []store.AccessKey
	for _, key := range s.accessKeys {
		if key.TenantID == tenantID && key.CredentialSource == store.CredentialSourceOwned {
			copy := cloneAccessKey(key)
			populateUsage(&copy, s.events, monthStart)
			keys = append(keys, copy)
		}
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i].CreatedAt.After(keys[j].CreatedAt) })
	return keys, nil
}

func (s *Store) GetAccessKey(_ context.Context, tenantID, id string, monthStart time.Time) (*store.AccessKey, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	key, ok := s.accessKeys[id]
	if !ok || key.TenantID != tenantID || key.CredentialSource != store.CredentialSourceOwned {
		return nil, store.ErrNotFound
	}
	copy := cloneAccessKey(key)
	populateUsage(&copy, s.events, monthStart)
	return &copy, nil
}

func (s *Store) CreateAccessKey(_ context.Context, key *store.AccessKey) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if key.CredentialSource == "" {
		key.CredentialSource = store.CredentialSourceOwned
	}
	hash := hex.EncodeToString(key.KeyHash)
	if _, exists := s.keyByHash[hash]; exists {
		return store.ErrConflict
	}
	s.accessKeys[key.ID] = cloneAccessKey(*key)
	s.keyByHash[hash] = key.ID
	return nil
}

func (s *Store) UpdateAccessKey(_ context.Context, tenantID, id string, update store.AccessKeyUpdate, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key, ok := s.accessKeys[id]
	if !ok || key.TenantID != tenantID || key.RevokedAt != nil {
		return store.ErrNotFound
	}
	key.Name = update.Name
	key.AllowedModels = append([]string(nil), update.AllowedModels...)
	key.MonthlyBudgetMicros = update.MonthlyBudgetMicros
	key.RPMLimit = update.RPMLimit
	key.ConcurrencyLimit = update.ConcurrencyLimit
	key.ExpiresAt = update.ExpiresAt
	key.UpdatedAt = at
	s.accessKeys[id] = key
	return nil
}

func (s *Store) RevokeAccessKey(_ context.Context, tenantID, id string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key, ok := s.accessKeys[id]
	if !ok || key.TenantID != tenantID {
		return store.ErrNotFound
	}
	key.RevokedAt = &at
	key.UpdatedAt = at
	s.accessKeys[id] = key
	return nil
}

func (s *Store) DeleteAccessKey(_ context.Context, tenantID, id string, _ time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key, ok := s.accessKeys[id]
	if !ok || key.TenantID != tenantID {
		return store.ErrNotFound
	}
	delete(s.keyByHash, hex.EncodeToString(key.KeyHash))
	delete(s.accessKeys, id)
	return nil
}

func (s *Store) FindAccessKeyByHash(_ context.Context, hash []byte) (*store.AccessKeyAuth, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	id, ok := s.keyByHash[hex.EncodeToString(hash)]
	if !ok {
		return nil, store.ErrNotFound
	}
	key := s.accessKeys[id]
	if key.RevokedAt != nil {
		return nil, store.ErrRevoked
	}
	user, ok := s.users[key.UserID]
	if !ok {
		return nil, store.ErrNotFound
	}
	tenant := s.tenants[key.TenantID]
	return &store.AccessKeyAuth{Key: cloneAccessKey(key), UserStatus: user.Status, ExternalAccessKeysEnabled: user.ExternalAccessKeysEnabled, TenantStatus: tenant.Status, UserEmail: user.Email}, nil
}

func (s *Store) TouchAccessKey(_ context.Context, id string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key, ok := s.accessKeys[id]
	if !ok {
		return store.ErrNotFound
	}
	key.LastUsedAt = &at
	s.accessKeys[id] = key
	return nil
}

func (s *Store) SeedModelRoutes(routes ...store.ModelRoute) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, route := range routes {
		if route.CreatedAt.IsZero() {
			route.CreatedAt = time.Now().UTC()
		}
		if route.UpdatedAt.IsZero() {
			route.UpdatedAt = route.CreatedAt
		}
		route.Capabilities = append([]string(nil), route.Capabilities...)
		s.routes[route.PublicModelID] = route
	}
}

func (s *Store) ListModelRoutes(_ context.Context, includeDisabled bool) ([]store.ModelRoute, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var routes []store.ModelRoute
	for _, route := range s.routes {
		if includeDisabled || route.Enabled {
			route.Capabilities = append([]string(nil), route.Capabilities...)
			routes = append(routes, route)
		}
	}
	sort.Slice(routes, func(i, j int) bool { return routes[i].PublicModelID < routes[j].PublicModelID })
	return routes, nil
}

func (s *Store) GetModelRoute(_ context.Context, id string) (*store.ModelRoute, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	route, ok := s.routes[id]
	if !ok {
		return nil, store.ErrNotFound
	}
	route.Capabilities = append([]string(nil), route.Capabilities...)
	return &route, nil
}

func (s *Store) UpsertModelRoute(_ context.Context, route *store.ModelRoute, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	copy := *route
	copy.Capabilities = append([]string(nil), route.Capabilities...)
	if copy.CreatedAt.IsZero() {
		copy.CreatedAt = at
	}
	copy.UpdatedAt = at
	s.routes[copy.PublicModelID] = copy
	return nil
}

func (s *Store) SetModelEnabled(_ context.Context, id string, enabled bool, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	route, ok := s.routes[id]
	if !ok {
		return store.ErrNotFound
	}
	route.Enabled = enabled
	route.UpdatedAt = at
	s.routes[id] = route
	return nil
}

func (s *Store) CreateRequestEvent(_ context.Context, event *store.RequestEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.events[event.RequestID]; exists {
		return store.ErrConflict
	}
	s.events[event.RequestID] = *event
	return nil
}

func (s *Store) FinishRequestEvent(_ context.Context, event *store.RequestEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.events[event.RequestID]; !exists {
		return store.ErrNotFound
	}
	s.events[event.RequestID] = *event
	return nil
}

func (s *Store) GetRequestEvent(_ context.Context, tenantID, requestID string) (*store.RequestEvent, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	event, ok := s.events[requestID]
	if !ok || event.TenantID != tenantID {
		return nil, store.ErrNotFound
	}
	return &event, nil
}

func (s *Store) ListRequestEvents(_ context.Context, tenantID string, filter store.RequestFilter) ([]store.RequestEvent, string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var events []store.RequestEvent
	for _, event := range s.events {
		if event.TenantID != tenantID || !matchesFilter(event, filter) {
			continue
		}
		events = append(events, event)
	}
	sort.Slice(events, func(i, j int) bool {
		if events[i].StartedAt.Equal(events[j].StartedAt) {
			return events[i].RequestID > events[j].RequestID
		}
		return events[i].StartedAt.After(events[j].StartedAt)
	})
	if filter.Cursor != "" {
		for i, event := range events {
			if event.RequestID == filter.Cursor {
				events = events[i+1:]
				break
			}
		}
	}
	limit := filter.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	next := ""
	if len(events) > limit {
		next = events[limit-1].RequestID
		events = events[:limit]
	}
	return events, next, nil
}

func (s *Store) ConnectionMetrics(_ context.Context, tenantID string, since time.Time) ([]store.ConnectionMetrics, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	byConnection := map[string]*store.ConnectionMetrics{}
	latencies := map[string][]int64{}
	for _, event := range s.events {
		if event.TenantID != tenantID || event.ConnectionID == "" || event.StartedAt.Before(since) {
			continue
		}
		item := byConnection[event.ConnectionID]
		if item == nil {
			item = &store.ConnectionMetrics{ConnectionID: event.ConnectionID}
			byConnection[event.ConnectionID] = item
		}
		item.Requests++
		if event.StatusCode < 200 || event.StatusCode >= 300 {
			item.Errors++
		}
		if event.DurationMS != nil {
			latencies[event.ConnectionID] = append(latencies[event.ConnectionID], int64(*event.DurationMS))
		}
		started := event.StartedAt
		if item.LastRequestedAt == nil || started.After(*item.LastRequestedAt) {
			item.LastRequestedAt = &started
		}
	}
	result := make([]store.ConnectionMetrics, 0, len(byConnection))
	for connectionID, item := range byConnection {
		values := latencies[connectionID]
		if len(values) > 0 {
			sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
			item.LatencyP95 = values[int(float64(len(values)-1)*0.95)]
		}
		result = append(result, *item)
	}
	return result, nil
}

func (s *Store) UsageSummary(_ context.Context, tenantID string, from, to time.Time) (*store.UsageSummary, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	summary := &store.UsageSummary{}
	var latencies []int64
	activeKeys := map[string]bool{}
	activeConnections := map[string]bool{}
	for _, event := range s.events {
		if event.TenantID != tenantID || !inRange(event.StartedAt, from, to) {
			continue
		}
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
		activeKeys[event.AccessKeyID] = true
		activeConnections[event.ConnectionID] = true
	}
	if len(latencies) > 0 {
		sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
		var sum int64
		for _, item := range latencies {
			sum += item
		}
		summary.AvgLatencyMS = sum / int64(len(latencies))
		index := int(float64(len(latencies)-1) * 0.95)
		summary.P95LatencyMS = latencies[index]
	}
	summary.ActiveKeys = int64(len(activeKeys))
	summary.ActiveConnections = int64(len(activeConnections))
	return summary, nil
}

func (s *Store) UsageTimeseries(_ context.Context, tenantID string, from, to time.Time) ([]store.TrendPoint, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	points := map[string]*store.TrendPoint{}
	for _, event := range s.events {
		if event.TenantID != tenantID || !inRange(event.StartedAt, from, to) {
			continue
		}
		day := event.StartedAt.UTC().Format("2006-01-02")
		point := points[day]
		if point == nil {
			point = &store.TrendPoint{Label: event.StartedAt.UTC().Format("01/02")}
			points[day] = point
		}
		point.Requests++
		point.InputTokens += event.InputTokens
		point.OutputTokens += event.OutputTokens
		point.CostMicros += event.CostMicros
		if event.StatusCode < 200 || event.StatusCode >= 300 {
			point.Errors++
		}
	}
	dates := make([]string, 0, len(points))
	for day := range points {
		dates = append(dates, day)
	}
	sort.Strings(dates)
	result := make([]store.TrendPoint, 0, len(dates))
	for _, day := range dates {
		result = append(result, *points[day])
	}
	return result, nil
}

func (s *Store) UsageBreakdown(_ context.Context, tenantID string, from, to time.Time) ([]store.Breakdown, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	models := map[string]*store.Breakdown{}
	for _, event := range s.events {
		if event.TenantID != tenantID || !inRange(event.StartedAt, from, to) {
			continue
		}
		item := models[event.PublicModelID]
		if item == nil {
			item = &store.Breakdown{Key: event.PublicModelID, Label: event.PublicModelID}
			models[event.PublicModelID] = item
		}
		item.Requests++
		item.Tokens += event.InputTokens + event.OutputTokens
		item.CostMicros += event.CostMicros
	}
	result := make([]store.Breakdown, 0, len(models))
	for _, item := range models {
		result = append(result, *item)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Requests > result[j].Requests })
	return result, nil
}

func (s *Store) AdminUsageOverview(_ context.Context, from, to time.Time, userLimit int) (*store.AdminUsageOverview, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if userLimit <= 0 {
		userLimit = 20
	}
	if userLimit > 100 {
		userLimit = 100
	}
	summary := &store.UsageSummary{}
	var latencies []int64
	activeKeys := map[string]bool{}
	activeConnections := map[string]bool{}
	points := map[string]*store.TrendPoint{}
	models := map[string]*store.Breakdown{}
	providers := map[string]*store.Breakdown{}
	users := map[string]*store.AdminUsageUser{}
	for _, event := range s.events {
		if !inRange(event.StartedAt, from, to) {
			continue
		}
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
		activeKeys[event.AccessKeyID] = true
		activeConnections[event.ConnectionID] = true

		day := event.StartedAt.UTC().Format("2006-01-02")
		point := points[day]
		if point == nil {
			point = &store.TrendPoint{Label: event.StartedAt.UTC().Format("01/02")}
			points[day] = point
		}
		point.Requests++
		point.InputTokens += event.InputTokens
		point.OutputTokens += event.OutputTokens
		point.CostMicros += event.CostMicros
		if event.StatusCode < 200 || event.StatusCode >= 300 {
			point.Errors++
		}

		model := models[event.PublicModelID]
		if model == nil {
			model = &store.Breakdown{Key: event.PublicModelID, Label: event.PublicModelID}
			models[event.PublicModelID] = model
		}
		model.Requests++
		model.Tokens += event.InputTokens + event.OutputTokens
		model.CostMicros += event.CostMicros

		provider := providers[event.Provider]
		if provider == nil {
			provider = &store.Breakdown{Key: event.Provider, Label: event.Provider}
			providers[event.Provider] = provider
		}
		provider.Requests++
		provider.Tokens += event.InputTokens + event.OutputTokens
		provider.CostMicros += event.CostMicros

		user := users[event.UserID]
		if user == nil {
			user = &store.AdminUsageUser{
				UserID: event.UserID, TenantID: event.TenantID,
				UserEmail:       s.users[event.UserID].Email,
				UserDisplayName: s.users[event.UserID].DisplayName,
				TenantName:      s.tenants[event.TenantID].Name,
			}
			users[event.UserID] = user
		}
		user.Requests++
		if event.StatusCode < 200 || event.StatusCode >= 300 {
			user.Errors++
		}
		user.InputTokens += event.InputTokens
		user.OutputTokens += event.OutputTokens
		user.CostMicros += event.CostMicros
		if user.LastRequestAt == nil || event.StartedAt.After(*user.LastRequestAt) {
			startedAt := event.StartedAt
			user.LastRequestAt = &startedAt
		}
	}
	if len(latencies) > 0 {
		sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
		var total int64
		for _, value := range latencies {
			total += value
		}
		summary.AvgLatencyMS = total / int64(len(latencies))
		summary.P95LatencyMS = latencies[int(float64(len(latencies)-1)*0.95)]
	}
	summary.ActiveKeys = int64(len(activeKeys))
	summary.ActiveConnections = int64(len(activeConnections))

	dates := make([]string, 0, len(points))
	for day := range points {
		dates = append(dates, day)
	}
	sort.Strings(dates)
	timeseries := make([]store.TrendPoint, 0, len(dates))
	for _, day := range dates {
		timeseries = append(timeseries, *points[day])
	}

	modelItems := make([]store.Breakdown, 0, len(models))
	for _, item := range models {
		modelItems = append(modelItems, *item)
	}
	sort.Slice(modelItems, func(i, j int) bool {
		if modelItems[i].Requests == modelItems[j].Requests {
			return modelItems[i].Key < modelItems[j].Key
		}
		return modelItems[i].Requests > modelItems[j].Requests
	})
	providerItems := make([]store.Breakdown, 0, len(providers))
	for _, item := range providers {
		providerItems = append(providerItems, *item)
	}
	sort.Slice(providerItems, func(i, j int) bool {
		if providerItems[i].Requests == providerItems[j].Requests {
			return providerItems[i].Key < providerItems[j].Key
		}
		return providerItems[i].Requests > providerItems[j].Requests
	})
	userItems := make([]store.AdminUsageUser, 0, len(users))
	for _, item := range users {
		userItems = append(userItems, *item)
	}
	sort.Slice(userItems, func(i, j int) bool {
		if userItems[i].CostMicros != userItems[j].CostMicros {
			return userItems[i].CostMicros > userItems[j].CostMicros
		}
		if userItems[i].Requests != userItems[j].Requests {
			return userItems[i].Requests > userItems[j].Requests
		}
		return userItems[i].UserID < userItems[j].UserID
	})
	if len(userItems) > userLimit {
		userItems = userItems[:userLimit]
	}
	return &store.AdminUsageOverview{
		Summary: summary, Timeseries: timeseries, Models: modelItems, Providers: providerItems, Users: userItems,
	}, nil
}

func (s *Store) CreateAuditLog(_ context.Context, log *store.AuditLog) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.audits = append(s.audits, *log)
	return nil
}

func (s *Store) ListAuditLogs(_ context.Context, limit int) ([]store.AuditLog, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	result := make([]store.AuditLog, 0, limit)
	for i := len(s.audits) - 1; i >= 0 && len(result) < limit; i-- {
		result = append(result, s.audits[i])
	}
	return result, nil
}

func (s *Store) AdminStats(_ context.Context, since time.Time) (*store.AdminStats, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	stats := &store.AdminStats{Users: int64(len(s.users))}
	for _, user := range s.users {
		if user.Status == store.UserActive {
			stats.ActiveUsers++
		}
	}
	for _, connection := range s.connections {
		if connection.Status != "deleted" {
			stats.Connections++
		}
		if connection.Enabled && connection.Status == store.ConnectionActive {
			stats.ActiveConnections++
		}
	}
	var latencyTotal int64
	var latencyCount int64
	for _, event := range s.events {
		if event.StartedAt.Before(since) {
			continue
		}
		stats.Requests24h++
		if event.StatusCode >= 200 && event.StatusCode < 300 {
			stats.Successes24h++
		} else {
			stats.Errors24h++
		}
		stats.InputTokens24h += event.InputTokens
		stats.OutputTokens24h += event.OutputTokens
		stats.CostMicros24h += event.CostMicros
		if event.DurationMS != nil {
			latencyTotal += int64(*event.DurationMS)
			latencyCount++
		}
	}
	if latencyCount > 0 {
		stats.AvgLatencyMS24h = latencyTotal / latencyCount
	}
	for _, item := range s.feedback {
		stats.FeedbackTotal++
		switch item.Status {
		case store.FeedbackStatusOpen:
			stats.OpenFeedback++
		case store.FeedbackStatusInProgress:
			stats.InProgressFeedback++
		case store.FeedbackStatusResolved:
			stats.ResolvedFeedback++
		}
	}
	return stats, nil
}

func externalIdentityKey(provider, subject string) string {
	return provider + "|" + subject
}

func cloneSession(session store.Session) store.Session {
	session.TokenHash = append([]byte(nil), session.TokenHash...)
	session.IPHash = append([]byte(nil), session.IPHash...)
	return session
}

func cloneConnection(connection store.ProviderConnection) store.ProviderConnection {
	connection.EncryptedSecret = append([]byte(nil), connection.EncryptedSecret...)
	connection.SecretNonce = append([]byte(nil), connection.SecretNonce...)
	return connection
}

func cloneAccessKey(key store.AccessKey) store.AccessKey {
	key.KeyHash = append([]byte(nil), key.KeyHash...)
	key.AllowedModels = append([]string(nil), key.AllowedModels...)
	if key.CredentialSource == "" {
		key.CredentialSource = store.CredentialSourceOwned
	}
	return key
}

func secureEqual(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	var diff byte
	for i := range a {
		diff |= a[i] ^ b[i]
	}
	return diff == 0
}

func populateUsage(key *store.AccessKey, events map[string]store.RequestEvent, monthStart time.Time) {
	for _, event := range events {
		if event.AccessKeyID != key.ID || event.StartedAt.Before(monthStart) {
			continue
		}
		key.RequestsThisMonth++
		key.UsedMicros += event.CostMicros
	}
}

func matchesFilter(event store.RequestEvent, filter store.RequestFilter) bool {
	if filter.From != nil && event.StartedAt.Before(*filter.From) {
		return false
	}
	if filter.To != nil && !event.StartedAt.Before(*filter.To) {
		return false
	}
	if filter.Provider != "" && event.Provider != filter.Provider {
		return false
	}
	if filter.Model != "" && event.PublicModelID != filter.Model {
		return false
	}
	if filter.ConnectionID != "" && event.ConnectionID != filter.ConnectionID {
		return false
	}
	if filter.AccessKeyID != "" && event.AccessKeyID != filter.AccessKeyID {
		return false
	}
	if filter.Status == "success" && (event.StatusCode < 200 || event.StatusCode >= 300) {
		return false
	}
	if filter.Status == "error" && event.StatusCode >= 200 && event.StatusCode < 300 {
		return false
	}
	return true
}

func inRange(at, from, to time.Time) bool {
	return !at.Before(from) && at.Before(to)
}

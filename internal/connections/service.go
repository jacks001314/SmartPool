package connections

import (
	"context"
	"errors"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/syntropy/model-gateway/internal/apperr"
	"github.com/syntropy/model-gateway/internal/chatgpt"
	"github.com/syntropy/model-gateway/internal/credentials"
	"github.com/syntropy/model-gateway/internal/ids"
	"github.com/syntropy/model-gateway/internal/policy"
	"github.com/syntropy/model-gateway/internal/providerengine"
	"github.com/syntropy/model-gateway/internal/secure"
	"github.com/syntropy/model-gateway/internal/store"
)

type Service struct {
	store         store.Store
	credentials   *credentials.Service
	engine        providerengine.Engine
	chatgptEngine providerengine.Engine
	chatgptOAuth  chatgpt.OAuthConfig
	baseURLs      map[string]string
	urlPolicy     policy.URLPolicy
	now           func() time.Time
}

type Option func(*Service)

func WithChatGPTEngine(engine providerengine.Engine) Option {
	return func(service *Service) {
		if engine != nil {
			service.chatgptEngine = engine
		}
	}
}

func WithChatGPTOAuth(config chatgpt.OAuthConfig) Option {
	return func(service *Service) {
		service.chatgptOAuth = config
	}
}

type CreateInput struct {
	Provider string
	Label    string
	APIKey   string
	BaseURL  string
	Scope    string
	Priority int
	Weight   int
	// ChatGPT credentials are supplied by the OAuth flow instead of APIKey.
	ChatGPTCredentials string
}

type UpdateInput struct {
	Label   string
	BaseURL string
	Enabled bool
}

var providerIDPattern = regexp.MustCompile(`^[a-z][a-z0-9._-]{0,47}$`)

func New(st store.Store, creds *credentials.Service, engine providerengine.Engine, allowPrivate bool, options ...Option) (*Service, error) {
	service := &Service{
		store:         st,
		credentials:   creds,
		engine:        engine,
		chatgptEngine: chatgpt.NewEngine(chatgpt.DefaultBaseURL, 10*time.Minute),
		chatgptOAuth:  chatgpt.DefaultOAuthConfig(),
		baseURLs:      map[string]string{},
		urlPolicy:     policy.URLPolicy{AllowPrivate: allowPrivate},
		now:           func() time.Time { return time.Now().UTC() },
	}
	for _, option := range options {
		option(service)
	}
	if provider, ok := engine.(providerengine.BaseURLProvider); ok {
		for _, name := range []string{"openai", "deepseek"} {
			baseURL, err := provider.BaseURL(name)
			if err != nil {
				return nil, err
			}
			service.baseURLs[name] = strings.TrimRight(baseURL, "/")
		}
	}
	return service, nil
}

func (s *Service) Create(ctx context.Context, tenantID, userID string, input CreateInput) (*store.ProviderConnection, error) {
	scope := strings.TrimSpace(input.Scope)
	if scope == "" {
		scope = store.ConnectionScopeUser
	}
	if scope != store.ConnectionScopeUser && scope != store.ConnectionScopePlatform {
		return nil, apperr.WithParam(400, "invalid_scope", "Invalid provider connection scope.", "scope")
	}
	provider, err := normalizeProviderID(input.Provider)
	if err != nil {
		return nil, apperr.WithParam(400, "invalid_provider", "Provider ID must start with a lowercase letter and contain only lowercase letters, numbers, dots, underscores or hyphens.", "provider")
	}
	label, err := normalizeLabel(input.Label)
	if err != nil {
		return nil, apperr.WithParam(400, "invalid_label", "Connection name must be between 1 and 100 characters.", "label")
	}
	baseURL, err := s.allowedBaseURL(provider, input.BaseURL)
	if err != nil {
		return nil, apperr.WithParam(400, "base_url_not_allowed", baseURLValidationMessage(err), "base_url")
	}
	authKind, secret, err := resolveCreateCredential(input)
	if err != nil {
		return nil, err
	}
	if authKind == chatgpt.AuthKind && !s.urlPolicy.AllowPrivate && baseURL != chatgpt.DefaultBaseURL {
		return nil, apperr.WithParam(400, "base_url_not_allowed", "ChatGPT account connections must use the official ChatGPT backend URL.", "base_url")
	}
	if input.Priority < 0 || input.Priority > 1000 {
		return nil, apperr.WithParam(400, "invalid_priority", "Routing priority must be between 0 and 1000.", "priority")
	}
	weight := input.Weight
	if weight == 0 {
		weight = 1
	}
	if weight < 1 || weight > 100 {
		return nil, apperr.WithParam(400, "invalid_weight", "Routing weight must be between 1 and 100.", "weight")
	}
	connectionID := ids.New("con_")
	models, err := s.engineFor(authKind).Models(ctx, providerengine.Credential{
		TenantID:     tenantID,
		ConnectionID: connectionID,
		AuthKind:     authKind,
		Provider:     provider,
		BaseURL:      baseURL,
		APIKey:       secret,
	})
	if err != nil {
		return nil, validationError(err)
	}
	models = normalizeModelIDs(provider, models)
	if len(models) == 0 {
		return nil, apperr.New(502, "provider_unavailable", "The provider returned an empty model list.")
	}
	ciphertext, nonce, version, err := s.credentials.Encrypt(tenantID, connectionID, provider, secret)
	if err != nil {
		return nil, apperr.ErrInternal
	}
	now := s.now()
	secretPrefix := credentials.MaskPrefix(secret)
	secretLast4 := secure.SecretLast4(strings.TrimSpace(secret))
	if authKind == chatgpt.AuthKind {
		parsed, _ := chatgpt.ParseCredentials(secret)
		secretPrefix = credentialPrefix(parsed)
		secretLast4 = credentialLast4(parsed)
	}
	connection := &store.ProviderConnection{
		ID:                   connectionID,
		TenantID:             tenantID,
		UserID:               userID,
		Scope:                scope,
		Provider:             provider,
		Label:                label,
		AuthKind:             authKind,
		BaseURL:              baseURL,
		EncryptedSecret:      ciphertext,
		SecretNonce:          nonce,
		EncryptionKeyVersion: version,
		SecretPrefix:         secretPrefix,
		SecretLast4:          secretLast4,
		Status:               store.ConnectionActive,
		Enabled:              true,
		RoutingPriority:      input.Priority,
		RoutingWeight:        weight,
		LastVerifiedAt:       &now,
		CreatedAt:            now,
		UpdatedAt:            now,
	}
	if err := s.store.CreateConnection(ctx, connection); err != nil {
		if errors.Is(err, store.ErrConflict) {
			return nil, apperr.New(409, "connection_conflict", "The model connection could not be created.")
		}
		return nil, apperr.ErrInternal
	}
	if err := s.store.ReplaceConnectionModels(ctx, connection.ID, models, now); err != nil {
		_ = s.store.DeleteConnection(ctx, tenantID, connection.ID, now)
		return nil, apperr.ErrInternal
	}
	s.audit(ctx, userID, "connection.created", connection.ID, "Provider connection created.")
	return safeConnection(connection), nil
}

func (s *Service) List(ctx context.Context, tenantID string) ([]store.ProviderConnection, error) {
	items, err := s.store.ListConnections(ctx, tenantID)
	if err != nil {
		return nil, apperr.ErrInternal
	}
	for index := range items {
		items[index] = *safeConnection(&items[index])
	}
	return items, nil
}

func (s *Service) ListPlatform(ctx context.Context) ([]store.ProviderConnection, error) {
	items, err := s.store.ListPlatformConnections(ctx)
	if err != nil {
		return nil, apperr.ErrInternal
	}
	for index := range items {
		items[index] = *safeConnection(&items[index])
	}
	return items, nil
}

func (s *Service) UpdateRouting(ctx context.Context, tenantID, userID, id string, priority, weight int) (*store.ProviderConnection, error) {
	connection, err := s.GetPlatform(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	if priority < 0 || priority > 1000 {
		return nil, apperr.WithParam(400, "invalid_priority", "Routing priority must be between 0 and 1000.", "priority")
	}
	if weight < 1 || weight > 100 {
		return nil, apperr.WithParam(400, "invalid_weight", "Routing weight must be between 1 and 100.", "weight")
	}
	if err := s.store.UpdateConnectionRouting(ctx, connection.ID, priority, weight, s.now()); err != nil {
		return nil, apperr.ErrInternal
	}
	s.audit(ctx, userID, "connection.routing_updated", connection.ID, "Provider connection routing updated.")
	return s.GetPlatform(ctx, tenantID, id)
}

func (s *Service) GetPlatform(ctx context.Context, tenantID, id string) (*store.ProviderConnection, error) {
	connection, err := s.Get(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	if connection.Scope != store.ConnectionScopePlatform {
		return nil, apperr.ErrNotFound
	}
	return connection, nil
}

func (s *Service) Get(ctx context.Context, tenantID, id string) (*store.ProviderConnection, error) {
	connection, err := s.store.GetConnection(ctx, tenantID, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, apperr.ErrNotFound
		}
		return nil, apperr.ErrInternal
	}
	return safeConnection(connection), nil
}

func (s *Service) Update(ctx context.Context, tenantID, userID, id string, input UpdateInput) (*store.ProviderConnection, error) {
	connection, err := s.store.GetConnection(ctx, tenantID, id)
	if err != nil {
		return nil, apperr.ErrNotFound
	}
	label, err := normalizeLabel(input.Label)
	if err != nil {
		return nil, apperr.WithParam(400, "invalid_label", "Connection name must be between 1 and 100 characters.", "label")
	}
	baseURL, err := s.allowedBaseURL(connection.Provider, input.BaseURL)
	if err != nil {
		return nil, apperr.WithParam(400, "base_url_not_allowed", baseURLValidationMessage(err), "base_url")
	}
	now := s.now()
	if input.Enabled && connection.Status != store.ConnectionActive {
		secret, err := s.credentials.Decrypt(*connection)
		if err != nil {
			return nil, apperr.New(409, "credential_unavailable", "The stored credential cannot be used.")
		}
		if secret, err = s.prepareCredential(ctx, *connection, secret); err != nil {
			return nil, validationError(err)
		}
		models, err := s.engineFor(connection.AuthKind).Models(ctx, providerengine.Credential{
			TenantID: tenantID, ConnectionID: connection.ID, Provider: connection.Provider, AuthKind: connection.AuthKind,
			BaseURL: baseURL, APIKey: secret,
		})
		if err != nil {
			return nil, validationError(err)
		}
		models = normalizeModelIDs(connection.Provider, models)
		if len(models) == 0 {
			return nil, apperr.New(502, "provider_unavailable", "The provider returned an empty model list.")
		}
		if err := s.store.ReplaceConnectionModels(ctx, connection.ID, models, now); err != nil {
			return nil, apperr.ErrInternal
		}
		if err := s.store.SetConnectionStatus(ctx, tenantID, id, store.ConnectionActive, true, &now, "", now); err != nil {
			return nil, apperr.ErrInternal
		}
	}
	if err := s.store.UpdateConnection(ctx, tenantID, id, store.ConnectionUpdate{
		Label: label, BaseURL: baseURL, Enabled: input.Enabled,
	}, now); err != nil {
		return nil, apperr.ErrInternal
	}
	if !input.Enabled {
		if err := s.store.SetConnectionStatus(ctx, tenantID, id, store.ConnectionDisabled, false, connection.LastVerifiedAt, "", now); err != nil {
			return nil, apperr.ErrInternal
		}
	}
	s.audit(ctx, userID, "connection.updated", id, "Provider connection settings updated.")
	updated, err := s.store.GetConnection(ctx, tenantID, id)
	if err != nil {
		return nil, apperr.ErrInternal
	}
	return safeConnection(updated), nil
}

func (s *Service) Verify(ctx context.Context, tenantID, userID, id string) (*store.ProviderConnection, error) {
	connection, err := s.store.GetConnection(ctx, tenantID, id)
	if err != nil {
		return nil, apperr.ErrNotFound
	}
	secret, err := s.credentials.Decrypt(*connection)
	if err != nil {
		return nil, apperr.New(409, "credential_unavailable", "The stored credential cannot be used.")
	}
	now := s.now()
	if secret, err = s.prepareCredential(ctx, *connection, secret); err != nil {
		return nil, validationError(err)
	}
	models, verifyErr := s.engineFor(connection.AuthKind).Models(ctx, providerengine.Credential{
		TenantID: tenantID, ConnectionID: connection.ID, Provider: connection.Provider, AuthKind: connection.AuthKind,
		BaseURL: connection.BaseURL, APIKey: secret,
	})
	if verifyErr == nil && len(models) == 0 {
		verifyErr = &providerengine.Error{Status: 502, Code: "provider_unavailable", Message: "The provider returned an empty model list."}
	}
	if verifyErr != nil {
		_ = s.store.SetConnectionStatus(ctx, tenantID, id, store.ConnectionNeedsAttention, true, &now, errorClass(verifyErr), now)
		s.audit(ctx, userID, "connection.verification_failed", id, "Provider connection verification failed.")
		return nil, validationError(verifyErr)
	}
	if err := s.store.ReplaceConnectionModels(ctx, connection.ID, normalizeModelIDs(connection.Provider, models), now); err != nil {
		return nil, apperr.ErrInternal
	}
	if err := s.store.SetConnectionStatus(ctx, tenantID, id, store.ConnectionActive, true, &now, "", now); err != nil {
		return nil, apperr.ErrInternal
	}
	s.audit(ctx, userID, "connection.verified", id, "Provider connection verified.")
	updated, err := s.store.GetConnection(ctx, tenantID, id)
	if err != nil {
		return nil, apperr.ErrInternal
	}
	return safeConnection(updated), nil
}

func (s *Service) RotateSecret(ctx context.Context, tenantID, userID, id, apiKey string) (*store.ProviderConnection, error) {
	connection, err := s.store.GetConnection(ctx, tenantID, id)
	if err != nil {
		return nil, apperr.ErrNotFound
	}
	if connection.AuthKind == chatgpt.AuthKind {
		return nil, apperr.New(409, "chatgpt_reauth_required", "Reauthorize the ChatGPT account instead of replacing an API key.")
	}
	if err := credentials.ValidateSecret(apiKey); err != nil {
		return nil, apperr.WithParam(400, "invalid_api_key", "Enter a valid provider API key.", "api_key")
	}
	models, err := s.engineFor(connection.AuthKind).Models(ctx, providerengine.Credential{
		TenantID: tenantID, ConnectionID: connection.ID, Provider: connection.Provider, AuthKind: connection.AuthKind,
		BaseURL: connection.BaseURL, APIKey: strings.TrimSpace(apiKey),
	})
	if err != nil {
		return nil, validationError(err)
	}
	models = normalizeModelIDs(connection.Provider, models)
	if len(models) == 0 {
		return nil, apperr.New(502, "provider_unavailable", "The provider returned an empty model list.")
	}
	ciphertext, nonce, version, err := s.credentials.Encrypt(tenantID, connection.ID, connection.Provider, apiKey)
	if err != nil {
		return nil, apperr.ErrInternal
	}
	now := s.now()
	if err := s.store.RotateConnectionSecret(ctx, tenantID, id, ciphertext, nonce, version,
		credentials.MaskPrefix(apiKey), secure.SecretLast4(strings.TrimSpace(apiKey)), now); err != nil {
		return nil, apperr.ErrInternal
	}
	if err := s.store.ReplaceConnectionModels(ctx, connection.ID, models, now); err != nil {
		return nil, apperr.ErrInternal
	}
	s.audit(ctx, userID, "connection.rotated", id, "Provider credential rotated.")
	updated, err := s.store.GetConnection(ctx, tenantID, id)
	if err != nil {
		return nil, apperr.ErrInternal
	}
	return safeConnection(updated), nil
}

func (s *Service) Disable(ctx context.Context, tenantID, userID, id string) error {
	connection, err := s.store.GetConnection(ctx, tenantID, id)
	if err != nil {
		return apperr.ErrNotFound
	}
	if err := s.store.SetConnectionStatus(ctx, tenantID, id, store.ConnectionDisabled, false, connection.LastVerifiedAt, "", s.now()); err != nil {
		return apperr.ErrInternal
	}
	s.audit(ctx, userID, "connection.disabled", id, "Provider connection disabled.")
	return nil
}

func (s *Service) Delete(ctx context.Context, tenantID, userID, id string) error {
	if err := s.store.DeleteConnection(ctx, tenantID, id, s.now()); err != nil {
		return apperr.ErrNotFound
	}
	s.audit(ctx, userID, "connection.deleted", id, "Provider connection and encrypted credential deleted.")
	return nil
}

func (s *Service) Models(ctx context.Context, tenantID, id string) ([]string, error) {
	connection, err := s.store.GetConnection(ctx, tenantID, id)
	if err != nil {
		return nil, apperr.ErrNotFound
	}
	secret, err := s.credentials.Decrypt(*connection)
	if err != nil {
		return nil, apperr.New(409, "credential_unavailable", "The stored credential cannot be used.")
	}
	if secret, err = s.prepareCredential(ctx, *connection, secret); err != nil {
		return nil, validationError(err)
	}
	models, err := s.engineFor(connection.AuthKind).Models(ctx, providerengine.Credential{
		TenantID: tenantID, ConnectionID: connection.ID, Provider: connection.Provider, AuthKind: connection.AuthKind,
		BaseURL: connection.BaseURL, APIKey: secret,
	})
	if err != nil {
		return nil, validationError(err)
	}
	models = normalizeModelIDs(connection.Provider, models)
	if err := s.store.ReplaceConnectionModels(ctx, connection.ID, models, s.now()); err != nil {
		return nil, apperr.ErrInternal
	}
	return models, nil
}

func normalizeModelIDs(provider string, raw []string) []string {
	seen := make(map[string]struct{}, len(raw))
	models := make([]string, 0, len(raw))
	prefixes := []string{provider + "/"}
	if provider != "openai" && provider != "deepseek" && provider != "chatgpt" {
		// Custom providers use the OpenAI wire adapter. Bifrost prefixes the
		// discovered model ID with that adapter name.
		prefixes = append(prefixes, "openai/")
	}
	for _, value := range raw {
		modelID := strings.TrimSpace(value)
		for _, providerPrefix := range prefixes {
			if len(modelID) >= len(providerPrefix) && strings.EqualFold(modelID[:len(providerPrefix)], providerPrefix) {
				modelID = strings.TrimSpace(modelID[len(providerPrefix):])
				break
			}
		}
		if modelID == "" {
			continue
		}
		if _, exists := seen[modelID]; exists {
			continue
		}
		seen[modelID] = struct{}{}
		models = append(models, modelID)
	}
	sort.Strings(models)
	return models
}

func normalizeProviderID(raw string) (string, error) {
	provider := strings.ToLower(strings.TrimSpace(raw))
	if !providerIDPattern.MatchString(provider) {
		return "", errors.New("invalid provider ID")
	}
	return provider, nil
}

func baseURLValidationMessage(err error) string {
	message := err.Error()
	if errors.Is(err, policy.ErrUnsafeURL) {
		message = strings.TrimPrefix(message, policy.ErrUnsafeURL.Error()+":")
		message = strings.TrimSpace(message)
	}
	if message == "" {
		return "Provider Base URL is not allowed."
	}
	return "Provider Base URL is not allowed: " + strings.TrimSuffix(message, ".") + "."
}

func (s *Service) allowedBaseURL(provider, raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		raw = s.baseURLs[provider]
	}
	normalized, err := s.urlPolicy.Normalize(provider, raw)
	if err != nil {
		return "", err
	}
	return strings.TrimRight(normalized, "/"), nil
}

func (s *Service) audit(ctx context.Context, userID, action, targetID, summary string) {
	_ = s.store.CreateAuditLog(ctx, &store.AuditLog{
		ID: ids.New("aud_"), ActorUserID: userID, Action: action, TargetType: "provider_connection",
		TargetID: targetID, Summary: summary, CreatedAt: s.now(),
	})
}

func normalizeLabel(raw string) (string, error) {
	label := strings.TrimSpace(raw)
	if label == "" || utf8.RuneCountInString(label) > 100 || strings.ContainsAny(label, "\r\n\x00") {
		return "", errors.New("invalid label")
	}
	return label, nil
}

func validationError(err error) error {
	if providerErr := providerengine.As(err); providerErr != nil {
		status := 400
		code := "provider_validation_failed"
		if providerErr.Code == "provider_auth_failed" {
			status = 422
			code = "provider_auth_failed"
		}
		if providerErr.Code == "gateway_timeout" {
			status = 504
			code = "gateway_timeout"
		}
		return apperr.New(status, code, providerErr.Message)
	}
	return apperr.New(400, "provider_validation_failed", "The provider credential could not be verified.")
}

func errorClass(err error) string {
	if providerErr := providerengine.As(err); providerErr != nil {
		return providerErr.Code
	}
	return "provider_validation_failed"
}

func safeConnection(connection *store.ProviderConnection) *store.ProviderConnection {
	copy := *connection
	copy.EncryptedSecret = nil
	copy.SecretNonce = nil
	return &copy
}

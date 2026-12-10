package connections

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/syntropy/model-gateway/internal/apperr"
	"github.com/syntropy/model-gateway/internal/chatgpt"
	"github.com/syntropy/model-gateway/internal/providerengine"
	"github.com/syntropy/model-gateway/internal/store"
)

func (s *Service) engineFor(authKind string) providerengine.Engine {
	if authKind == chatgpt.AuthKind {
		return s.chatgptEngine
	}
	return s.engine
}

func (s *Service) refreshCredential(ctx context.Context, connection store.ProviderConnection, raw string) (string, error) {
	if connection.AuthKind != chatgpt.AuthKind {
		return raw, nil
	}
	parsed, err := chatgpt.ParseCredentials(raw)
	if err != nil {
		return "", chatGPTReauthError()
	}
	if !parsed.ExpiredSoon(time.Now().UTC(), 5*time.Minute) {
		return raw, nil
	}
	refreshed, err := chatgpt.Refresh(ctx, s.chatgptOAuth, parsed)
	if err != nil {
		return "", s.recordChatGPTRefreshFailure(ctx, connection, err)
	}
	encoded, err := refreshed.Encode()
	if err != nil {
		return "", chatGPTReauthError()
	}
	ciphertext, nonce, version, err := s.credentials.Encrypt(connection.TenantID, connection.ID, connection.Provider, encoded)
	if err != nil {
		return "", err
	}
	if err := s.store.RotateConnectionSecret(ctx, connection.TenantID, connection.ID, ciphertext, nonce, version,
		credentialPrefix(refreshed), credentialLast4(refreshed), s.now()); err != nil {
		return "", err
	}
	return encoded, nil
}

func (s *Service) ReplaceChatGPTCredentials(ctx context.Context, tenantID, userID, id, raw string) (*store.ProviderConnection, error) {
	connection, err := s.store.GetConnection(ctx, tenantID, id)
	if err != nil {
		return nil, apperr.ErrNotFound
	}
	if connection.AuthKind != chatgpt.AuthKind {
		return nil, apperr.New(400, "invalid_auth_kind", "This connection does not use ChatGPT account authorization.")
	}
	if !s.urlPolicy.AllowPrivate && connection.BaseURL != chatgpt.DefaultBaseURL {
		return nil, apperr.New(409, "chatgpt_base_url_invalid", "Restore the official ChatGPT backend URL before reauthorizing this account.")
	}
	raw = strings.TrimSpace(raw)
	parsed, err := chatgpt.ParseCredentials(raw)
	if err != nil {
		return nil, chatGPTReauthError()
	}
	models, err := s.chatgptEngine.Models(ctx, providerengine.Credential{
		TenantID: tenantID, ConnectionID: connection.ID, Provider: connection.Provider,
		AuthKind: chatgpt.AuthKind, BaseURL: connection.BaseURL, APIKey: raw,
	})
	if err != nil {
		return nil, validationError(err)
	}
	models = normalizeModelIDs(connection.Provider, models)
	if len(models) == 0 {
		return nil, apperr.New(502, "provider_unavailable", "The provider returned an empty model list.")
	}
	ciphertext, nonce, version, err := s.credentials.Encrypt(tenantID, connection.ID, connection.Provider, raw)
	if err != nil {
		return nil, apperr.ErrInternal
	}
	now := s.now()
	if err := s.store.RotateConnectionSecret(ctx, tenantID, id, ciphertext, nonce, version,
		credentialPrefix(parsed), credentialLast4(parsed), now); err != nil {
		return nil, apperr.ErrInternal
	}
	if err := s.store.ReplaceConnectionModels(ctx, connection.ID, models, now); err != nil {
		return nil, apperr.ErrInternal
	}
	if err := s.store.SetConnectionStatus(ctx, tenantID, id, store.ConnectionActive, true, &now, "", now); err != nil {
		return nil, apperr.ErrInternal
	}
	s.audit(ctx, userID, "connection.chatgpt_reauthorized", id, "ChatGPT account authorization replaced.")
	updated, err := s.store.GetConnection(ctx, tenantID, id)
	if err != nil {
		return nil, apperr.ErrInternal
	}
	return safeConnection(updated), nil
}

func (s *Service) recordChatGPTRefreshFailure(ctx context.Context, connection store.ProviderConnection, err error) error {
	now := s.now()
	failure := chatGPTReauthError()
	if !errors.Is(err, chatgpt.ErrInvalidGrant) {
		failure = &providerengine.Error{Status: 503, Code: "chatgpt_refresh_unavailable", Message: "The ChatGPT account token could not be refreshed.", Retryable: true}
	}
	_ = s.store.SetConnectionStatus(ctx, connection.TenantID, connection.ID, store.ConnectionNeedsAttention, true,
		connection.LastVerifiedAt, errorClass(failure), now)
	return failure
}

func credentialPrefix(credentials chatgpt.Credentials) string {
	if value := strings.TrimSpace(credentials.Email); value != "" {
		return value
	}
	return "ChatGPT"
}

func credentialLast4(credentials chatgpt.Credentials) string {
	value := strings.TrimSpace(credentials.AccountID)
	if len(value) > 4 {
		return value[len(value)-4:]
	}
	return value
}

func chatGPTReauthError() error {
	return &providerengine.Error{Status: 409, Code: "chatgpt_reauth_required", Message: "The ChatGPT account needs to be reauthorized."}
}

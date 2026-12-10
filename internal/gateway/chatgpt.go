package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/syntropy/model-gateway/internal/chatgpt"
	"github.com/syntropy/model-gateway/internal/providerengine"
	"github.com/syntropy/model-gateway/internal/store"
)

func (s *Service) engineForConnection(connection store.ProviderConnection) providerengine.Engine {
	if connection.AuthKind == chatgpt.AuthKind && s.chatgptEngine != nil {
		return s.chatgptEngine
	}
	return s.engine
}

func (s *Service) refreshChatGPTConnection(ctx context.Context, connection store.ProviderConnection, raw string) (string, error) {
	return s.refreshChatGPTCredential(ctx, connection, raw, false)
}

func (s *Service) refreshChatGPTAfterUnauthorized(ctx context.Context, connection store.ProviderConnection, raw string) (string, error) {
	return s.refreshChatGPTCredential(ctx, connection, raw, true)
}

func (s *Service) refreshChatGPTCredential(ctx context.Context, connection store.ProviderConnection, raw string, afterUnauthorized bool) (string, error) {
	if connection.AuthKind != chatgpt.AuthKind {
		return raw, nil
	}
	parsed, err := chatgpt.ParseCredentials(raw)
	if err != nil {
		return "", chatGPTReauthError()
	}
	if !afterUnauthorized && !parsed.ExpiredSoon(s.now(), s.chatgptRefreshAhead) {
		return raw, nil
	}
	refresh := chatgpt.Refresh
	if afterUnauthorized {
		refresh = chatgpt.RefreshAfterUnauthorized
	}
	refreshed, err := refresh(ctx, s.chatgptOAuth, parsed)
	if err != nil {
		return "", s.recordChatGPTRefreshFailure(ctx, connection, err)
	}
	encoded, err := refreshed.Encode()
	if err != nil {
		return "", apperrInternal()
	}
	ciphertext, nonce, version, err := s.credentials.Encrypt(connection.TenantID, connection.ID, connection.Provider, encoded)
	if err != nil {
		return "", apperrInternal()
	}
	if err := s.store.RotateConnectionSecret(ctx, connection.TenantID, connection.ID, ciphertext, nonce, version,
		chatGPTCredentialPrefix(refreshed), chatGPTCredentialLast4(refreshed), s.now()); err != nil {
		return "", apperrInternal()
	}
	return encoded, nil
}

func (s *Service) recordChatGPTRefreshFailure(ctx context.Context, connection store.ProviderConnection, err error) error {
	now := s.now()
	failure := chatGPTReauthError()
	if !errors.Is(err, chatgpt.ErrInvalidGrant) {
		failure = &providerengine.Error{Status: 503, Code: "chatgpt_refresh_unavailable", Message: "The ChatGPT account token could not be refreshed.", Retryable: true}
	}
	_ = s.store.SetConnectionStatus(ctx, connection.TenantID, connection.ID, store.ConnectionNeedsAttention, true,
		connection.LastVerifiedAt, errorCode(failure), now)
	return failure
}

func chatGPTCredentialPrefix(credentials chatgpt.Credentials) string {
	if value := strings.TrimSpace(credentials.Email); value != "" {
		return value
	}
	return "ChatGPT"
}

func chatGPTCredentialLast4(credentials chatgpt.Credentials) string {
	value := strings.TrimSpace(credentials.AccountID)
	if len(value) > 4 {
		return value[len(value)-4:]
	}
	return value
}

func shouldRecoverChatGPTUnauthorized(connection store.ProviderConnection, err error) bool {
	if connection.AuthKind != chatgpt.AuthKind {
		return false
	}
	mapped := providerengine.As(err)
	return mapped != nil && mapped.Status == 401 && mapped.Code == "chatgpt_unauthorized"
}

func (s *Service) responsesForCandidate(ctx context.Context, tenantID string, route *store.ModelRoute, candidate upstreamCandidate, body json.RawMessage, requestID string) (*providerengine.Result, error) {
	engine := s.engineForConnection(candidate.connection)
	result, err := engine.Responses(ctx, providerCredential(tenantID, route, candidate, requestID), body, route.PublicModelID)
	if !shouldRecoverChatGPTUnauthorized(candidate.connection, err) {
		return result, err
	}
	refreshed, refreshErr := s.refreshChatGPTAfterUnauthorized(ctx, candidate.connection, candidate.apiKey)
	if refreshErr != nil {
		return nil, refreshErr
	}
	candidate.apiKey = refreshed
	result, err = engine.Responses(ctx, providerCredential(tenantID, route, candidate, requestID), body, route.PublicModelID)
	if shouldRecoverChatGPTUnauthorized(candidate.connection, err) {
		return nil, chatGPTReauthError()
	}
	return result, err
}

func (s *Service) streamForCandidate(ctx context.Context, tenantID string, route *store.ModelRoute, candidate upstreamCandidate, body json.RawMessage, requestID string) (*providerengine.Stream, error) {
	engine := s.engineForConnection(candidate.connection)
	stream, err := engine.ResponsesStream(ctx, providerCredential(tenantID, route, candidate, requestID), body, route.PublicModelID)
	if !shouldRecoverChatGPTUnauthorized(candidate.connection, err) {
		return stream, err
	}
	refreshed, refreshErr := s.refreshChatGPTAfterUnauthorized(ctx, candidate.connection, candidate.apiKey)
	if refreshErr != nil {
		return nil, refreshErr
	}
	candidate.apiKey = refreshed
	stream, err = engine.ResponsesStream(ctx, providerCredential(tenantID, route, candidate, requestID), body, route.PublicModelID)
	if shouldRecoverChatGPTUnauthorized(candidate.connection, err) {
		return nil, chatGPTReauthError()
	}
	return stream, err
}

func chatGPTReauthError() error {
	return &providerengine.Error{Status: 409, Code: "chatgpt_reauth_required", Message: "The ChatGPT account needs to be reauthorized."}
}

func apperrInternal() error {
	return errors.New("internal error")
}

package consoleapi_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/syntropy/model-gateway/internal/credentials"
	"github.com/syntropy/model-gateway/internal/secure"
	"github.com/syntropy/model-gateway/internal/store"
)

func TestDesktopAuthorizationEndToEnd(t *testing.T) {
	env := newTestEnv(t)
	createPlatformConnection(t, env)

	verifier := strings.Repeat("p", 43)
	challengeBytes := sha256.Sum256([]byte(verifier))
	state := strings.Repeat("s", 43)
	status, body, raw := env.requestJSON(t, http.MethodPost, env.console.URL+"/api/v1/device-authorizations", map[string]any{
		"client_id": "syntropy-desktop", "client_version": "0.5.35", "device_name": "Windows · test",
		"redirect_uri":          "http://127.0.0.1:43123/oauth/callback",
		"code_challenge":        base64.RawURLEncoding.EncodeToString(challengeBytes[:]),
		"code_challenge_method": "S256", "state": state,
		"requested_scopes": []string{"models:read", "responses:write"},
	}, nil)
	if status != http.StatusCreated {
		t.Fatalf("start status=%d body=%s", status, raw)
	}
	authorizationID, _ := body["authorization_id"].(string)
	if authorizationID == "" {
		t.Fatal("authorization id missing")
	}

	status, body, raw = env.requestJSON(t, http.MethodGet, env.console.URL+"/api/v1/oauth/authorize/"+authorizationID, nil, nil)
	if status != http.StatusOK || !strings.Contains(raw, "Windows") {
		t.Fatalf("authorize info status=%d body=%s", status, raw)
	}
	models, _ := body["authorization"].(map[string]any)["models"].([]any)
	if len(models) == 0 {
		t.Fatal("platform models missing")
	}

	status, body, raw = env.requestJSON(t, http.MethodPost, env.console.URL+"/api/v1/oauth/authorize/"+authorizationID+"/approve", map[string]any{}, env.mutationHeaders())
	if status != http.StatusOK {
		t.Fatalf("approve status=%d body=%s", status, raw)
	}
	redirectURL, _ := body["redirect_url"].(string)
	redirect, err := url.Parse(redirectURL)
	if err != nil {
		t.Fatal(err)
	}
	code := redirect.Query().Get("code")
	if code == "" || redirect.Query().Get("state") != state {
		t.Fatalf("redirect URL missing code or state: %s", redirectURL)
	}

	status, tokens, raw := env.requestJSON(t, http.MethodPost, env.console.URL+"/api/v1/oauth/token", map[string]any{
		"code": code, "code_verifier": verifier, "redirect_uri": "http://127.0.0.1:43123/oauth/callback",
	}, nil)
	if status != http.StatusOK {
		t.Fatalf("exchange status=%d body=%s", status, raw)
	}
	accessToken, _ := tokens["access_token"].(string)
	refreshToken, _ := tokens["refresh_token"].(string)
	if !strings.HasPrefix(accessToken, "sk_syn_live_") || !strings.HasPrefix(refreshToken, "srt_") {
		t.Fatalf("unexpected tokens: %s", raw)
	}

	req, _ := http.NewRequest(http.MethodGet, env.gateway.URL+"/v1/models", nil)
	req.Header.Set("Authorization", "Bearer "+accessToken)
	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("gateway models status=%d", resp.StatusCode)
	}
	status, _, raw, _ = env.gatewayRequest(t, map[string]any{
		"model": "openai/gpt-5-codex", "input": "Reply with OK", "stream": false,
	}, accessToken)
	if status != http.StatusOK || !strings.Contains(raw, "hello from fake") {
		t.Fatalf("gateway response status=%d body=%s", status, raw)
	}

	status, refreshed, raw := env.requestJSON(t, http.MethodPost, env.console.URL+"/api/v1/oauth/refresh", map[string]any{
		"refresh_token": refreshToken,
	}, nil)
	if status != http.StatusOK {
		t.Fatalf("refresh status=%d body=%s", status, raw)
	}
	newAccess, _ := refreshed["access_token"].(string)
	newRefresh, _ := refreshed["refresh_token"].(string)
	if newAccess == accessToken || newRefresh == refreshToken {
		t.Fatal("refresh did not rotate tokens")
	}
	status, _, _, _ = env.gatewayRequest(t, map[string]any{
		"model": "openai/gpt-5-codex", "input": "old token", "stream": false,
	}, accessToken)
	if status != http.StatusUnauthorized {
		t.Fatalf("old access token status=%d, want 401", status)
	}

	status, _, raw = env.requestJSON(t, http.MethodPost, env.console.URL+"/api/v1/oauth/revoke", map[string]any{
		"refresh_token": newRefresh,
	}, nil)
	if status != http.StatusOK {
		t.Fatalf("revoke status=%d body=%s", status, raw)
	}
	status, _, _, _ = env.gatewayRequest(t, map[string]any{
		"model": "openai/gpt-5-codex", "input": "revoked", "stream": false,
	}, newAccess)
	if status != http.StatusUnauthorized {
		t.Fatalf("revoked access token status=%d, want 401", status)
	}
}

func createPlatformConnection(t *testing.T, env *testEnv) {
	t.Helper()
	keyring, err := secure.ParseKeyring(env.cfg.CredentialEncryptionKey, env.cfg.CredentialKeyVersion)
	if err != nil {
		t.Fatal(err)
	}
	credentialService := credentials.New(keyring)
	connectionID := "con_platform_test"
	ciphertext, nonce, version, err := credentialService.Encrypt(env.tenantID, connectionID, "openai", "sk-platform-test")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	connection := &store.ProviderConnection{
		ID: connectionID, TenantID: env.tenantID, UserID: env.userID, Scope: store.ConnectionScopePlatform,
		Provider: "openai", Label: "Platform OpenAI", AuthKind: "api_key", BaseURL: "https://api.openai.com/v1",
		EncryptedSecret: ciphertext, SecretNonce: nonce, EncryptionKeyVersion: version,
		SecretPrefix: "sk-pla", SecretLast4: "test", Status: store.ConnectionActive, Enabled: true,
		LastVerifiedAt: &now, CreatedAt: now, UpdatedAt: now,
	}
	if err := env.store.CreateConnection(context.Background(), connection); err != nil {
		t.Fatal(err)
	}
	if err := env.store.ReplaceConnectionModels(context.Background(), connectionID, []string{"gpt-5-codex"}, now); err != nil {
		t.Fatal(err)
	}
}

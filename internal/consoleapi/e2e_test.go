package consoleapi_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/syntropy/model-gateway/internal/accesskeys"
	"github.com/syntropy/model-gateway/internal/auth"
	"github.com/syntropy/model-gateway/internal/chatgpt"
	"github.com/syntropy/model-gateway/internal/config"
	"github.com/syntropy/model-gateway/internal/connections"
	"github.com/syntropy/model-gateway/internal/consoleapi"
	"github.com/syntropy/model-gateway/internal/credentials"
	"github.com/syntropy/model-gateway/internal/gateway"
	"github.com/syntropy/model-gateway/internal/gatewayhttp"
	"github.com/syntropy/model-gateway/internal/ids"
	"github.com/syntropy/model-gateway/internal/providerengine"
	"github.com/syntropy/model-gateway/internal/quota"
	"github.com/syntropy/model-gateway/internal/secure"
	"github.com/syntropy/model-gateway/internal/store"
	storememory "github.com/syntropy/model-gateway/internal/store/memory"
	"github.com/syntropy/model-gateway/internal/syntropyissues"
)

type allowAllLimiter struct{}

func (allowAllLimiter) Allow(context.Context, string, string, int, time.Duration) (bool, error) {
	return true, nil
}

type fakeEngine struct {
	mu        sync.Mutex
	responses int
	streams   int
	failNext  bool
}

func (f *fakeEngine) Validate(_ context.Context, cred providerengine.Credential) error {
	if strings.Contains(cred.APIKey, "bad") {
		return &providerengine.Error{Status: 424, Code: "provider_auth_failed", Message: "The provider rejected the credential."}
	}
	return nil
}

func (f *fakeEngine) Models(_ context.Context, cred providerengine.Credential) ([]string, error) {
	if cred.Provider == "deepseek" {
		return []string{"deepseek-chat"}, nil
	}
	return []string{"gpt-5-codex", "relay-special"}, nil
}

func (f *fakeEngine) BaseURL(provider string) (string, error) {
	switch provider {
	case "openai":
		return "https://api.openai.com/v1", nil
	case "deepseek":
		return "https://api.deepseek.com/v1", nil
	default:
		return "", errors.New("unsupported provider")
	}
}

func (f *fakeEngine) Responses(_ context.Context, _ providerengine.Credential, _ json.RawMessage, publicModel string) (*providerengine.Result, error) {
	f.mu.Lock()
	f.responses++
	fail := f.failNext
	f.failNext = false
	f.mu.Unlock()
	if fail {
		return nil, &providerengine.Error{Status: 502, Code: "provider_unavailable", Message: "The fake provider failed."}
	}
	body, _ := json.Marshal(map[string]any{
		"id": "resp_fake", "object": "response", "created_at": time.Now().Unix(), "status": "completed",
		"model":  publicModel,
		"output": []any{map[string]any{"id": "msg_fake", "type": "message", "status": "completed", "role": "assistant", "content": []any{map[string]any{"type": "output_text", "text": "hello from fake", "annotations": []any{}}}}},
		"usage":  map[string]any{"input_tokens": 10, "output_tokens": 5, "total_tokens": 15},
	})
	return &providerengine.Result{Body: body, Usage: providerengine.Usage{InputTokens: 10, OutputTokens: 5, Source: "provider"}}, nil
}

func (f *fakeEngine) ResponsesStream(_ context.Context, _ providerengine.Credential, _ json.RawMessage, publicModel string) (*providerengine.Stream, error) {
	f.mu.Lock()
	f.streams++
	fail := f.failNext
	f.failNext = false
	f.mu.Unlock()
	if fail {
		return nil, &providerengine.Error{Status: 502, Code: "provider_unavailable", Message: "The fake provider stream failed."}
	}
	events := make(chan providerengine.StreamEvent, 4)
	go func() {
		defer close(events)
		events <- providerengine.StreamEvent{Name: "response.created", Data: []byte(`{"type":"response.created","response":{"id":"resp_fake","model":"` + publicModel + `"}}`)}
		events <- providerengine.StreamEvent{Name: "response.output_text.delta", Data: []byte(`{"type":"response.output_text.delta","delta":"hello"}`)}
		events <- providerengine.StreamEvent{Name: "response.completed", Data: []byte(`{"type":"response.completed","response":{"id":"resp_fake","status":"completed","usage":{"input_tokens":10,"output_tokens":5,"total_tokens":15}}}`)}
	}()
	var once sync.Once
	return &providerengine.Stream{
		Events: events,
		Usage: func() providerengine.Usage {
			return providerengine.Usage{InputTokens: 10, OutputTokens: 5, Source: "provider"}
		},
		Err:   func() error { return nil },
		Close: func() { once.Do(func() {}) },
	}, nil
}

type fakeSyntropyIssueReporter struct {
	mu       sync.Mutex
	reports  []syntropyissues.Report
	issueURL string
	err      error
}

func (f *fakeSyntropyIssueReporter) Create(_ context.Context, report syntropyissues.Report) (syntropyissues.CreatedIssue, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reports = append(f.reports, report)
	if f.err != nil {
		return syntropyissues.CreatedIssue{}, f.err
	}
	return syntropyissues.CreatedIssue{Number: 42, URL: f.issueURL}, nil
}

type testEnv struct {
	console      *httptest.Server
	gateway      *httptest.Server
	store        *storememory.Store
	engine       *fakeEngine
	cfg          config.Config
	client       *http.Client
	csrf         string
	userID       string
	tenantID     string
	connectionID string
	keyID        string
	secret       string
	issues       *fakeSyntropyIssueReporter
}

type testRuntimeOptions struct {
	ConnectionOptions []connections.Option
	GatewayOptions    []gateway.Option
}

func newTestEnv(t *testing.T) *testEnv {
	issues := &fakeSyntropyIssueReporter{issueURL: "https://github.com/Ch3nYe/Syntropy/issues/42"}
	env := newTestEnvBase(t, nil, consoleapi.WithSyntropyIssueReporter(issues))
	env.issues = issues
	env.registerAndLogin(t, "owner@example.com")
	return env
}

func newTestEnvBase(t *testing.T, configure func(*config.Config), options ...consoleapi.Option) *testEnv {
	return newTestEnvBaseWithRuntime(t, configure, testRuntimeOptions{}, options...)
}

func newTestEnvBaseWithRuntime(t *testing.T, configure func(*config.Config), runtimeOptions testRuntimeOptions, options ...consoleapi.Option) *testEnv {
	t.Helper()
	key, err := secure.GenerateKeyBase64()
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{
		AppEnv: "development", ConsoleOrigin: "http://example.test", GatewayPublicURL: "http://gateway.test/v1",
		CookieSecure: false, AllowRegistration: true, ExposeDevEmailTokens: true, SessionTTL: time.Hour,
		StaticDir: t.TempDir(), SessionSecret: []byte("01234567890123456789012345678901"),
		AccessKeyHMACSecret: []byte("abcdefghijklmnopqrstuvwxyz123456"), CredentialEncryptionKey: key,
		CredentialKeyVersion: 1, EmailMode: "log", AdminEmail: "admin@example.com", AdminPassword: "AdminPass1234",
	}
	if configure != nil {
		configure(&cfg)
	}
	db := storememory.New()
	now := time.Now().UTC()
	db.SeedModelRoutes(
		store.ModelRoute{PublicModelID: "openai/gpt-5-codex", Provider: "openai", UpstreamModelID: "gpt-5-codex", DisplayName: "GPT-5 Codex", Enabled: true, Capabilities: []string{"stream", "tools"}, ContextWindow: 400000, PricingVersion: 1, InputPerMillionMicros: 1000000, OutputPerMillionMicros: 2000000, CreatedAt: now, UpdatedAt: now},
		store.ModelRoute{PublicModelID: "deepseek/deepseek-chat", Provider: "deepseek", UpstreamModelID: "deepseek-chat", DisplayName: "DeepSeek V3.2", Enabled: true, Capabilities: []string{"stream", "tools"}, ContextWindow: 128000, PricingVersion: 1, InputPerMillionMicros: 270000, OutputPerMillionMicros: 1100000, CreatedAt: now, UpdatedAt: now},
	)
	keyring, err := secure.ParseKeyring(key, 1)
	if err != nil {
		t.Fatal(err)
	}
	credentialService := credentials.New(keyring)
	engine := &fakeEngine{}
	limiter := quota.NewInMemory()
	authService, err := auth.NewService(
		db, cfg.SessionSecret, cfg.SessionTTL, allowAllLimiter{}, true,
	)
	if err != nil {
		t.Fatal(err)
	}
	connectionService, err := connections.New(db, credentialService, engine, true, runtimeOptions.ConnectionOptions...)
	if err != nil {
		t.Fatal(err)
	}
	keyService := accesskeys.New(db, cfg.AccessKeyHMACSecret)
	gatewayService := gateway.New(db, engine, limiter, credentialService, cfg.AccessKeyHMACSecret, runtimeOptions.GatewayOptions...)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	consoleServer := httptest.NewServer(consoleapi.New(cfg, db, authService, connectionService, keyService, gatewayService, logger, nil, options...).Handler())
	gatewayServer := httptest.NewServer(gatewayhttp.New(gatewayService, logger, nil).Handler())
	t.Cleanup(consoleServer.Close)
	t.Cleanup(gatewayServer.Close)
	jar, _ := cookiejar.New(nil)
	return &testEnv{console: consoleServer, gateway: gatewayServer, store: db, engine: engine, cfg: cfg, client: &http.Client{Jar: jar}}
}

func (e *testEnv) registerAndLogin(t *testing.T, email string) {
	t.Helper()
	status, body, _ := e.requestJSON(t, http.MethodPost, e.console.URL+"/api/v1/auth/register", map[string]any{
		"email": email, "password": "Password1234", "display_name": "Test User",
	}, nil)
	if status != http.StatusAccepted {
		t.Fatalf("register status=%d body=%v", status, body)
	}
	token, _ := body["verification_token"].(string)
	if token == "" {
		t.Fatal("verification token missing")
	}
	status, body, _ = e.requestJSON(t, http.MethodPost, e.console.URL+"/api/v1/auth/verify-email", map[string]any{"token": token}, nil)
	if status != http.StatusOK {
		t.Fatalf("verify status=%d body=%v", status, body)
	}
	e.login(t, email, "Password1234")
	if err := e.store.SetUserExternalAccessKeys(context.Background(), e.userID, true, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	// Refresh the session context so access-key endpoints observe the opt-in.
	e.login(t, email, "Password1234")
}

func (e *testEnv) login(t *testing.T, email, password string) {
	t.Helper()
	status, body, _ := e.requestJSON(t, http.MethodPost, e.console.URL+"/api/v1/auth/login", map[string]any{
		"email": email, "password": password,
	}, nil)
	if status != http.StatusOK {
		t.Fatalf("login status=%d body=%v", status, body)
	}
	e.csrf, _ = body["csrf_token"].(string)
	user, _ := body["user"].(map[string]any)
	tenant, _ := body["tenant"].(map[string]any)
	e.userID, _ = user["id"].(string)
	e.tenantID, _ = tenant["id"].(string)
}

func (e *testEnv) createConnection(t *testing.T) {
	t.Helper()
	status, body, raw := e.requestJSON(t, http.MethodPost, e.console.URL+"/api/v1/connections", map[string]any{
		"provider": "openai", "label": "Personal OpenAI", "api_key": "sk-test-super-secret", "base_url": "https://api.openai.com/v1",
	}, e.mutationHeaders())
	if status != http.StatusCreated {
		t.Fatalf("create connection status=%d body=%v", status, body)
	}
	if strings.Contains(raw, "sk-test-super-secret") {
		t.Fatal("provider key leaked in connection response")
	}
	connection, _ := body["connection"].(map[string]any)
	e.connectionID, _ = connection["id"].(string)
	persisted, err := e.store.GetConnection(context.Background(), e.tenantID, e.connectionID)
	if err != nil {
		t.Fatal(err)
	}
	if len(persisted.EncryptedSecret) == 0 || string(persisted.EncryptedSecret) == "sk-test-super-secret" {
		t.Fatal("provider key was not encrypted at rest")
	}
}

func (e *testEnv) createAccessKey(t *testing.T, rpm, concurrency int, budget *int64) {
	t.Helper()
	body := map[string]any{"name": "Codex Desktop", "allowed_models": []string{"openai/gpt-5-codex"}, "rpm_limit": rpm, "concurrency_limit": concurrency}
	if budget != nil {
		body["monthly_budget_micros"] = *budget
	}
	status, response, _ := e.requestJSON(t, http.MethodPost, e.console.URL+"/api/v1/access-keys", body, e.mutationHeaders())
	if status != http.StatusCreated {
		t.Fatalf("create key status=%d body=%v", status, response)
	}
	key, _ := response["access_key"].(map[string]any)
	e.keyID, _ = key["id"].(string)
	e.secret, _ = response["secret"].(string)
	if !strings.HasPrefix(e.secret, "sk_syn_live_") {
		t.Fatalf("unexpected access key %q", e.secret)
	}
}

func (e *testEnv) mutationHeaders() map[string]string {
	return map[string]string{"Origin": e.cfg.ConsoleOrigin, "X-CSRF-Token": e.csrf}
}

func (e *testEnv) requestJSON(t *testing.T, method, target string, payload any, headers map[string]string) (int, map[string]any, string) {
	t.Helper()
	var reader io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, target, reader)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	resp, err := e.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	_ = json.Unmarshal(data, &decoded)
	return resp.StatusCode, decoded, string(data)
}

func (e *testEnv) gatewayRequest(t *testing.T, payload map[string]any, secret string) (int, map[string]any, string, http.Header) {
	t.Helper()
	data, _ := json.Marshal(payload)
	req, _ := http.NewRequest(http.MethodPost, e.gateway.URL+"/v1/responses", bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+secret)
	resp, err := e.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var decoded map[string]any
	_ = json.Unmarshal(body, &decoded)
	return resp.StatusCode, decoded, string(body), resp.Header
}

func ensureTestAdmin(t *testing.T, db *storememory.Store, cfg config.Config) {
	t.Helper()
	hash, err := secure.HashPassword(cfg.AdminPassword)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	user := &store.User{ID: ids.New("usr_"), Email: cfg.AdminEmail, DisplayName: "Platform Admin", PasswordHash: hash, EmailVerifiedAt: &now, Status: store.UserActive, IsPlatformAdmin: true, CreatedAt: now, UpdatedAt: now}
	tenant := &store.Tenant{ID: ids.New("ten_"), Kind: "personal", Name: "Platform Admin", Status: store.TenantActive, CreatedAt: now, UpdatedAt: now}
	member := &store.TenantMember{TenantID: tenant.ID, UserID: user.ID, Role: "owner", CreatedAt: now}
	if err := db.CreateUser(context.Background(), user, tenant, member); err != nil {
		t.Fatal(err)
	}
}

func TestEndToEndControlPlaneAndGateway(t *testing.T) {
	env := newTestEnv(t)
	env.createConnection(t)
	env.createAccessKey(t, 60, 2, nil)

	status, body, raw, headers := env.gatewayRequest(t, map[string]any{
		"model": "openai/gpt-5-codex", "input": "Reply with OK", "stream": false,
	}, env.secret)
	if status != http.StatusOK {
		t.Fatalf("responses status=%d body=%s", status, raw)
	}
	if !strings.Contains(raw, "hello from fake") {
		t.Fatalf("unexpected response body %s", raw)
	}
	if headers.Get("X-Syntropy-Request-ID") == "" {
		t.Fatal("missing request ID")
	}
	if body["object"] != "response" {
		t.Fatalf("unexpected body %v", body)
	}

	status, _, raw, _ = env.gatewayRequest(t, map[string]any{
		"model": "openai/gpt-5-codex", "input": "stream this", "stream": true,
	}, env.secret)
	if status != http.StatusOK {
		t.Fatalf("stream status=%d body=%s", status, raw)
	}
	if !strings.Contains(raw, "event: response.output_text.delta") || !strings.Contains(raw, "event: response.completed") {
		t.Fatalf("unexpected SSE body %s", raw)
	}

	events, _, err := env.store.ListRequestEvents(context.Background(), env.tenantID, store.RequestFilter{Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 {
		t.Fatalf("expected 2 request events, got %d", len(events))
	}
	for _, event := range events {
		if event.StatusCode != 200 || event.InputTokens != 10 || event.OutputTokens != 5 {
			t.Fatalf("unexpected request event %+v", event)
		}
	}

	status, body, _ = env.requestJSON(t, http.MethodPost, env.console.URL+"/api/v1/access-keys/"+env.keyID+"/revoke", nil, env.mutationHeaders())
	if status != http.StatusOK {
		t.Fatalf("revoke status=%d body=%v", status, body)
	}
	status, body, _, _ = env.gatewayRequest(t, map[string]any{"model": "openai/gpt-5-codex", "input": "after revoke"}, env.secret)
	if status != http.StatusUnauthorized {
		t.Fatalf("expected 401 after revoke, got %d %v", status, body)
	}
	errorBody, _ := body["error"].(map[string]any)
	if errorBody["code"] != "access_key_revoked" && errorBody["code"] != "invalid_api_key" {
		t.Fatalf("unexpected revoke code %+v", body)
	}
}

func TestGatewayFailsOverToNextActiveConnection(t *testing.T) {
	env := newTestEnv(t)
	env.createConnection(t)
	env.createConnection(t)
	env.createAccessKey(t, 60, 2, nil)

	env.engine.mu.Lock()
	env.engine.failNext = true
	env.engine.mu.Unlock()
	status, body, raw, _ := env.gatewayRequest(t, map[string]any{
		"model": "openai/gpt-5-codex", "input": "fail over to the second channel", "stream": false,
	}, env.secret)
	if status != http.StatusOK {
		t.Fatalf("failover response status=%d body=%s", status, raw)
	}
	if !strings.Contains(raw, "hello from fake") {
		t.Fatalf("unexpected failover response body %s", raw)
	}

	env.engine.mu.Lock()
	env.engine.failNext = true
	env.engine.mu.Unlock()
	status, body, raw, _ = env.gatewayRequest(t, map[string]any{
		"model": "openai/gpt-5-codex", "input": "fail over the stream connection", "stream": true,
	}, env.secret)
	if status != http.StatusOK {
		t.Fatalf("stream failover status=%d body=%s", status, raw)
	}
	if !strings.Contains(raw, "event: response.completed") {
		t.Fatalf("unexpected stream failover body %s", raw)
	}

	env.engine.mu.Lock()
	responses := env.engine.responses
	streams := env.engine.streams
	env.engine.mu.Unlock()
	if responses != 2 {
		t.Fatalf("non-stream attempts=%d, want 2", responses)
	}
	if streams != 2 {
		t.Fatalf("stream attempts=%d, want 2", streams)
	}
	if body["object"] != nil {
		t.Fatalf("stream response unexpectedly decoded as JSON: %v", body)
	}
}

func TestConnectionAcceptsPublicCompatibleBaseURL(t *testing.T) {
	env := newTestEnv(t)
	customBaseURL := "https://relay.example.com/compatible/v1"
	status, body, _ := env.requestJSON(t, http.MethodPost, env.console.URL+"/api/v1/connections", map[string]any{
		"provider": "deepseek", "label": "Compatible relay", "api_key": "sk-test-super-secret", "base_url": customBaseURL,
	}, env.mutationHeaders())
	if status != http.StatusCreated {
		t.Fatalf("create custom connection status=%d body=%v", status, body)
	}
	connection, _ := body["connection"].(map[string]any)
	if connection["baseUrl"] != customBaseURL {
		t.Fatalf("unexpected baseUrl %v", connection["baseUrl"])
	}
}

func TestConnectionAcceptsPrivateProviderURLWhenEnabled(t *testing.T) {
	env := newTestEnv(t)
	status, body, _ := env.requestJSON(t, http.MethodPost, env.console.URL+"/api/v1/connections", map[string]any{
		"provider": "local-relay", "label": "Local relay", "api_key": "sk-test-super-secret",
		"base_url": "http://127.0.0.1:46001/v1",
	}, env.mutationHeaders())
	if status != http.StatusCreated {
		t.Fatalf("create private provider status=%d body=%v", status, body)
	}
	connection, _ := body["connection"].(map[string]any)
	if connection["baseUrl"] != "http://127.0.0.1:46001/v1" {
		t.Fatalf("private Base URL was not preserved: %v", connection["baseUrl"])
	}
}

func TestCustomProviderConnectionAndModelRoute(t *testing.T) {
	env := newTestEnv(t)
	status, body, _ := env.requestJSON(t, http.MethodPost, env.console.URL+"/api/v1/connections", map[string]any{
		"provider": "my-relay", "label": "Custom relay", "api_key": "sk-test-super-secret",
		"base_url": "https://relay.example.com/custom/v1",
	}, env.mutationHeaders())
	if status != http.StatusCreated {
		t.Fatalf("create custom provider status=%d body=%v", status, body)
	}
	connection, _ := body["connection"].(map[string]any)
	if connection["provider"] != "my-relay" {
		t.Fatalf("custom provider ID was not preserved: %v", connection)
	}
	enabled, _ := connection["enabledModels"].([]any)
	found := false
	for _, modelID := range enabled {
		if modelID == "my-relay/gpt-5-codex" {
			found = true
		}
	}
	if !found {
		t.Fatalf("custom provider model was not exposed: %v", enabled)
	}

	status, body, _ = env.requestJSON(t, http.MethodGet, env.console.URL+"/api/v1/models", nil, nil)
	if status != http.StatusOK {
		t.Fatalf("list custom models status=%d body=%v", status, body)
	}
	items, _ := body["data"].([]any)
	found = false
	for _, item := range items {
		model, _ := item.(map[string]any)
		if model["id"] == "my-relay/gpt-5-codex" {
			found = true
			if _, exists := model["contextWindow"]; !exists {
				t.Fatalf("numeric context window missing from model catalog: %v", model)
			}
		}
	}
	if !found {
		t.Fatalf("custom provider model missing from catalog: %v", items)
	}

	status, body, raw := env.requestJSON(t, http.MethodPost, env.console.URL+"/api/v1/access-keys", map[string]any{
		"name": "Custom relay key", "allowed_models": []string{"my-relay/gpt-5-codex"},
		"rpm_limit": 60, "concurrency_limit": 2,
	}, env.mutationHeaders())
	if status != http.StatusCreated {
		t.Fatalf("create custom key status=%d body=%v raw=%s", status, body, raw)
	}
	secret, _ := body["secret"].(string)
	status, body, raw, _ = env.gatewayRequest(t, map[string]any{
		"model": "my-relay/gpt-5-codex", "input": "Use the custom model",
	}, secret)
	if status != http.StatusOK || body["model"] != "my-relay/gpt-5-codex" {
		t.Fatalf("custom model response status=%d body=%s", status, raw)
	}
}

func TestMultipleConnectionsAndProvidersCanCoexist(t *testing.T) {
	env := newTestEnv(t)
	connections := []map[string]any{
		{"provider": "openai", "label": "OpenAI primary", "api_key": "sk-test-super-secret", "base_url": "https://api.openai.com/v1"},
		{"provider": "openai", "label": "OpenAI relay", "api_key": "sk-test-super-secret", "base_url": "https://relay.example.com/v1"},
		{"provider": "deepseek", "label": "DeepSeek primary", "api_key": "sk-test-super-secret", "base_url": "https://api.deepseek.com/v1"},
	}
	for _, payload := range connections {
		status, body, _ := env.requestJSON(t, http.MethodPost, env.console.URL+"/api/v1/connections", payload, env.mutationHeaders())
		if status != http.StatusCreated {
			t.Fatalf("create connection status=%d body=%v", status, body)
		}
	}
	status, body, _ := env.requestJSON(t, http.MethodGet, env.console.URL+"/api/v1/connections", nil, nil)
	if status != http.StatusOK {
		t.Fatalf("list connections status=%d body=%v", status, body)
	}
	items, _ := body["data"].([]any)
	if len(items) != 3 {
		t.Fatalf("expected 3 connections, got %d", len(items))
	}
	for _, item := range items {
		connection, _ := item.(map[string]any)
		if connection["provider"] != "openai" {
			continue
		}
		enabled, _ := connection["enabledModels"].([]any)
		enabledIDs := make(map[string]bool, len(enabled))
		for _, modelID := range enabled {
			if value, ok := modelID.(string); ok {
				enabledIDs[value] = true
			}
		}
		if !enabledIDs["openai/gpt-5-codex"] || !enabledIDs["openai/relay-special"] {
			t.Fatalf("expected curated and discovered OpenAI models in connection view, got %v", enabledIDs)
		}
	}
	status, body, _ = env.requestJSON(t, http.MethodGet, env.console.URL+"/api/v1/models", nil, nil)
	if status != http.StatusOK {
		t.Fatalf("list models status=%d body=%v", status, body)
	}
	modelIDs := map[string]bool{}
	modelItems, _ := body["data"].([]any)
	for _, item := range modelItems {
		model, _ := item.(map[string]any)
		if id, ok := model["id"].(string); ok {
			modelIDs[id] = true
		}
	}
	if !modelIDs["openai/gpt-5-codex"] || !modelIDs["deepseek/deepseek-chat"] {
		t.Fatalf("expected models from both providers, got %v", modelIDs)
	}
}

func TestDiscoveredModelBecomesCallable(t *testing.T) {
	env := newTestEnv(t)
	env.createConnection(t)
	status, body, raw := env.requestJSON(t, http.MethodPost, env.console.URL+"/api/v1/access-keys", map[string]any{
		"name": "Relay model", "allowed_models": []string{"openai/relay-special"}, "rpm_limit": 60, "concurrency_limit": 2,
	}, env.mutationHeaders())
	if status != http.StatusCreated {
		t.Fatalf("create key status=%d body=%v raw=%s", status, body, raw)
	}
	secret, _ := body["secret"].(string)
	status, body, raw, _ = env.gatewayRequest(t, map[string]any{"model": "openai/relay-special", "input": "Use the discovered model"}, secret)
	if status != http.StatusOK {
		t.Fatalf("custom model response status=%d body=%s", status, raw)
	}
	if body["model"] != "openai/relay-special" {
		t.Fatalf("unexpected response model %v", body["model"])
	}
}

func TestCSRFAndTenantIsolation(t *testing.T) {
	env := newTestEnv(t)
	env.createConnection(t)

	status, body, _ := env.requestJSON(t, http.MethodPost, env.console.URL+"/api/v1/connections", map[string]any{
		"provider": "openai", "label": "No CSRF", "api_key": "sk-test-super-secret", "base_url": "https://api.openai.com/v1",
	}, map[string]string{"Origin": env.cfg.ConsoleOrigin})
	if status != http.StatusForbidden {
		t.Fatalf("expected CSRF rejection, got %d %v", status, body)
	}

	second := &testEnv{console: env.console, gateway: env.gateway, store: env.store, engine: env.engine, cfg: env.cfg, client: &http.Client{Jar: mustJar(t)}}
	second.registerAndLogin(t, "other@example.com")
	status, _, _ = second.requestJSON(t, http.MethodGet, env.console.URL+"/api/v1/connections/"+env.connectionID, nil, nil)
	if status != http.StatusNotFound {
		t.Fatalf("expected cross-tenant 404, got %d", status)
	}
}

func mustJar(t *testing.T) http.CookieJar {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return jar
}

func TestRPMAndBudgetRejections(t *testing.T) {
	env := newTestEnv(t)
	env.createConnection(t)
	env.createAccessKey(t, 1, 2, nil)
	status, _, raw, _ := env.gatewayRequest(t, map[string]any{"model": "openai/gpt-5-codex", "input": "one"}, env.secret)
	if status != http.StatusOK {
		t.Fatalf("first request status=%d body=%s", status, raw)
	}
	status, body, _, _ := env.gatewayRequest(t, map[string]any{"model": "openai/gpt-5-codex", "input": "two"}, env.secret)
	if status != http.StatusTooManyRequests {
		t.Fatalf("expected rpm 429, got %d %v", status, body)
	}

	budget := int64(0)
	env.createAccessKey(t, 60, 2, &budget)
	status, body, _, _ = env.gatewayRequest(t, map[string]any{"model": "openai/gpt-5-codex", "input": "budget"}, env.secret)
	if status != http.StatusPaymentRequired {
		t.Fatalf("expected budget 402, got %d %v", status, body)
	}
}

func TestAdminCanPriceAndToggleSlashDelimitedModel(t *testing.T) {
	env := newTestEnv(t)
	env.createConnection(t)
	ensureTestAdmin(t, env.store, env.cfg)
	admin := &testEnv{console: env.console, gateway: env.gateway, store: env.store, engine: env.engine, cfg: env.cfg, client: &http.Client{Jar: mustJar(t)}}
	admin.login(t, env.cfg.AdminEmail, env.cfg.AdminPassword)

	target := env.console.URL + "/api/v1/admin/models/" + url.PathEscape("openai/gpt-5-codex")
	status, body, raw := admin.requestJSON(t, http.MethodPatch, target, map[string]any{
		"enabled":                   false,
		"input_price_micros":        1_250_000,
		"output_price_micros":       10_000_000,
		"cached_input_price_micros": 125_000,
	}, admin.mutationHeaders())
	if status != http.StatusOK {
		t.Fatalf("update slash model status=%d body=%s", status, raw)
	}
	model, _ := body["model"].(map[string]any)
	if model["id"] != "openai/gpt-5-codex" {
		t.Fatalf("unexpected updated model %v", model)
	}
	if model["enabled"] != false || model["pricingConfigured"] != true ||
		model["inputPriceMicros"] != float64(1_250_000) {
		t.Fatalf("model update was not persisted: %v", model)
	}

	now := time.Now().UTC()
	platformConnectionID := ids.New("con_")
	if err := env.store.CreateConnection(context.Background(), &store.ProviderConnection{
		ID: platformConnectionID, TenantID: env.tenantID, UserID: env.userID,
		Scope: store.ConnectionScopePlatform, Provider: "openai", Label: "Platform discovery",
		AuthKind: "api_key", BaseURL: "https://api.openai.com/v1", Status: store.ConnectionActive,
		Enabled: true, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := env.store.ReplaceConnectionModels(context.Background(), platformConnectionID, []string{"platform-only"}, now); err != nil {
		t.Fatal(err)
	}
	target = env.console.URL + "/api/v1/admin/models/" + url.PathEscape("openai/platform-only")
	status, body, raw = admin.requestJSON(t, http.MethodPatch, target, map[string]any{
		"input_price_micros": 42,
	}, admin.mutationHeaders())
	if status != http.StatusOK {
		t.Fatalf("update discovered platform model status=%d body=%s", status, raw)
	}
	model, _ = body["model"].(map[string]any)
	if model["id"] != "openai/platform-only" || model["pricingConfigured"] != true {
		t.Fatalf("discovered platform model was not priced: %v", model)
	}
}

func TestAdminModelsHideRoutesAfterLastPlatformChannelIsDeleted(t *testing.T) {
	env := newTestEnv(t)
	ensureTestAdmin(t, env.store, env.cfg)
	admin := &testEnv{console: env.console, gateway: env.gateway, store: env.store, engine: env.engine, cfg: env.cfg, client: &http.Client{Jar: mustJar(t)}}
	admin.login(t, env.cfg.AdminEmail, env.cfg.AdminPassword)

	now := time.Now().UTC()
	connections := []store.ProviderConnection{
		{
			ID: "con_qax_models_test", TenantID: admin.tenantID, UserID: admin.userID,
			Scope: store.ConnectionScopePlatform, Provider: "qax", Label: "Qax",
			AuthKind: "api_key", BaseURL: "https://qax.example/v1", Status: store.ConnectionActive,
			Enabled: true, CreatedAt: now, UpdatedAt: now,
		},
		{
			ID: "con_qinhua_models_test", TenantID: admin.tenantID, UserID: admin.userID,
			Scope: store.ConnectionScopePlatform, Provider: "qinhua", Label: "Qinhua",
			AuthKind: "api_key", BaseURL: "https://qinhua.example/v1", Status: store.ConnectionActive,
			Enabled: true, CreatedAt: now, UpdatedAt: now,
		},
	}
	for index := range connections {
		if err := env.store.CreateConnection(context.Background(), &connections[index]); err != nil {
			t.Fatal(err)
		}
	}
	if err := env.store.ReplaceConnectionModels(context.Background(), connections[0].ID, []string{"deepseek-v4-flash"}, now); err != nil {
		t.Fatal(err)
	}
	if err := env.store.ReplaceConnectionModels(context.Background(), connections[1].ID, []string{"deepseek-v4-flash"}, now); err != nil {
		t.Fatal(err)
	}
	env.store.SeedModelRoutes(
		store.ModelRoute{
			PublicModelID: "qax/deepseek-v4-flash", Provider: "qax", UpstreamModelID: "deepseek-v4-flash",
			DisplayName: "deepseek-v4-flash", Enabled: true, CreatedAt: now, UpdatedAt: now,
		},
		store.ModelRoute{
			PublicModelID: "qinhua/deepseek-v4-flash", Provider: "qinhua", UpstreamModelID: "deepseek-v4-flash",
			DisplayName: "deepseek-v4-flash", Enabled: true, CreatedAt: now, UpdatedAt: now,
		},
	)

	modelIDs := func() map[string]bool {
		t.Helper()
		status, body, raw := admin.requestJSON(t, http.MethodGet, env.console.URL+"/api/v1/admin/models", nil, nil)
		if status != http.StatusOK {
			t.Fatalf("list admin models status=%d body=%s", status, raw)
		}
		result := map[string]bool{}
		items, _ := body["data"].([]any)
		for _, item := range items {
			model, _ := item.(map[string]any)
			if id, ok := model["id"].(string); ok {
				result[id] = true
			}
		}
		return result
	}

	before := modelIDs()
	if !before["qax/deepseek-v4-flash"] || !before["qinhua/deepseek-v4-flash"] {
		t.Fatalf("expected both platform routes before deletion, got %v", before)
	}

	status, body, raw := admin.requestJSON(t, http.MethodDelete,
		env.console.URL+"/api/v1/admin/platform-connections/"+connections[0].ID, nil, admin.mutationHeaders())
	if status != http.StatusOK {
		t.Fatalf("delete platform connection status=%d body=%v raw=%s", status, body, raw)
	}

	after := modelIDs()
	if after["qax/deepseek-v4-flash"] {
		t.Fatalf("qax route remained after its last platform connection was deleted: %v", after)
	}
	if !after["qinhua/deepseek-v4-flash"] {
		t.Fatalf("qinhua route disappeared while its platform connection remains: %v", after)
	}
}

func TestAdminHealthReportsServiceLatencyAndUpstreamReadiness(t *testing.T) {
	env := newTestEnv(t)
	ensureTestAdmin(t, env.store, env.cfg)
	admin := &testEnv{console: env.console, gateway: env.gateway, store: env.store, engine: env.engine, cfg: env.cfg, client: &http.Client{Jar: mustJar(t)}}
	admin.login(t, env.cfg.AdminEmail, env.cfg.AdminPassword)

	now := time.Now().UTC()
	verifiedAt := now.Add(-30 * time.Hour)
	connectionID := ids.New("con_")
	if err := env.store.CreateConnection(context.Background(), &store.ProviderConnection{
		ID: connectionID, TenantID: admin.tenantID, UserID: admin.userID,
		Scope: store.ConnectionScopePlatform, Provider: "openai", Label: "Primary relay",
		AuthKind: "api_key", BaseURL: "https://api.openai.com/v1", Status: store.ConnectionNeedsAttention,
		Enabled: true, RoutingPriority: 20, RoutingWeight: 3, LastVerifiedAt: &verifiedAt,
		LastErrorClass: "provider_auth_failed", CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := env.store.ReplaceConnectionModels(context.Background(), connectionID, []string{"gpt-5-codex"}, now); err != nil {
		t.Fatal(err)
	}

	status, body, raw := admin.requestJSON(t, http.MethodGet, env.console.URL+"/api/v1/admin/health", nil, nil)
	if status != http.StatusOK {
		t.Fatalf("admin health status=%d body=%s", status, raw)
	}
	if body["status"] != "degraded" || body["checked_at"] == nil {
		t.Fatalf("unexpected degraded health response %v", body)
	}
	services, _ := body["services"].([]any)
	if len(services) != 4 {
		t.Fatalf("expected four service probes, got %v", body["services"])
	}
	for _, item := range services {
		service, _ := item.(map[string]any)
		if service["name"] == "" || service["status"] == "" {
			t.Fatalf("invalid service probe %v", service)
		}
		if _, ok := service["latency_ms"].(float64); !ok {
			t.Fatalf("service latency missing from %v", service)
		}
	}
	upstreams, _ := body["upstreams"].([]any)
	if len(upstreams) != 1 {
		t.Fatalf("expected one upstream, got %v", body["upstreams"])
	}
	upstream, _ := upstreams[0].(map[string]any)
	if upstream["id"] != connectionID || upstream["status"] != "action-needed" ||
		upstream["model_count"] != float64(1) || upstream["last_error_class"] != "provider_auth_failed" ||
		upstream["routing_priority"] != float64(20) || upstream["routing_weight"] != float64(3) {
		t.Fatalf("unexpected upstream health %v", upstream)
	}

	if err := env.store.SetConnectionStatus(context.Background(), admin.tenantID, connectionID, store.ConnectionActive, true, &now, "", now); err != nil {
		t.Fatal(err)
	}
	status, body, raw = admin.requestJSON(t, http.MethodGet, env.console.URL+"/api/v1/admin/health", nil, nil)
	if status != http.StatusOK {
		t.Fatalf("healthy admin health status=%d body=%s", status, raw)
	}
	if body["status"] != "ok" {
		t.Fatalf("expected healthy status after recovery, got %v", body)
	}
	upstreams, _ = body["upstreams"].([]any)
	upstream, _ = upstreams[0].(map[string]any)
	if upstream["status"] != "healthy" || upstream["last_error_class"] != nil {
		t.Fatalf("upstream did not recover: %v", upstream)
	}
}

func TestSyntropyIssueDeliveryCanBeRetried(t *testing.T) {
	issues := &fakeSyntropyIssueReporter{
		issueURL: "https://github.com/Ch3nYe/Syntropy/issues/73",
		err:      errors.New("GitHub unavailable"),
	}
	env := newTestEnvBase(t, nil, consoleapi.WithSyntropyIssueReporter(issues))
	env.issues = issues
	env.registerAndLogin(t, "owner@example.com")

	status, _, raw := env.requestJSON(t, http.MethodPost, env.console.URL+"/api/v1/feedback", map[string]any{
		"category": "bug", "message": "Syntropy desktop stops responding after opening a team session.",
		"page_url": "/app/overview",
	}, env.mutationHeaders())
	if status != http.StatusBadGateway {
		t.Fatalf("failed delivery status=%d body=%s", status, raw)
	}
	items, err := env.store.ListFeedback(context.Background(), "", 10)
	if err != nil || len(items) != 1 {
		t.Fatalf("failed delivery not recorded: items=%v err=%v", items, err)
	}
	if items[0].DeliveryStatus != store.FeedbackDeliveryFailed || items[0].DeliveryError == "" {
		t.Fatalf("unexpected failed delivery record %+v", items[0])
	}

	issues.mu.Lock()
	issues.err = nil
	issues.mu.Unlock()
	ensureTestAdmin(t, env.store, env.cfg)
	admin := &testEnv{console: env.console, gateway: env.gateway, store: env.store, engine: env.engine, cfg: env.cfg, client: &http.Client{Jar: mustJar(t)}}
	admin.login(t, env.cfg.AdminEmail, env.cfg.AdminPassword)
	status, body, raw := admin.requestJSON(t, http.MethodPost,
		env.console.URL+"/api/v1/admin/feedback/"+url.PathEscape(items[0].ID)+"/retry", nil, admin.mutationHeaders())
	if status != http.StatusOK {
		t.Fatalf("retry delivery status=%d body=%s", status, raw)
	}
	if body["issue_url"] != "https://github.com/Ch3nYe/Syntropy/issues/73" {
		t.Fatalf("unexpected retry response %v", body)
	}
	retried, err := env.store.GetFeedback(context.Background(), items[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if retried.DeliveryStatus != store.FeedbackDeliveryUploaded || retried.ExternalIssueURL != issues.issueURL {
		t.Fatalf("unexpected retried feedback %+v", retried)
	}
}

func TestAdminCanSuspendUserAndSessionsAreRevoked(t *testing.T) {
	env := newTestEnv(t)
	env.createConnection(t)
	env.createAccessKey(t, 60, 2, nil)
	ensureTestAdmin(t, env.store, env.cfg)
	admin := &testEnv{console: env.console, gateway: env.gateway, store: env.store, engine: env.engine, cfg: env.cfg, client: &http.Client{Jar: mustJar(t)}}
	admin.login(t, env.cfg.AdminEmail, env.cfg.AdminPassword)
	status, body, _ := admin.requestJSON(t, http.MethodPatch, env.console.URL+"/api/v1/admin/users/"+env.userID+"/external-access-keys", map[string]any{"enabled": false}, admin.mutationHeaders())
	if status != http.StatusOK {
		t.Fatalf("disable external access keys status=%d body=%v", status, body)
	}
	status, body, _, _ = env.gatewayRequest(t, map[string]any{"model": "openai/gpt-5-codex", "input": "after external key disable"}, env.secret)
	if status != http.StatusForbidden {
		t.Fatalf("expected disabled external key 403, got %d %v", status, body)
	}
	errorBody, _ := body["error"].(map[string]any)
	if errorBody["code"] != "external_access_keys_disabled" {
		t.Fatalf("unexpected disabled external key response %v", body)
	}
	status, body, _ = admin.requestJSON(t, http.MethodPatch, env.console.URL+"/api/v1/admin/users/"+env.userID+"/external-access-keys", map[string]any{"enabled": true}, admin.mutationHeaders())
	if status != http.StatusOK {
		t.Fatalf("enable external access keys status=%d body=%v", status, body)
	}
	status, body, _ = admin.requestJSON(t, http.MethodPost, env.console.URL+"/api/v1/admin/users/"+env.userID+"/suspend", nil, map[string]string{"Origin": env.cfg.ConsoleOrigin, "X-CSRF-Token": admin.csrf})
	if status != http.StatusOK {
		t.Fatalf("suspend status=%d body=%v", status, body)
	}
	status, body, _, _ = env.gatewayRequest(t, map[string]any{"model": "openai/gpt-5-codex", "input": "after suspend"}, env.secret)
	if status != http.StatusForbidden {
		t.Fatalf("expected suspended 403, got %d %v", status, body)
	}
}

func TestAdminCanGrantAndRevokePlatformAdminRole(t *testing.T) {
	env := newTestEnv(t)
	ensureTestAdmin(t, env.store, env.cfg)
	admin := &testEnv{console: env.console, gateway: env.gateway, store: env.store, engine: env.engine, cfg: env.cfg, client: &http.Client{Jar: mustJar(t)}}
	admin.login(t, env.cfg.AdminEmail, env.cfg.AdminPassword)

	status, body, _ := env.requestJSON(t, http.MethodGet, env.console.URL+"/api/v1/admin/users", nil, nil)
	if status != http.StatusForbidden {
		t.Fatalf("regular user admin access status=%d body=%v", status, body)
	}

	status, body, raw := admin.requestJSON(t, http.MethodPatch,
		env.console.URL+"/api/v1/admin/users/"+env.userID+"/platform-admin",
		map[string]any{"enabled": true}, admin.mutationHeaders())
	if status != http.StatusOK || body["isPlatformAdmin"] != true {
		t.Fatalf("grant platform admin status=%d body=%v raw=%s", status, body, raw)
	}
	target, err := env.store.GetUserByID(context.Background(), env.userID)
	if err != nil || !target.IsPlatformAdmin {
		t.Fatalf("platform admin role was not persisted: target=%+v err=%v", target, err)
	}
	status, body, _ = env.requestJSON(t, http.MethodGet, env.console.URL+"/api/v1/admin/users", nil, nil)
	if status != http.StatusOK {
		t.Fatalf("promoted user admin access status=%d body=%v", status, body)
	}

	status, body, _ = admin.requestJSON(t, http.MethodPatch,
		env.console.URL+"/api/v1/admin/users/"+admin.userID+"/platform-admin",
		map[string]any{"enabled": false}, admin.mutationHeaders())
	if status != http.StatusBadRequest {
		t.Fatalf("self-demotion status=%d body=%v", status, body)
	}
	errorBody, _ := body["error"].(map[string]any)
	if errorBody["code"] != "cannot_remove_own_admin" {
		t.Fatalf("unexpected self-demotion response %v", body)
	}

	status, body, raw = admin.requestJSON(t, http.MethodPatch,
		env.console.URL+"/api/v1/admin/users/"+env.userID+"/platform-admin",
		map[string]any{"enabled": false}, admin.mutationHeaders())
	if status != http.StatusOK || body["isPlatformAdmin"] != false {
		t.Fatalf("revoke platform admin status=%d body=%v raw=%s", status, body, raw)
	}
	status, body, _ = env.requestJSON(t, http.MethodGet, env.console.URL+"/api/v1/admin/users", nil, nil)
	if status != http.StatusForbidden {
		t.Fatalf("demoted user admin access status=%d body=%v", status, body)
	}
}

func TestFeedbackLifecycleAdminLogsAndUserUsage(t *testing.T) {
	env := newTestEnv(t)
	env.createConnection(t)
	env.createAccessKey(t, 60, 2, nil)

	status, body, raw, _ := env.gatewayRequest(t, map[string]any{
		"model": "openai/gpt-5-codex", "input": "feedback usage request", "stream": false,
	}, env.secret)
	if status != http.StatusOK {
		t.Fatalf("gateway request status=%d body=%s", status, raw)
	}

	status, body, raw = env.requestJSON(t, http.MethodPost, env.console.URL+"/api/v1/feedback", map[string]any{
		"category": "experience", "message": "设置访问密钥时希望模型选择控件能更清楚一些。", "page_url": "/app/access-keys",
	}, env.mutationHeaders())
	if status != http.StatusCreated {
		t.Fatalf("create feedback status=%d body=%s", status, raw)
	}
	feedback, _ := body["feedback"].(map[string]any)
	feedbackID, _ := feedback["id"].(string)
	if feedbackID == "" || feedback["status"] != store.FeedbackStatusOpen ||
		feedback["delivery_status"] != store.FeedbackDeliveryUploaded {
		t.Fatalf("unexpected feedback response %v", body)
	}
	if body["issue_url"] != "https://github.com/Ch3nYe/Syntropy/issues/42" {
		t.Fatalf("unexpected issue URL %v", body)
	}
	if len(env.issues.reports) != 1 || env.issues.reports[0].ID != feedbackID ||
		env.issues.reports[0].PageURL != "/app/access-keys" {
		t.Fatalf("unexpected Syntropy report %+v", env.issues.reports)
	}

	status, body, _ = env.requestJSON(t, http.MethodGet, env.console.URL+"/api/v1/admin/feedback", nil, nil)
	if status != http.StatusForbidden {
		t.Fatalf("regular user admin feedback status=%d body=%v", status, body)
	}
	status, body, _ = env.requestJSON(t, http.MethodGet, env.console.URL+"/api/v1/admin/usage?range=30d", nil, nil)
	if status != http.StatusForbidden {
		t.Fatalf("regular user admin usage status=%d body=%v", status, body)
	}

	ensureTestAdmin(t, env.store, env.cfg)
	admin := &testEnv{console: env.console, gateway: env.gateway, store: env.store, engine: env.engine, cfg: env.cfg, client: &http.Client{Jar: mustJar(t)}}
	admin.login(t, env.cfg.AdminEmail, env.cfg.AdminPassword)

	status, body, _ = admin.requestJSON(t, http.MethodGet, env.console.URL+"/api/v1/admin/usage?range=30d&user_limit=20", nil, nil)
	if status != http.StatusOK {
		t.Fatalf("admin usage status=%d body=%v", status, body)
	}
	usageSummary, _ := body["summary"].(map[string]any)
	if usageSummary["requests"] != float64(1) || usageSummary["input_tokens"] != float64(10) {
		t.Fatalf("unexpected admin usage summary %v", usageSummary)
	}
	usageUsers, _ := body["users"].([]any)
	if len(usageUsers) != 1 {
		t.Fatalf("expected one admin usage user, got %v", body)
	}
	usageUser, ok := usageUsers[0].(map[string]any)
	if !ok {
		t.Fatal("admin usage user has invalid shape")
	}
	if usageUser["user_email"] != "owner@example.com" || usageUser["requests"] != float64(1) {
		t.Fatalf("unexpected admin usage user %v", usageUser)
	}
	usageModels, _ := body["models"].([]any)
	usageProviders, _ := body["providers"].([]any)
	if len(usageModels) != 1 || len(usageProviders) != 1 {
		t.Fatalf("expected model and provider breakdowns, got %v", body)
	}

	status, body, _ = admin.requestJSON(t, http.MethodGet, env.console.URL+"/api/v1/admin/feedback?status=open", nil, nil)
	if status != http.StatusOK {
		t.Fatalf("admin feedback status=%d body=%v", status, body)
	}
	items, _ := body["data"].([]any)
	if len(items) != 1 {
		t.Fatalf("expected one feedback item, got %v", body)
	}
	stats, _ := body["stats"].(map[string]any)
	if stats["open_feedback"] != float64(1) || stats["feedback_total"] != float64(1) {
		t.Fatalf("unexpected feedback stats %v", stats)
	}

	status, body, raw = admin.requestJSON(t, http.MethodPost, env.console.URL+"/api/v1/admin/feedback/"+url.PathEscape(feedbackID)+"/status", map[string]any{
		"status": "resolved", "admin_note": "已补充更清楚的模型筛选说明。",
	}, admin.mutationHeaders())
	if status != http.StatusOK {
		t.Fatalf("update feedback status=%d body=%s", status, raw)
	}
	status, body, _ = admin.requestJSON(t, http.MethodGet, env.console.URL+"/api/v1/admin/feedback?status=resolved", nil, nil)
	if status != http.StatusOK {
		t.Fatalf("resolved feedback list status=%d body=%v", status, body)
	}
	items, _ = body["data"].([]any)
	if len(items) != 1 {
		t.Fatalf("expected one resolved feedback, got %v", body)
	}
	resolved, _ := items[0].(map[string]any)
	if resolved["admin_note"] != "已补充更清楚的模型筛选说明。" || resolved["resolved_at"] == nil {
		t.Fatalf("feedback status was not persisted: %v", resolved)
	}

	status, body, _ = admin.requestJSON(t, http.MethodGet, env.console.URL+"/api/v1/admin/request-logs", nil, nil)
	if status != http.StatusOK {
		t.Fatalf("request logs status=%d body=%v", status, body)
	}
	requestLogs, _ := body["data"].([]any)
	if len(requestLogs) != 1 {
		t.Fatalf("expected one request log, got %v", body)
	}
	requestLog, _ := requestLogs[0].(map[string]any)
	if requestLog["user_email"] != "owner@example.com" || requestLog["status_code"] != float64(200) ||
		requestLog["connection_id"] != env.connectionID {
		t.Fatalf("unexpected request log %v", requestLog)
	}

	status, body, _ = admin.requestJSON(t, http.MethodGet, env.console.URL+"/api/v1/admin/request-logs?range=24h&outcome=success&q=gpt-5", nil, nil)
	if status != http.StatusOK {
		t.Fatalf("filtered request logs status=%d body=%v", status, body)
	}
	requestLogs, _ = body["data"].([]any)
	if len(requestLogs) != 1 || body["outcome"] != "success" {
		t.Fatalf("unexpected filtered request logs %v", body)
	}
	status, body, _ = admin.requestJSON(t, http.MethodGet, env.console.URL+"/api/v1/admin/request-logs?range=24h&outcome=errors", nil, nil)
	if status != http.StatusOK {
		t.Fatalf("error request logs status=%d body=%v", status, body)
	}
	requestLogs, _ = body["data"].([]any)
	if len(requestLogs) != 0 {
		t.Fatalf("expected no failed request logs, got %v", body)
	}
	status, _, _ = admin.requestJSON(t, http.MethodGet, env.console.URL+"/api/v1/admin/request-logs?outcome=unsupported", nil, nil)
	if status != http.StatusBadRequest {
		t.Fatalf("invalid request log outcome status=%d", status)
	}

	status, body, _ = admin.requestJSON(t, http.MethodGet, env.console.URL+"/api/v1/admin/users", nil, nil)
	if status != http.StatusOK {
		t.Fatalf("admin users status=%d body=%v", status, body)
	}
	users, _ := body["data"].([]any)
	foundUsage := false
	for _, item := range users {
		user, _ := item.(map[string]any)
		if user["id"] != env.userID {
			continue
		}
		usage, _ := user["usage"].(map[string]any)
		if usage["requests"] == float64(1) && usage["input_tokens"] == float64(10) && usage["output_tokens"] == float64(5) {
			foundUsage = true
		}
	}
	if !foundUsage {
		t.Fatalf("expected user usage in admin user list, got %v", users)
	}
}

func TestChatGPTDeviceLoginCreatesEncryptedConnectionAndGatewayRoute(t *testing.T) {
	var upstreamAuthorization string
	var upstreamAccountID string
	var refreshCalls int
	var recoveryRefreshCalls int
	var responseCalls int
	var upstream *httptest.Server
	upstream = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/accounts/deviceauth/usercode":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"device_auth_id": "device-auth-1", "user_code": "CODE-1234", "interval": 1,
			})
		case "/api/accounts/deviceauth/token":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"authorization_code": "authorization-code-1", "code_verifier": "verifier-1", "code_challenge": "challenge-1",
			})
		case "/oauth/token":
			if strings.Contains(r.Header.Get("Content-Type"), "application/json") {
				var payload map[string]string
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || payload["grant_type"] != "refresh_token" {
					http.Error(w, "unexpected refresh payload", http.StatusBadRequest)
					return
				}
				refreshCalls++
				accessToken := "chatgpt-refreshed-token"
				nextRefreshToken := "chatgpt-rotated-refresh"
				if payload["refresh_reason"] == chatgpt.RefreshReasonRecovery {
					if payload["refresh_token"] != "chatgpt-rotated-refresh" {
						http.Error(w, "unexpected recovery refresh token", http.StatusBadRequest)
						return
					}
					recoveryRefreshCalls++
					accessToken = "chatgpt-recovery-token"
					nextRefreshToken = "chatgpt-recovery-refresh"
				} else if payload["refresh_reason"] != chatgpt.RefreshReasonProactive || payload["refresh_token"] != "chatgpt-refresh-token" {
					http.Error(w, "unexpected proactive refresh payload", http.StatusBadRequest)
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{
					"access_token": accessToken, "refresh_token": nextRefreshToken, "expires_in": 3600,
				})
				return
			}
			if err := r.ParseForm(); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if r.Form.Get("redirect_uri") != upstream.URL+"/deviceauth/callback" {
				http.Error(w, "unexpected redirect URI", http.StatusBadRequest)
				return
			}
			claims, _ := json.Marshal(map[string]any{
				"email": "pro@example.com",
				"https://api.openai.com/auth": map[string]any{
					"chatgpt_account_id": "acct_pro", "chatgpt_plan_type": "pro",
				},
			})
			idToken := "e30." + base64.RawURLEncoding.EncodeToString(claims) + ".sig"
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token": "chatgpt-access-token", "refresh_token": "chatgpt-refresh-token",
				"id_token": idToken, "expires_in": 120,
			})
		case "/backend-api/codex/models":
			upstreamAuthorization = r.Header.Get("Authorization")
			upstreamAccountID = r.Header.Get("ChatGPT-Account-Id")
			_ = json.NewEncoder(w).Encode(map[string]any{"models": []map[string]string{{"slug": "gpt-5.6-sol"}}})
		case "/backend-api/codex/responses":
			responseCalls++
			if responseCalls == 1 {
				http.Error(w, "expired access token", http.StatusUnauthorized)
				return
			}
			upstreamAuthorization = r.Header.Get("Authorization")
			upstreamAccountID = r.Header.Get("ChatGPT-Account-Id")
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte("event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_chatgpt\",\"object\":\"response\",\"status\":\"completed\",\"model\":\"gpt-5.6-sol\",\"output\":[{\"id\":\"msg_1\",\"type\":\"message\",\"status\":\"completed\",\"role\":\"assistant\",\"content\":[{\"type\":\"output_text\",\"text\":\"hello from ChatGPT\",\"annotations\":[]}]}],\"usage\":{\"input_tokens\":4,\"output_tokens\":3,\"total_tokens\":7}}}\n\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	oauthConfig := chatgpt.OAuthConfig{
		ClientID: "codex-device-client", DeviceCode: upstream.URL + "/api/accounts/deviceauth/usercode",
		DeviceToken: upstream.URL + "/api/accounts/deviceauth/token", DeviceVerify: upstream.URL + "/codex/device",
		DeviceRedirectURI: upstream.URL + "/deviceauth/callback", Token: upstream.URL + "/oauth/token",
		HTTPClient: upstream.Client(),
	}
	chatGPTEngine := chatgpt.NewEngine(upstream.URL+"/backend-api", time.Minute)
	env := newTestEnvBaseWithRuntime(t, nil, testRuntimeOptions{
		ConnectionOptions: []connections.Option{
			connections.WithChatGPTEngine(chatGPTEngine),
			connections.WithChatGPTOAuth(oauthConfig),
		},
		GatewayOptions: []gateway.Option{
			gateway.WithChatGPTEngine(chatGPTEngine),
			gateway.WithChatGPTOAuth(oauthConfig),
		},
	}, consoleapi.WithChatGPTLoginOAuth(oauthConfig))
	env.registerAndLogin(t, "chatgpt-owner@example.com")

	status, body, raw := env.requestJSON(t, http.MethodPost, env.console.URL+"/api/v1/connections/chatgpt/device", nil, env.mutationHeaders())
	if status != http.StatusCreated {
		t.Fatalf("start ChatGPT login status=%d body=%s", status, raw)
	}
	loginID, _ := body["login_id"].(string)
	if loginID == "" || body["user_code"] != "CODE-1234" || body["verification_uri"] != upstream.URL+"/codex/device" {
		t.Fatalf("unexpected login challenge %v", body)
	}
	status, body, raw = env.requestJSON(t, http.MethodGet, env.console.URL+"/api/v1/connections/chatgpt/device/"+url.PathEscape(loginID), nil, nil)
	if status != http.StatusOK || body["status"] != "complete" {
		t.Fatalf("complete ChatGPT login status=%d body=%s", status, raw)
	}
	connection, _ := body["connection"].(map[string]any)
	connectionID, _ := connection["id"].(string)
	if connectionID == "" || connection["provider"] != chatgpt.AuthKind || connection["authKind"] != chatgpt.AuthKind {
		t.Fatalf("unexpected ChatGPT connection %v", connection)
	}
	persisted, err := env.store.GetConnection(context.Background(), env.tenantID, connectionID)
	if err != nil {
		t.Fatal(err)
	}
	if persisted.AuthKind != chatgpt.AuthKind || len(persisted.EncryptedSecret) == 0 ||
		strings.Contains(string(persisted.EncryptedSecret), "chatgpt-access-token") {
		t.Fatalf("ChatGPT credentials were not encrypted at rest: %+v", persisted)
	}

	status, body, raw = env.requestJSON(t, http.MethodPost, env.console.URL+"/api/v1/connections/chatgpt/device", map[string]any{
		"connection_id": connectionID,
	}, env.mutationHeaders())
	if status != http.StatusCreated {
		t.Fatalf("start ChatGPT reauthorization status=%d body=%s", status, raw)
	}
	reauthLoginID, _ := body["login_id"].(string)
	status, body, raw = env.requestJSON(t, http.MethodGet, env.console.URL+"/api/v1/connections/chatgpt/device/"+url.PathEscape(reauthLoginID), nil, nil)
	if status != http.StatusOK || body["status"] != "complete" {
		t.Fatalf("complete ChatGPT reauthorization status=%d body=%s", status, raw)
	}
	reauthorized, _ := body["connection"].(map[string]any)
	if reauthorized["id"] != connectionID {
		t.Fatalf("reauthorization replaced the connection: %v", reauthorized)
	}

	ensureTestAdmin(t, env.store, env.cfg)
	admin := &testEnv{
		console: env.console, gateway: env.gateway, store: env.store, engine: env.engine,
		cfg: env.cfg, client: &http.Client{Jar: mustJar(t)},
	}
	admin.login(t, env.cfg.AdminEmail, env.cfg.AdminPassword)
	status, body, raw = admin.requestJSON(t, http.MethodPost,
		env.console.URL+"/api/v1/admin/platform-connections/chatgpt/device", nil, admin.mutationHeaders())
	if status != http.StatusCreated {
		t.Fatalf("start platform ChatGPT login status=%d body=%s", status, raw)
	}
	platformLoginID, _ := body["login_id"].(string)
	status, body, raw = admin.requestJSON(t, http.MethodGet,
		env.console.URL+"/api/v1/connections/chatgpt/device/"+url.PathEscape(platformLoginID), nil, nil)
	if status != http.StatusOK || body["status"] != "complete" {
		t.Fatalf("complete platform ChatGPT login status=%d body=%s", status, raw)
	}
	platformConnection, _ := body["connection"].(map[string]any)
	platformConnectionID, _ := platformConnection["id"].(string)
	persistedPlatform, err := env.store.GetConnection(context.Background(), admin.tenantID, platformConnectionID)
	if err != nil || persistedPlatform.Scope != store.ConnectionScopePlatform {
		t.Fatalf("platform ChatGPT connection was not persisted: %+v err=%v", persistedPlatform, err)
	}

	status, body, raw = env.requestJSON(t, http.MethodPost, env.console.URL+"/api/v1/access-keys", map[string]any{
		"name": "ChatGPT Codex", "allowed_models": []string{"chatgpt/gpt-5.6-sol"},
		"rpm_limit": 60, "concurrency_limit": 2,
	}, env.mutationHeaders())
	if status != http.StatusCreated {
		t.Fatalf("create access key status=%d body=%s", status, raw)
	}
	accessKey, _ := body["secret"].(string)
	status, body, raw, _ = env.gatewayRequest(t, map[string]any{
		"model": "chatgpt/gpt-5.6-sol", "input": "Reply with hello", "stream": false,
	}, accessKey)
	if status != http.StatusOK {
		t.Fatalf("ChatGPT gateway status=%d body=%s", status, raw)
	}
	if body["model"] != "chatgpt/gpt-5.6-sol" || !strings.Contains(raw, "hello from ChatGPT") {
		t.Fatalf("unexpected ChatGPT gateway response %s", raw)
	}
	if refreshCalls != 2 || recoveryRefreshCalls != 1 || responseCalls != 2 {
		t.Fatalf("refresh calls=%d recovery=%d response attempts=%d", refreshCalls, recoveryRefreshCalls, responseCalls)
	}
	if upstreamAuthorization != "Bearer chatgpt-recovery-token" || upstreamAccountID != "acct_pro" {
		t.Fatalf("upstream auth=%q account=%q", upstreamAuthorization, upstreamAccountID)
	}
}

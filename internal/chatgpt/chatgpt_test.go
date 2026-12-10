package chatgpt

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/syntropy/model-gateway/internal/providerengine"
)

func base64URL(value string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(value))
}

func TestParseCredentialsAndIdentity(t *testing.T) {
	claims := map[string]any{
		"email": "pro@example.com",
		"https://api.openai.com/auth": map[string]any{
			"chatgpt_account_id": "acc_pro", "chatgpt_plan_type": "pro",
		},
	}
	rawClaims, _ := json.Marshal(claims)
	token := "e30." + base64URL(string(rawClaims)) + ".sig"
	raw, _ := json.Marshal(map[string]any{
		"access_token": token, "refresh_token": "refresh", "expires_at": "2030-01-01T00:00:00Z",
	})
	creds, err := ParseCredentials(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	identity, err := IdentityFromIDToken(token)
	if err != nil {
		t.Fatal(err)
	}
	if identity.AccountID != "acc_pro" || identity.Plan != "Pro" || identity.Email != "pro@example.com" {
		t.Fatalf("unexpected identity: %+v", identity)
	}
	if creds.ExpiredSoon(time.Now(), time.Minute) {
		t.Fatal("future credential reported expired")
	}
}

func TestModelsAndResponsesUseChatGPTHeaders(t *testing.T) {
	var seenAuth, seenAccount, seenOriginator, seenSession string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenAuth = r.Header.Get("Authorization")
		seenAccount = r.Header.Get("ChatGPT-Account-Id")
		seenOriginator = r.Header.Get("Originator")
		seenSession = r.Header.Get("session-id")
		switch r.URL.Path {
		case "/backend-api/codex/models":
			_ = json.NewEncoder(w).Encode(map[string]any{"models": []map[string]string{{"slug": "gpt-5.6-sol"}}})
		case "/backend-api/codex/responses":
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte("event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_1\",\"model\":\"upstream\",\"usage\":{\"input_tokens\":3,\"output_tokens\":2}}}\n\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	engine := NewEngine(server.URL+"/backend-api", time.Minute)
	credentials := Credentials{AccessToken: "token", AccountID: "acc", ExpiresAt: time.Now().Add(time.Hour)}
	encoded, _ := credentials.Encode()
	models, err := engine.Models(context.Background(), providerengine.Credential{APIKey: encoded, Model: "gpt-5.6-sol", Provider: "chatgpt", AuthKind: AuthKind})
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 1 || models[0] != "gpt-5.6-sol" {
		t.Fatalf("models=%v", models)
	}
	result, err := engine.Responses(context.Background(), providerengine.Credential{APIKey: encoded, Model: "gpt-5.6-sol", Provider: "chatgpt", AuthKind: AuthKind, RequestID: "req_chatgpt_test"}, json.RawMessage(`{"model":"public","input":"hi"}`), "openai/gpt-5.6-sol")
	if err != nil {
		t.Fatal(err)
	}
	if seenAuth != "Bearer token" || seenAccount != "acc" {
		t.Fatalf("auth=%q account=%q", seenAuth, seenAccount)
	}
	if seenOriginator != toolOriginator || seenSession != "req_chatgpt_test" {
		t.Fatalf("originator=%q session=%q", seenOriginator, seenSession)
	}
	if !strings.Contains(string(result.Body), "openai/gpt-5.6-sol") {
		t.Fatalf("model not rewritten: %s", result.Body)
	}
}

func TestRefreshUsesJSONAndCoalescesConcurrentCalls(t *testing.T) {
	var calls atomic.Int32
	var mu sync.Mutex
	var contentType string
	var payload map[string]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		mu.Lock()
		contentType = r.Header.Get("Content-Type")
		body, _ := io.ReadAll(r.Body)
		payload = nil
		_ = json.Unmarshal(body, &payload)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"refreshed-access","refresh_token":"rotated-refresh","expires_in":3600}`))
	}))
	defer server.Close()
	config := OAuthConfig{ClientID: "codex-client", Token: server.URL, HTTPClient: server.Client()}
	current := Credentials{AccessToken: "old-access", RefreshToken: "old-refresh", ExpiresAt: time.Now().Add(-time.Hour)}

	const workers = 8
	results := make(chan Credentials, workers)
	errors := make(chan error, workers)
	var group sync.WaitGroup
	for range workers {
		group.Add(1)
		go func() {
			defer group.Done()
			credentials, err := Refresh(context.Background(), config, current)
			if err != nil {
				errors <- err
				return
			}
			results <- credentials
		}()
	}
	group.Wait()
	close(results)
	close(errors)
	for err := range errors {
		t.Fatal(err)
	}
	for credentials := range results {
		if credentials.AccessToken != "refreshed-access" || credentials.RefreshToken != "rotated-refresh" {
			t.Fatalf("unexpected refreshed credentials: %+v", credentials)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("refresh endpoint called %d times, want 1", calls.Load())
	}
	mu.Lock()
	defer mu.Unlock()
	if contentType != "application/json" {
		t.Fatalf("content type=%q, want application/json", contentType)
	}
	if payload["grant_type"] != "refresh_token" || payload["refresh_token"] != "old-refresh" ||
		payload["refresh_reason"] != RefreshReasonProactive || payload["scope"] != "" {
		t.Fatalf("unexpected refresh payload: %#v", payload)
	}
}

func TestDeviceFlowUsesConfiguredEndpoints(t *testing.T) {
	config := OAuthConfig{
		ClientID: "device-client", DeviceCode: "http://placeholder/device/usercode",
		DeviceToken: "http://placeholder/device/token", DeviceRedirectURI: "http://placeholder/deviceauth/callback",
		Token: "http://placeholder/oauth/token",
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/device/usercode":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"device_auth_id": "device-1", "usercode": "CODE-1234", "interval": "1",
			})
		case "/device/token":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"authorization_code": "code-1", "code_verifier": "verifier-1", "code_challenge": "challenge-1",
			})
		case "/oauth/token":
			if err := r.ParseForm(); err != nil {
				t.Fatal(err)
			}
			if r.Form.Get("code") != "code-1" || r.Form.Get("code_verifier") != "verifier-1" ||
				r.Form.Get("redirect_uri") != "http://placeholder/deviceauth/callback" {
				t.Fatalf("unexpected token form: %#v", r.Form)
			}
			claims := map[string]any{
				"email": "pro@example.com",
				"https://api.openai.com/auth": map[string]any{
					"chatgpt_account_id": "acct_pro", "chatgpt_plan_type": "pro",
				},
			}
			rawClaims, _ := json.Marshal(claims)
			idToken := "e30." + base64URL(string(rawClaims)) + ".sig"
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token": "access-1", "refresh_token": "refresh-1", "id_token": idToken, "expires_in": 3600,
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	config.DeviceCode = server.URL + "/device/usercode"
	config.DeviceToken = server.URL + "/device/token"
	config.Token = server.URL + "/oauth/token"
	config.HTTPClient = server.Client()

	device, err := StartDevice(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	if device.UserCode != "CODE-1234" || device.Interval != time.Second {
		t.Fatalf("unexpected device challenge: %+v", device)
	}
	credentials, err := PollDevice(context.Background(), config, device)
	if err != nil {
		t.Fatal(err)
	}
	if credentials.Email != "pro@example.com" || credentials.Plan != "Pro" || credentials.AccountID != "acct_pro" {
		t.Fatalf("unexpected device credentials: %+v", credentials)
	}
	if _, err := url.ParseRequestURI(config.DeviceRedirectURI); err != nil {
		t.Fatal(err)
	}
}

func TestDeviceFlowReportsUnsupportedRegion(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":{"code":"unsupported_country_region_territory","message":"Country, region, or territory not supported"}}`))
	}))
	defer server.Close()
	_, err := StartDevice(context.Background(), OAuthConfig{
		ClientID: "device-client", DeviceCode: server.URL, HTTPClient: server.Client(),
	})
	if !errors.Is(err, ErrRegionNotSupported) {
		t.Fatalf("StartDevice error=%v, want ErrRegionNotSupported", err)
	}
}

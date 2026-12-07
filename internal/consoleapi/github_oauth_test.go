package consoleapi_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/syntropy/model-gateway/internal/config"
	"github.com/syntropy/model-gateway/internal/consoleapi"
	"github.com/syntropy/model-gateway/internal/oauth"
)

type fakeGitHubProvider struct {
	mu      sync.Mutex
	state   string
	code    string
	account oauth.Account
	err     error
}

func (f *fakeGitHubProvider) AuthorizationURL(state string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.state = state
	return "https://github.test/login/oauth/authorize?state=" + url.QueryEscape(state)
}

func (f *fakeGitHubProvider) FetchAccount(_ context.Context, code string) (oauth.Account, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.code = code
	return f.account, f.err
}

func (f *fakeGitHubProvider) stateValue() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.state
}

func configureGitHubOAuth(cfg *config.Config, allowSignup bool) {
	cfg.GitHubOAuthClientID = "test-client-id"
	cfg.GitHubOAuthClientSecret = "test-client-secret"
	cfg.GitHubOAuthAllowSignup = allowSignup
}

func newGitHubTestClient(env *testEnv) *http.Client {
	return &http.Client{
		Jar: env.client.Jar,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func beginGitHubOAuth(t *testing.T, env *testEnv, provider *fakeGitHubProvider) string {
	t.Helper()
	client := newGitHubTestClient(env)
	resp, err := client.Get(env.console.URL + "/api/v1/auth/github/start")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("start status=%d", resp.StatusCode)
	}
	location, err := url.Parse(resp.Header.Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	if location.Host != "github.test" || location.Query().Get("state") == "" {
		t.Fatalf("unexpected authorization redirect %s", location)
	}
	setCookie := strings.Join(resp.Header.Values("Set-Cookie"), "\n")
	if !strings.Contains(setCookie, "syntropy_oauth_state_github=") || !strings.Contains(setCookie, "HttpOnly") || !strings.Contains(setCookie, "SameSite=Lax") {
		t.Fatalf("OAuth state cookie is missing protections: %s", setCookie)
	}
	if provider.stateValue() != location.Query().Get("state") {
		t.Fatal("OAuth provider state does not match redirect state")
	}
	return location.Query().Get("state")
}

func callbackGitHubOAuth(t *testing.T, env *testEnv, state, code string) *http.Response {
	t.Helper()
	client := newGitHubTestClient(env)
	resp, err := client.Get(env.console.URL + "/api/v1/auth/github/callback?state=" + url.QueryEscape(state) + "&code=" + url.QueryEscape(code))
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestGitHubOAuthCreatesUserAndSession(t *testing.T) {
	provider := &fakeGitHubProvider{account: oauth.Account{
		Subject: "12345", Login: "octocat", DisplayName: "Octo Cat", Email: "octo@example.com",
	}}
	env := newTestEnvBase(t, func(cfg *config.Config) { configureGitHubOAuth(cfg, true) }, consoleapi.WithGitHubOAuthProvider(provider))

	status, configBody, _ := env.requestJSON(t, http.MethodGet, env.console.URL+"/api/v1/public/config", nil, nil)
	if status != http.StatusOK || configBody["github_oauth_enabled"] != true {
		t.Fatalf("GitHub OAuth public config missing, status=%d body=%v", status, configBody)
	}
	state := beginGitHubOAuth(t, env, provider)
	resp := callbackGitHubOAuth(t, env, state, "authorization-code")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/app/overview" {
		t.Fatalf("callback status=%d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	if provider.code != "authorization-code" {
		t.Fatalf("provider received code %q", provider.code)
	}
	status, session, _ := env.requestJSON(t, http.MethodGet, env.console.URL+"/api/v1/session", nil, nil)
	if status != http.StatusOK {
		t.Fatalf("session status=%d body=%v", status, session)
	}
	user, _ := session["user"].(map[string]any)
	if user["email"] != "octo@example.com" || user["displayName"] != "Octo Cat" {
		t.Fatalf("unexpected OAuth user %v", user)
	}
	if user["emailVerifiedAt"] == nil {
		t.Fatal("OAuth signup must mark the verified provider email without a verification email")
	}
	identity, err := env.store.GetExternalIdentity(context.Background(), oauth.ProviderGitHub, "12345")
	if err != nil {
		t.Fatal(err)
	}
	if identity.UserID != user["id"] || identity.Email != "octo@example.com" || identity.Login != "octocat" {
		t.Fatalf("unexpected external identity %+v", identity)
	}
}

func TestGitHubOAuthLinksExistingEmail(t *testing.T) {
	provider := &fakeGitHubProvider{account: oauth.Account{
		Subject: "98765", Login: "owner-gh", DisplayName: "Owner GitHub", Email: "owner@example.com",
	}}
	env := newTestEnvBase(t, func(cfg *config.Config) { configureGitHubOAuth(cfg, false) }, consoleapi.WithGitHubOAuthProvider(provider))
	env.registerAndLogin(t, "owner@example.com")
	existingUserID := env.userID
	state := beginGitHubOAuth(t, env, provider)
	resp := callbackGitHubOAuth(t, env, state, "link-code")
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/app/overview" {
		t.Fatalf("callback status=%d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	status, session, _ := env.requestJSON(t, http.MethodGet, env.console.URL+"/api/v1/session", nil, nil)
	if status != http.StatusOK {
		t.Fatalf("session status=%d body=%v", status, session)
	}
	user, _ := session["user"].(map[string]any)
	if user["id"] != existingUserID {
		t.Fatalf("OAuth login created a different user: %v", user)
	}
}

func TestGitHubOAuthBlocksUnknownUserWhenSignupDisabled(t *testing.T) {
	provider := &fakeGitHubProvider{account: oauth.Account{
		Subject: "55555", Login: "unknown", DisplayName: "Unknown", Email: "unknown@example.com",
	}}
	env := newTestEnvBase(t, func(cfg *config.Config) { configureGitHubOAuth(cfg, false) }, consoleapi.WithGitHubOAuthProvider(provider))
	state := beginGitHubOAuth(t, env, provider)
	resp := callbackGitHubOAuth(t, env, state, "blocked-code")
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/login?oauth_error=github_signup_disabled" {
		t.Fatalf("callback status=%d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	status, _, _ := env.requestJSON(t, http.MethodGet, env.console.URL+"/api/v1/session", nil, nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("expected unauthenticated session, got %d", status)
	}
}

func TestGitHubOAuthRejectsInvalidState(t *testing.T) {
	provider := &fakeGitHubProvider{account: oauth.Account{Subject: "1", Login: "octocat", Email: "octo@example.com"}}
	env := newTestEnvBase(t, func(cfg *config.Config) { configureGitHubOAuth(cfg, true) }, consoleapi.WithGitHubOAuthProvider(provider))
	resp := callbackGitHubOAuth(t, env, "not-bound", "authorization-code")
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/login?oauth_error=oauth_state_invalid" {
		t.Fatalf("callback status=%d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
}
func configureGoogleOAuth(cfg *config.Config, allowSignup bool) {
	cfg.GoogleOAuthClientID = "test-google-client-id"
	cfg.GoogleOAuthClientSecret = "test-google-client-secret"
	cfg.GoogleOAuthAllowSignup = allowSignup
}

func beginGoogleOAuth(t *testing.T, env *testEnv, provider *fakeGitHubProvider) string {
	t.Helper()
	client := newGitHubTestClient(env)
	resp, err := client.Get(env.console.URL + "/api/v1/auth/google/start")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("start status=%d", resp.StatusCode)
	}
	location, err := url.Parse(resp.Header.Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	if location.Host != "github.test" || location.Query().Get("state") == "" {
		t.Fatalf("unexpected authorization redirect %s", location)
	}
	setCookie := strings.Join(resp.Header.Values("Set-Cookie"), "\n")
	if !strings.Contains(setCookie, "syntropy_oauth_state_google=") || !strings.Contains(setCookie, "HttpOnly") || !strings.Contains(setCookie, "SameSite=Lax") {
		t.Fatalf("Google OAuth state cookie is missing protections: %s", setCookie)
	}
	if provider.stateValue() != location.Query().Get("state") {
		t.Fatal("Google OAuth provider state does not match redirect state")
	}
	return location.Query().Get("state")
}

func callbackGoogleOAuth(t *testing.T, env *testEnv, state, code string) *http.Response {
	t.Helper()
	client := newGitHubTestClient(env)
	resp, err := client.Get(env.console.URL + "/api/v1/auth/google/callback?state=" + url.QueryEscape(state) + "&code=" + url.QueryEscape(code))
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestGoogleOAuthCreatesUserAndSession(t *testing.T) {
	provider := &fakeGitHubProvider{account: oauth.Account{
		Subject: "google-12345", Login: "person@example.com", DisplayName: "Google Person", Email: "person@example.com",
	}}
	env := newTestEnvBase(t, func(cfg *config.Config) { configureGoogleOAuth(cfg, true) }, consoleapi.WithGoogleOAuthProvider(provider))

	status, configBody, _ := env.requestJSON(t, http.MethodGet, env.console.URL+"/api/v1/public/config", nil, nil)
	if status != http.StatusOK || configBody["google_oauth_enabled"] != true || configBody["google_oauth_signup_enabled"] != true {
		t.Fatalf("Google OAuth public config missing, status=%d body=%v", status, configBody)
	}
	state := beginGoogleOAuth(t, env, provider)
	resp := callbackGoogleOAuth(t, env, state, "google-authorization-code")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/app/overview" {
		t.Fatalf("callback status=%d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	status, session, _ := env.requestJSON(t, http.MethodGet, env.console.URL+"/api/v1/session", nil, nil)
	if status != http.StatusOK {
		t.Fatalf("session status=%d body=%v", status, session)
	}
	user, _ := session["user"].(map[string]any)
	if user["email"] != "person@example.com" || user["displayName"] != "Google Person" {
		t.Fatalf("unexpected Google OAuth user %v", user)
	}
	if user["emailVerifiedAt"] == nil {
		t.Fatal("Google OAuth signup must mark the verified provider email without a verification email")
	}
	identity, err := env.store.GetExternalIdentity(context.Background(), oauth.ProviderGoogle, "google-12345")
	if err != nil {
		t.Fatal(err)
	}
	if identity.Email != "person@example.com" {
		t.Fatalf("unexpected Google external identity %+v", identity)
	}
}

func TestGoogleOAuthBlocksUnknownUserWhenSignupDisabled(t *testing.T) {
	provider := &fakeGitHubProvider{account: oauth.Account{
		Subject: "google-blocked", Login: "blocked@example.com", DisplayName: "Blocked", Email: "blocked@example.com",
	}}
	env := newTestEnvBase(t, func(cfg *config.Config) { configureGoogleOAuth(cfg, false) }, consoleapi.WithGoogleOAuthProvider(provider))
	state := beginGoogleOAuth(t, env, provider)
	resp := callbackGoogleOAuth(t, env, state, "blocked-code")
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/login?oauth_error=google_signup_disabled" {
		t.Fatalf("callback status=%d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
}

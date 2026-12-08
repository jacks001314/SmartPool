package consoleapi_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/syntropy/model-gateway/internal/config"
	"github.com/syntropy/model-gateway/internal/consoleapi"
	"github.com/syntropy/model-gateway/internal/oauth"
)

func configureLanxinOAuth(cfg *config.Config, allowSignup bool) {
	cfg.LanxinOAuthAppID = "test-lanxin-app"
	cfg.LanxinOAuthAppSecret = "test-lanxin-secret"
	cfg.LanxinOAuthAuthorizeURL = "https://github.test/oauth2/authorize"
	cfg.LanxinOAuthAPIBaseURL = "https://github.test/open/apigw"
	cfg.LanxinOAuthAllowSignup = allowSignup
}

func beginLanxinOAuth(t *testing.T, env *testEnv, provider *fakeGitHubProvider) string {
	t.Helper()
	client := newGitHubTestClient(env)
	resp, err := client.Get(env.console.URL + "/api/v1/auth/lanxin/start")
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
	if !strings.Contains(setCookie, "syntropy_oauth_state_lanxin=") || !strings.Contains(setCookie, "HttpOnly") || !strings.Contains(setCookie, "SameSite=Lax") {
		t.Fatalf("Lanxin OAuth state cookie is missing protections: %s", setCookie)
	}
	if provider.stateValue() != location.Query().Get("state") {
		t.Fatal("Lanxin OAuth provider state does not match redirect state")
	}
	return location.Query().Get("state")
}

func callbackLanxinOAuth(t *testing.T, env *testEnv, state, code string) *http.Response {
	t.Helper()
	client := newGitHubTestClient(env)
	resp, err := client.Get(env.console.URL + "/api/v1/auth/lanxin/callback?state=" + url.QueryEscape(state) + "&code=" + url.QueryEscape(code))
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestLanxinOAuthCreatesUserAndSession(t *testing.T) {
	provider := &fakeGitHubProvider{account: oauth.Account{
		Subject: "524-abc", Login: "zhangsan", DisplayName: "张三", Email: "zhangsan@example.com",
	}}
	env := newTestEnvBase(t, func(cfg *config.Config) { configureLanxinOAuth(cfg, true) }, consoleapi.WithLanxinOAuthProvider(provider))

	status, configBody, _ := env.requestJSON(t, http.MethodGet, env.console.URL+"/api/v1/public/config", nil, nil)
	if status != http.StatusOK || configBody["lanxin_oauth_enabled"] != true || configBody["lanxin_oauth_signup_enabled"] != true {
		t.Fatalf("Lanxin OAuth public config missing, status=%d body=%v", status, configBody)
	}
	state := beginLanxinOAuth(t, env, provider)
	resp := callbackLanxinOAuth(t, env, state, "scan-authorization-code")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/app/overview" {
		t.Fatalf("callback status=%d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	status, session, _ := env.requestJSON(t, http.MethodGet, env.console.URL+"/api/v1/session", nil, nil)
	if status != http.StatusOK {
		t.Fatalf("session status=%d body=%v", status, session)
	}
	user, _ := session["user"].(map[string]any)
	if user["email"] != "zhangsan@example.com" || user["displayName"] != "张三" || user["emailVerifiedAt"] == nil {
		t.Fatalf("unexpected Lanxin OAuth user %v", user)
	}
	identity, err := env.store.GetExternalIdentity(context.Background(), oauth.ProviderLanxin, "524-abc")
	if err != nil {
		t.Fatal(err)
	}
	if identity.Email != "zhangsan@example.com" || identity.Login != "zhangsan" {
		t.Fatalf("unexpected Lanxin external identity %+v", identity)
	}
}

func TestLanxinOAuthLinksExistingEmail(t *testing.T) {
	provider := &fakeGitHubProvider{account: oauth.Account{
		Subject: "524-owner", Login: "owner-lx", DisplayName: "Owner Lanxin", Email: "owner@example.com",
	}}
	env := newTestEnvBase(t, func(cfg *config.Config) { configureLanxinOAuth(cfg, false) }, consoleapi.WithLanxinOAuthProvider(provider))
	env.registerAndLogin(t, "owner@example.com")
	existingUserID := env.userID
	state := beginLanxinOAuth(t, env, provider)
	resp := callbackLanxinOAuth(t, env, state, "link-code")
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
		t.Fatalf("Lanxin OAuth login created a different user: %v", user)
	}
}

func TestLanxinOAuthBlocksUnknownUserWhenSignupDisabled(t *testing.T) {
	provider := &fakeGitHubProvider{account: oauth.Account{
		Subject: "524-unknown", Login: "unknown", DisplayName: "Unknown", Email: "unknown@example.com",
	}}
	env := newTestEnvBase(t, func(cfg *config.Config) { configureLanxinOAuth(cfg, false) }, consoleapi.WithLanxinOAuthProvider(provider))
	state := beginLanxinOAuth(t, env, provider)
	resp := callbackLanxinOAuth(t, env, state, "blocked-code")
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/login?oauth_error=lanxin_signup_disabled" {
		t.Fatalf("callback status=%d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
}

func TestLanxinOAuthRejectsDeniedAuthorization(t *testing.T) {
	provider := &fakeGitHubProvider{account: oauth.Account{Subject: "524-denied", Email: "denied@example.com"}}
	env := newTestEnvBase(t, func(cfg *config.Config) { configureLanxinOAuth(cfg, true) }, consoleapi.WithLanxinOAuthProvider(provider))
	state := beginLanxinOAuth(t, env, provider)
	client := newGitHubTestClient(env)
	resp, err := client.Get(env.console.URL + "/api/v1/auth/lanxin/callback?state=" + url.QueryEscape(state) + "&error=access_denied")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/login?oauth_error=lanxin_access_denied" {
		t.Fatalf("callback status=%d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
}

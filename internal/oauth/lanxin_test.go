package oauth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

type failingRoundTripper struct{}

func (failingRoundTripper) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("dial failed")
}

func TestLanxinAuthorizationAndAccount(t *testing.T) {
	t.Parallel()
	var tokenCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/apptoken/create":
			tokenCalls.Add(1)
			if r.URL.Query().Get("appid") != "org-app" || r.URL.Query().Get("secret") != "app-secret" || r.URL.Query().Get("grant_type") != "client_credential" {
				t.Errorf("unexpected app token query %s", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{"errCode":0,"errMsg":"ok","data":{"appToken":"app-token","expiresIn":7200}}`))
		case "/v1/usertoken/create":
			if r.URL.Query().Get("app_token") != "app-token" || r.URL.Query().Get("grant_type") != "authorization_code" || r.URL.Query().Get("code") != "scan-code" {
				t.Errorf("unexpected user token query %s", r.URL.RawQuery)
			}
			if r.URL.Query().Get("redirect_uri") != "https://console.example.com/api/v1/auth/lanxin/callback" {
				t.Errorf("unexpected redirect uri %q", r.URL.Query().Get("redirect_uri"))
			}
			_, _ = w.Write([]byte(`{"errCode":0,"errMsg":"ok","data":{"userToken":"user-token","staffId":"524-abc","state":"bound"}}`))
		case "/v1/users/fetch":
			if r.URL.Query().Get("app_token") != "app-token" || r.URL.Query().Get("user_token") != "user-token" {
				t.Errorf("unexpected profile query %s", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{"errCode":0,"errMsg":"ok","data":{"staffId":"524-abc","name":"张三","email":"zhangsan@example.com","loginName":"zhangsan"}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	provider := NewLanxin(LanxinConfig{
		AppID: "org-app", AppSecret: "app-secret", RedirectURL: "https://console.example.com/api/v1/auth/lanxin/callback",
		HTTPClient: server.Client(), AuthorizeURL: server.URL + "/oauth2/authorize", APIBaseURL: server.URL,
	})
	authorizeURL, err := url.Parse(provider.AuthorizationURL("bound-state"))
	if err != nil {
		t.Fatal(err)
	}
	if authorizeURL.Query().Get("appid") != "org-app" || authorizeURL.Query().Get("state") != "bound-state" ||
		authorizeURL.Query().Get("scope") != "basic_userinfor" || authorizeURL.Query().Get("redirect_uri") == "" {
		t.Fatalf("unexpected authorization URL %s", authorizeURL)
	}

	account, err := provider.FetchAccount(context.Background(), "scan-code")
	if err != nil {
		t.Fatal(err)
	}
	if account.Subject != "524-abc" || account.Login != "zhangsan" || account.DisplayName != "张三" || account.Email != "zhangsan@example.com" {
		t.Fatalf("unexpected account %+v", account)
	}
	if _, err := provider.FetchAccount(context.Background(), "scan-code"); err != nil {
		t.Fatal(err)
	}
	if tokenCalls.Load() != 1 {
		t.Fatalf("app token should be cached, got %d calls", tokenCalls.Load())
	}
}

func TestLanxinFallsBackToStableEmail(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/apptoken/create":
			_, _ = w.Write([]byte(`{"errCode":0,"data":{"appToken":"app-token","expiresIn":7200}}`))
		case "/v1/usertoken/create":
			_, _ = w.Write([]byte(`{"errCode":0,"data":{"userToken":"user-token","staffId":"staff-1"}}`))
		case "/v1/users/fetch":
			_, _ = w.Write([]byte(`{"errCode":0,"data":{"staffId":"staff-1","name":"无邮箱用户"}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	provider := NewLanxin(LanxinConfig{AppID: "app", AppSecret: "secret", HTTPClient: server.Client(), APIBaseURL: server.URL})
	first, err := provider.FetchAccount(context.Background(), "code")
	if err != nil {
		t.Fatal(err)
	}
	second, err := provider.FetchAccount(context.Background(), "code")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(first.Email, "@lanxin.invalid") || strings.Contains(first.Email, "staff-1") {
		t.Fatalf("unexpected fallback email %q", first.Email)
	}
	if first.Email != second.Email {
		t.Fatalf("fallback email must be stable: %q != %q", first.Email, second.Email)
	}
}

func TestLanxinReportsGatewayErrors(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"errCode":40036,"errMsg":"CODE非法"}`))
	}))
	defer server.Close()
	provider := NewLanxin(LanxinConfig{AppID: "app", AppSecret: "secret", HTTPClient: server.Client(), APIBaseURL: server.URL})
	_, err := provider.FetchAccount(context.Background(), "expired-code")
	if err == nil || !strings.Contains(err.Error(), ErrorLanxinOAuthFailed) || !strings.Contains(err.Error(), "40036") {
		t.Fatalf("unexpected error %v", err)
	}
}

func TestLanxinTransportErrorDoesNotExposeSecret(t *testing.T) {
	t.Parallel()
	provider := NewLanxin(LanxinConfig{
		AppID: "app", AppSecret: "app-secret-that-must-not-leak",
		HTTPClient: &http.Client{Transport: failingRoundTripper{}}, APIBaseURL: "https://apigw.example.com/open/apigw",
	})
	_, err := provider.FetchAccount(context.Background(), "code")
	if err == nil {
		t.Fatal("expected transport error")
	}
	if strings.Contains(err.Error(), "app-secret-that-must-not-leak") || strings.Contains(err.Error(), "secret=") {
		t.Fatalf("transport error exposed the app secret: %v", err)
	}
}

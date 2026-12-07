package oauth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestGitHubAuthorizationAndAccount(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			if err := r.ParseForm(); err != nil {
				t.Errorf("parse token form: %v", err)
			}
			if r.Form.Get("code") != "test-code" || r.Form.Get("client_id") != "client-id" {
				t.Errorf("unexpected token form %v", r.Form)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"access_token":"github-token","token_type":"bearer"}`))
		case "/api/v3/user":
			if r.Header.Get("Authorization") != "Bearer github-token" {
				t.Errorf("unexpected authorization header %q", r.Header.Get("Authorization"))
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":42,"login":"octocat","name":"The Octocat"}`))
		case "/api/v3/user/emails":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[{"email":"secondary@example.com","primary":false,"verified":true},{"email":"primary@example.com","primary":true,"verified":true},{"email":"unverified@example.com","primary":false,"verified":false}]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	provider := NewGitHub(GitHubConfig{
		ClientID: "client-id", ClientSecret: "client-secret", RedirectURL: "https://console.example.com/api/v1/auth/github/callback",
		HTTPClient: server.Client(), AuthorizeURL: server.URL + "/authorize", TokenURL: server.URL + "/token", APIBaseURL: server.URL,
	})
	authorizationURL, err := url.Parse(provider.AuthorizationURL("bound-state"))
	if err != nil {
		t.Fatal(err)
	}
	if authorizationURL.Query().Get("state") != "bound-state" || authorizationURL.Query().Get("scope") != "read:user user:email" {
		t.Fatalf("unexpected authorization URL %s", authorizationURL)
	}

	account, err := provider.FetchAccount(context.Background(), "test-code")
	if err != nil {
		t.Fatal(err)
	}
	if account.Subject != "42" || account.Login != "octocat" || account.DisplayName != "The Octocat" || account.Email != "primary@example.com" {
		t.Fatalf("unexpected account %+v", account)
	}
}

func TestGitHubRejectsAccountWithoutVerifiedEmail(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"access_token":"github-token","token_type":"bearer"}`))
		case "/api/v3/user":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":7,"login":"private-user","name":"Private User"}`))
		case "/api/v3/user/emails":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[{"email":"private@example.com","primary":true,"verified":false}]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	provider := NewGitHub(GitHubConfig{
		ClientID: "client-id", ClientSecret: "client-secret", RedirectURL: "https://console.example.com/api/v1/auth/github/callback",
		HTTPClient: server.Client(), AuthorizeURL: server.URL + "/authorize", TokenURL: server.URL + "/token", APIBaseURL: server.URL,
	})
	_, err := provider.FetchAccount(context.Background(), "test-code")
	if err == nil || !strings.Contains(err.Error(), ErrorEmailUnverified) {
		t.Fatalf("expected verified-email error, got %v", err)
	}
}

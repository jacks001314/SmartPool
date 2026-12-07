package oauth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestGoogleAuthorizationAndAccount(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/token" {
			http.NotFound(w, r)
			return
		}
		if err := r.ParseForm(); err != nil {
			t.Errorf("parse token form: %v", err)
		}
		if r.Form.Get("code") != "google-code" || r.Form.Get("client_id") != "google-client" {
			t.Errorf("unexpected token form %v", r.Form)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"google-token","token_type":"bearer","id_token":"signed-google-id-token"}`))
	}))
	defer server.Close()

	provider := NewGoogle(GoogleConfig{
		ClientID: "google-client", ClientSecret: "google-secret",
		RedirectURL: "https://console.example.com/api/v1/auth/google/callback",
		HTTPClient:  server.Client(), AuthorizeURL: server.URL + "/authorize", TokenURL: server.URL + "/token",
		ValidateIDToken: func(_ context.Context, rawToken, audience string) (map[string]any, error) {
			if rawToken != "signed-google-id-token" || audience != "google-client" {
				t.Errorf("unexpected token validation %q audience=%q", rawToken, audience)
			}
			return map[string]any{
				"sub": "google-subject", "email": "person@example.com",
				"email_verified": true, "name": "Google Person",
			}, nil
		},
	})
	authorizationURL, err := url.Parse(provider.AuthorizationURL("bound-state"))
	if err != nil {
		t.Fatal(err)
	}
	if authorizationURL.Query().Get("state") != "bound-state" || authorizationURL.Query().Get("scope") != "openid email profile" {
		t.Fatalf("unexpected authorization URL %s", authorizationURL)
	}

	account, err := provider.FetchAccount(context.Background(), "google-code")
	if err != nil {
		t.Fatal(err)
	}
	if account.Subject != "google-subject" || account.Login != "person@example.com" || account.DisplayName != "Google Person" || account.Email != "person@example.com" {
		t.Fatalf("unexpected account %+v", account)
	}
}

func TestGoogleRejectsUnverifiedEmail(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"google-token","token_type":"bearer","id_token":"signed-google-id-token"}`))
	}))
	defer server.Close()

	provider := NewGoogle(GoogleConfig{
		ClientID: "google-client", ClientSecret: "google-secret", HTTPClient: server.Client(),
		TokenURL: server.URL, ValidateIDToken: func(context.Context, string, string) (map[string]any, error) {
			return map[string]any{"sub": "subject", "email": "person@example.com", "email_verified": false}, nil
		},
	})
	_, err := provider.FetchAccount(context.Background(), "google-code")
	if err == nil || !strings.Contains(err.Error(), ErrorGoogleEmailUnverified) {
		t.Fatalf("expected verified-email error, got %v", err)
	}
}

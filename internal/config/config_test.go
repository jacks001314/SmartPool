package config

import (
	"testing"
	"time"
)

func validTestConfig() Config {
	return Config{
		AppEnv: "development", DatabaseURL: "postgres://example", RedisURL: "redis://example",
		ConsoleOrigin: "https://console.example.com", GatewayPublicURL: "https://api.example.com/v1",
		EmailMode: "log", SessionTTL: time.Hour, SessionSecret: []byte("01234567890123456789012345678901"),
		AccessKeyHMACSecret:     []byte("abcdefghijklmnopqrstuvwxyz123456"),
		CredentialEncryptionKey: "test-key", CredentialKeyVersion: 1,
	}
}

func TestGitHubOAuthConfiguration(t *testing.T) {
	cfg := validTestConfig()
	if cfg.GitHubOAuthEnabled() {
		t.Fatal("GitHub OAuth should be disabled without client credentials")
	}
	cfg.GitHubOAuthClientID = "client-id"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected incomplete GitHub OAuth configuration to fail")
	}
	cfg.GitHubOAuthClientSecret = "client-secret"
	cfg.GitHubOAuthTokenConnect = "public.example.com:18092"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected public GitHub OAuth token relay to fail")
	}
	cfg.GitHubOAuthTokenConnect = "172.17.0.1:18092"
	cfg.GitHubOAuthAPIConnect = "127.0.0.1:18093"
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	if !cfg.GitHubOAuthEnabled() {
		t.Fatal("GitHub OAuth should be enabled with complete credentials")
	}
	if got := cfg.GitHubOAuthCallbackURL(); got != "https://console.example.com/api/v1/auth/github/callback" {
		t.Fatalf("unexpected callback URL %q", got)
	}
}
func TestGoogleOAuthConfiguration(t *testing.T) {
	cfg := validTestConfig()
	if cfg.GoogleOAuthEnabled() {
		t.Fatal("Google OAuth should be disabled without client credentials")
	}
	cfg.GoogleOAuthClientID = "google-client-id"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected incomplete Google OAuth configuration to fail")
	}
	cfg.GoogleOAuthClientSecret = "google-client-secret"
	cfg.GoogleOAuthTokenConnect = "public.example.com:18090"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected public Google OAuth token relay to fail")
	}
	cfg.GoogleOAuthTokenConnect = "172.17.0.1:18090"
	cfg.GoogleOAuthJWKSConnect = "127.0.0.1:18091"
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	if !cfg.GoogleOAuthEnabled() {
		t.Fatal("Google OAuth should be enabled with complete credentials")
	}
	if got := cfg.GoogleOAuthCallbackURL(); got != "https://console.example.com/api/v1/auth/google/callback" {
		t.Fatalf("unexpected callback URL %q", got)
	}
}

func TestProductionAllowsOAuthOnlyWithoutSMTP(t *testing.T) {
	cfg := validTestConfig()
	cfg.AppEnv = "production"
	cfg.CookieSecure = true
	cfg.EmailMode = "log"
	cfg.GitHubOAuthClientID = "client-id"
	cfg.GitHubOAuthClientSecret = "client-secret"
	cfg.GitHubOAuthAllowSignup = true
	if err := cfg.Validate(); err != nil {
		t.Fatalf("OAuth-only production configuration should be valid: %v", err)
	}
	if cfg.EmailDeliveryEnabled() {
		t.Fatal("log email mode must not advertise email delivery")
	}
	if !cfg.GitHubOAuthEnabled() || !cfg.GitHubOAuthAllowSignup {
		t.Fatal("GitHub OAuth signup should remain enabled")
	}
}

func TestEmailRegistrationRequiresSMTP(t *testing.T) {
	cfg := validTestConfig()
	cfg.AllowRegistration = true
	if err := cfg.Validate(); err == nil {
		t.Fatal("email registration should require SMTP delivery")
	}
	cfg.EmailMode = "smtp"
	cfg.SMTPHost = "smtp.example.com"
	cfg.SMTPFrom = "no-reply@example.com"
	cfg.SMTPPort = 587
	cfg.SMTPTLSMode = "starttls"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("email registration with SMTP should be valid: %v", err)
	}
}

func TestSyntropyIssueConfiguration(t *testing.T) {
	cfg := validTestConfig()
	if cfg.SyntropyIssuesEnabled() {
		t.Fatal("Syntropy issue reporting should be disabled without a token")
	}
	cfg.SyntropyIssueRepository = "invalid"
	cfg.SyntropyIssueToken = "github-token"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected invalid repository to fail")
	}
	cfg.SyntropyIssueRepository = "Ch3nYe/Syntropy"
	cfg.SyntropyIssueAPIConnect = "172.17.0.1:18093"
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	if !cfg.SyntropyIssuesEnabled() {
		t.Fatal("Syntropy issue reporting should be enabled with a token")
	}
}

func TestLanxinOAuthConfiguration(t *testing.T) {
	cfg := validTestConfig()
	cfg.LanxinOAuthAuthorizeURL = "https://passport.example.com/oauth2/authorize"
	cfg.LanxinOAuthAPIBaseURL = "https://apigw.example.com/open/apigw"
	if cfg.LanxinOAuthEnabled() {
		t.Fatal("Lanxin OAuth should be disabled without app credentials")
	}
	cfg.LanxinOAuthAppID = "org-app"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected incomplete Lanxin OAuth configuration to fail")
	}
	cfg.LanxinOAuthAppSecret = "app-secret"
	cfg.LanxinOAuthAuthorizeURL = "https://passport.example.com/oauth2/authorize"
	cfg.LanxinOAuthAPIBaseURL = "https://apigw.example.com/open/apigw"
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	if !cfg.LanxinOAuthEnabled() {
		t.Fatal("Lanxin OAuth should be enabled with complete credentials")
	}
	if got := cfg.LanxinOAuthCallbackURL(); got != "https://console.example.com/api/v1/auth/lanxin/callback" {
		t.Fatalf("unexpected callback URL %q", got)
	}
	cfg.AppEnv = "production"
	cfg.CookieSecure = true
	cfg.LanxinOAuthAPIBaseURL = "http://apigw.example.com/open/apigw"
	if err := cfg.Validate(); err == nil {
		t.Fatal("production Lanxin OAuth must require HTTPS")
	}
}

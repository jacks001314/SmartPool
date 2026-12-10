package config

import (
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	AppEnv                   string
	ConsoleAddr              string
	GatewayAddr              string
	DatabaseURL              string
	RedisURL                 string
	ConsoleOrigin            string
	GatewayPublicURL         string
	OpenAIBaseURL            string
	DeepSeekBaseURL          string
	StaticDir                string
	TrustProxyHeaders        bool
	CookieSecure             bool
	AllowPrivateProviderURLs bool
	AllowRegistration        bool
	ExposeDevEmailTokens     bool
	GitHubOAuthClientID      string
	GitHubOAuthClientSecret  string
	GitHubOAuthTokenConnect  string
	GitHubOAuthAPIConnect    string
	GitHubOAuthAllowSignup   bool
	SyntropyIssueToken       string
	SyntropyIssueRepository  string
	SyntropyIssueAPIConnect  string
	UpdateDistributionURL    string
	UpdatePublicKeyPEM       string
	GoogleOAuthClientID      string
	GoogleOAuthClientSecret  string
	GoogleOAuthTokenConnect  string
	GoogleOAuthJWKSConnect   string
	GoogleOAuthAllowSignup   bool
	LanxinOAuthAppID         string
	LanxinOAuthAppSecret     string
	LanxinOAuthAuthorizeURL  string
	LanxinOAuthAPIBaseURL    string
	LanxinOAuthAllowSignup   bool
	MigrateOnStart           bool
	SessionTTL               time.Duration
	DesktopAuthTTL           time.Duration
	DesktopAccessTokenTTL    time.Duration
	DesktopRefreshTokenTTL   time.Duration
	SessionSecret            []byte
	AccessKeyHMACSecret      []byte
	CredentialEncryptionKey  string
	CredentialKeyVersion     int
	EmailMode                string
	SMTPHost                 string
	SMTPPort                 int
	SMTPUsername             string
	SMTPPassword             string
	SMTPFrom                 string
	SMTPTLSMode              string
	AdminEmail               string
	AdminPassword            string
	ShutdownTimeout          time.Duration
	UpstreamTimeout          time.Duration
	StreamIdleTimeout        time.Duration
}

func Load() (Config, error) {
	cfg := Config{
		AppEnv:                   env("APP_ENV", "development"),
		ConsoleAddr:              env("CONSOLE_ADDR", "127.0.0.1:18088"),
		GatewayAddr:              env("GATEWAY_ADDR", "127.0.0.1:18089"),
		DatabaseURL:              strings.TrimSpace(os.Getenv("DATABASE_URL")),
		RedisURL:                 strings.TrimSpace(os.Getenv("REDIS_URL")),
		ConsoleOrigin:            strings.TrimSpace(os.Getenv("CONSOLE_ORIGIN")),
		GatewayPublicURL:         strings.TrimSpace(os.Getenv("GATEWAY_PUBLIC_URL")),
		OpenAIBaseURL:            strings.TrimSpace(os.Getenv("OPENAI_BASE_URL")),
		DeepSeekBaseURL:          strings.TrimSpace(os.Getenv("DEEPSEEK_BASE_URL")),
		StaticDir:                env("STATIC_DIR", "web/dist"),
		CredentialEncryptionKey:  strings.TrimSpace(os.Getenv("CREDENTIAL_ENCRYPTION_KEY")),
		CredentialKeyVersion:     envInt("CREDENTIAL_KEY_VERSION", 1),
		EmailMode:                strings.ToLower(env("EMAIL_MODE", "log")),
		SMTPHost:                 strings.TrimSpace(os.Getenv("SMTP_HOST")),
		SMTPPort:                 envInt("SMTP_PORT", 587),
		SMTPUsername:             strings.TrimSpace(os.Getenv("SMTP_USERNAME")),
		SMTPPassword:             os.Getenv("SMTP_PASSWORD"),
		SMTPFrom:                 strings.TrimSpace(os.Getenv("SMTP_FROM")),
		SMTPTLSMode:              strings.ToLower(env("SMTP_TLS_MODE", "starttls")),
		AdminEmail:               strings.TrimSpace(os.Getenv("ADMIN_EMAIL")),
		AdminPassword:            os.Getenv("ADMIN_PASSWORD"),
		SessionTTL:               envDuration("SESSION_TTL", 7*24*time.Hour),
		DesktopAuthTTL:           envDuration("DESKTOP_AUTH_TTL", 10*time.Minute),
		DesktopAccessTokenTTL:    envDuration("DESKTOP_ACCESS_TOKEN_TTL", 15*time.Minute),
		DesktopRefreshTokenTTL:   envDuration("DESKTOP_REFRESH_TOKEN_TTL", 365*24*time.Hour),
		ShutdownTimeout:          envDuration("SHUTDOWN_TIMEOUT", 15*time.Second),
		UpstreamTimeout:          envDuration("UPSTREAM_TIMEOUT", 10*time.Minute),
		StreamIdleTimeout:        envDuration("STREAM_IDLE_TIMEOUT", 2*time.Minute),
		AllowPrivateProviderURLs: envBool("ALLOW_PRIVATE_PROVIDER_URLS", false),
		AllowRegistration:        envBool("ALLOW_REGISTRATION", false),
		ExposeDevEmailTokens:     envBool("EXPOSE_DEV_EMAIL_TOKENS", false),
		GitHubOAuthClientID:      strings.TrimSpace(os.Getenv("GITHUB_OAUTH_CLIENT_ID")),
		GitHubOAuthClientSecret:  strings.TrimSpace(os.Getenv("GITHUB_OAUTH_CLIENT_SECRET")),
		GitHubOAuthTokenConnect:  strings.TrimSpace(os.Getenv("GITHUB_OAUTH_TOKEN_CONNECT_ADDR")),
		GitHubOAuthAPIConnect:    strings.TrimSpace(os.Getenv("GITHUB_OAUTH_API_CONNECT_ADDR")),
		GitHubOAuthAllowSignup:   envBool("GITHUB_OAUTH_ALLOW_SIGNUP", true),
		SyntropyIssueToken:       strings.TrimSpace(os.Getenv("SYNTROPY_GITHUB_ISSUE_TOKEN")),
		SyntropyIssueRepository:  env("SYNTROPY_GITHUB_ISSUE_REPO", "Ch3nYe/Syntropy"),
		SyntropyIssueAPIConnect:  strings.TrimSpace(os.Getenv("SYNTROPY_GITHUB_ISSUE_API_CONNECT_ADDR")),
		UpdateDistributionURL:    strings.TrimSpace(os.Getenv("UPDATE_DISTRIBUTION_URL")),
		UpdatePublicKeyPEM:       strings.TrimSpace(os.Getenv("UPDATE_PUBLIC_KEY_PEM")),
		GoogleOAuthClientID:      strings.TrimSpace(os.Getenv("GOOGLE_OAUTH_CLIENT_ID")),
		GoogleOAuthClientSecret:  strings.TrimSpace(os.Getenv("GOOGLE_OAUTH_CLIENT_SECRET")),
		GoogleOAuthTokenConnect:  strings.TrimSpace(os.Getenv("GOOGLE_OAUTH_TOKEN_CONNECT_ADDR")),
		GoogleOAuthJWKSConnect:   strings.TrimSpace(os.Getenv("GOOGLE_OAUTH_JWKS_CONNECT_ADDR")),
		GoogleOAuthAllowSignup:   envBool("GOOGLE_OAUTH_ALLOW_SIGNUP", true),
		LanxinOAuthAppID:         strings.TrimSpace(os.Getenv("LANXIN_OAUTH_APP_ID")),
		LanxinOAuthAppSecret:     strings.TrimSpace(os.Getenv("LANXIN_OAUTH_APP_SECRET")),
		LanxinOAuthAllowSignup:   envBool("LANXIN_OAUTH_ALLOW_SIGNUP", true),
		LanxinOAuthAuthorizeURL:  strings.TrimSpace(os.Getenv("LANXIN_OAUTH_AUTHORIZE_URL")),
		LanxinOAuthAPIBaseURL:    strings.TrimSpace(os.Getenv("LANXIN_OAUTH_API_BASE_URL")),
		MigrateOnStart:           envBool("MIGRATE_ON_START", true),
		TrustProxyHeaders:        envBool("TRUST_PROXY_HEADERS", false),
	}
	cfg.CookieSecure = envBool("COOKIE_SECURE", cfg.AppEnv != "development")
	if cfg.ConsoleOrigin == "" {
		cfg.ConsoleOrigin = "http://127.0.0.1:18088"
	}
	if cfg.GatewayPublicURL == "" {
		cfg.GatewayPublicURL = "http://127.0.0.1:18089/v1"
	}
	var err error
	cfg.SessionSecret, err = decodeSecret(os.Getenv("SESSION_SECRET"))
	if err != nil {
		return Config{}, fmt.Errorf("SESSION_SECRET: %w", err)
	}
	cfg.AccessKeyHMACSecret, err = decodeSecret(os.Getenv("ACCESS_KEY_HMAC_SECRET"))
	if err != nil {
		return Config{}, fmt.Errorf("ACCESS_KEY_HMAC_SECRET: %w", err)
	}
	return cfg, cfg.Validate()
}

func (c Config) Validate() error {
	if c.DatabaseURL == "" {
		return errors.New("DATABASE_URL is required")
	}
	if c.RedisURL == "" {
		return errors.New("REDIS_URL is required")
	}
	if len(c.SessionSecret) < 32 {
		return errors.New("SESSION_SECRET must encode at least 32 bytes")
	}
	if len(c.AccessKeyHMACSecret) < 32 {
		return errors.New("ACCESS_KEY_HMAC_SECRET must encode at least 32 bytes")
	}
	if c.CredentialEncryptionKey == "" {
		return errors.New("CREDENTIAL_ENCRYPTION_KEY is required")
	}
	if c.CredentialKeyVersion < 1 {
		return errors.New("CREDENTIAL_KEY_VERSION must be positive")
	}
	if _, err := url.ParseRequestURI(c.ConsoleOrigin); err != nil {
		return fmt.Errorf("CONSOLE_ORIGIN: %w", err)
	}
	if !strings.HasPrefix(c.GatewayPublicURL, "http://") && !strings.HasPrefix(c.GatewayPublicURL, "https://") {
		return errors.New("GATEWAY_PUBLIC_URL must be an absolute URL")
	}
	if c.AppEnv == "production" && !c.CookieSecure {
		return errors.New("COOKIE_SECURE must be true in production")
	}
	if c.AppEnv == "production" && c.ExposeDevEmailTokens {
		return errors.New("EXPOSE_DEV_EMAIL_TOKENS is forbidden in production")
	}
	if c.EmailMode != "log" && c.EmailMode != "smtp" {
		return errors.New("EMAIL_MODE must be log or smtp")
	}
	if c.AllowRegistration && c.EmailMode != "smtp" {
		return errors.New("ALLOW_REGISTRATION requires EMAIL_MODE=smtp")
	}
	if c.EmailMode == "smtp" {
		if c.SMTPHost == "" || c.SMTPFrom == "" {
			return errors.New("SMTP_HOST and SMTP_FROM are required when EMAIL_MODE=smtp")
		}
		if c.SMTPPort < 1 || c.SMTPPort > 65535 {
			return errors.New("SMTP_PORT is invalid")
		}
		if c.SMTPTLSMode != "starttls" && c.SMTPTLSMode != "tls" && c.SMTPTLSMode != "none" {
			return errors.New("SMTP_TLS_MODE must be starttls, tls or none")
		}
		if c.AppEnv == "production" && c.SMTPTLSMode == "none" {
			return errors.New("SMTP_TLS_MODE=none is forbidden in production")
		}
		if (c.SMTPUsername == "") != (c.SMTPPassword == "") {
			return errors.New("SMTP_USERNAME and SMTP_PASSWORD must be provided together")
		}
	}
	if c.AppEnv == "production" && (!strings.HasPrefix(c.ConsoleOrigin, "https://") || !strings.HasPrefix(c.GatewayPublicURL, "https://")) {
		return errors.New("production console and gateway URLs must use HTTPS")
	}
	if c.SessionTTL < time.Hour || c.SessionTTL > 30*24*time.Hour {
		return errors.New("SESSION_TTL must be between 1 hour and 30 days")
	}
	if c.DesktopAuthTTL != 0 && (c.DesktopAuthTTL < time.Minute || c.DesktopAuthTTL > 30*time.Minute) {
		return errors.New("DESKTOP_AUTH_TTL must be between 1 and 30 minutes")
	}
	if c.DesktopAccessTokenTTL != 0 && (c.DesktopAccessTokenTTL < time.Minute || c.DesktopAccessTokenTTL > time.Hour) {
		return errors.New("DESKTOP_ACCESS_TOKEN_TTL must be between 1 minute and 1 hour")
	}
	if c.DesktopRefreshTokenTTL != 0 && (c.DesktopRefreshTokenTTL < time.Hour || c.DesktopRefreshTokenTTL > 365*24*time.Hour) {
		return errors.New("DESKTOP_REFRESH_TOKEN_TTL must be between 1 hour and 365 days")
	}
	if (c.GitHubOAuthClientID == "") != (c.GitHubOAuthClientSecret == "") {
		return errors.New("GITHUB_OAUTH_CLIENT_ID and GITHUB_OAUTH_CLIENT_SECRET must be provided together")
	}
	if len(c.GitHubOAuthClientID) > 200 || len(c.GitHubOAuthClientSecret) > 500 {
		return errors.New("GitHub OAuth client configuration is too long")
	}
	if c.GitHubOAuthTokenConnect != "" && !validConnectAddress(c.GitHubOAuthTokenConnect) {
		return errors.New("GITHUB_OAUTH_TOKEN_CONNECT_ADDR must be a loopback or private IP host:port")
	}
	if c.GitHubOAuthAPIConnect != "" && !validConnectAddress(c.GitHubOAuthAPIConnect) {
		return errors.New("GITHUB_OAUTH_API_CONNECT_ADDR must be a loopback or private IP host:port")
	}
	if c.SyntropyIssueToken != "" {
		if len(c.SyntropyIssueToken) > 500 {
			return errors.New("SYNTROPY_GITHUB_ISSUE_TOKEN is too long")
		}
		if !validGitHubRepository(c.SyntropyIssueRepository) {
			return errors.New("SYNTROPY_GITHUB_ISSUE_REPO must be a valid owner/name repository")
		}
		if c.SyntropyIssueAPIConnect != "" && !validConnectAddress(c.SyntropyIssueAPIConnect) {
			return errors.New("SYNTROPY_GITHUB_ISSUE_API_CONNECT_ADDR must be a loopback or private IP host:port")
		}
	}
	if c.UpdateDistributionURL != "" {
		parsed, err := url.ParseRequestURI(c.UpdateDistributionURL)
		if err != nil || parsed.Host == "" || parsed.Scheme != "https" {
			return errors.New("UPDATE_DISTRIBUTION_URL must be an absolute HTTPS URL")
		}
		if _, err := parseUpdatePublicKey(c.UpdatePublicKeyPEM); err != nil {
			return fmt.Errorf("UPDATE_PUBLIC_KEY_PEM: %w", err)
		}
	}

	if (c.GoogleOAuthClientID == "") != (c.GoogleOAuthClientSecret == "") {
		return errors.New("GOOGLE_OAUTH_CLIENT_ID and GOOGLE_OAUTH_CLIENT_SECRET must be provided together")
	}
	if len(c.GoogleOAuthClientID) > 300 || len(c.GoogleOAuthClientSecret) > 500 {
		return errors.New("Google OAuth client configuration is too long")
	}
	if c.GoogleOAuthTokenConnect != "" && !validConnectAddress(c.GoogleOAuthTokenConnect) {
		return errors.New("GOOGLE_OAUTH_TOKEN_CONNECT_ADDR must be a loopback or private IP host:port")
	}
	if c.GoogleOAuthJWKSConnect != "" && !validConnectAddress(c.GoogleOAuthJWKSConnect) {
		return errors.New("GOOGLE_OAUTH_JWKS_CONNECT_ADDR must be a loopback or private IP host:port")
	}
	if (c.LanxinOAuthAppID == "") != (c.LanxinOAuthAppSecret == "") {
		return errors.New("LANXIN_OAUTH_APP_ID and LANXIN_OAUTH_APP_SECRET must be provided together")
	}
	if len(c.LanxinOAuthAppID) > 200 || len(c.LanxinOAuthAppSecret) > 500 {
		return errors.New("Lanxin OAuth client configuration is too long")
	}
	if (c.LanxinOAuthAppID != "" || c.LanxinOAuthAppSecret != "") &&
		(c.LanxinOAuthAuthorizeURL == "" || c.LanxinOAuthAPIBaseURL == "") {
		return errors.New("LANXIN_OAUTH_AUTHORIZE_URL and LANXIN_OAUTH_API_BASE_URL are required when Lanxin OAuth is configured")
	}
	if c.LanxinOAuthAuthorizeURL != "" {
		parsed, err := url.ParseRequestURI(c.LanxinOAuthAuthorizeURL)
		if err != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") {
			return errors.New("LANXIN_OAUTH_AUTHORIZE_URL must be an absolute HTTP(S) URL")
		}
	}
	if c.LanxinOAuthAPIBaseURL != "" {
		parsed, err := url.ParseRequestURI(c.LanxinOAuthAPIBaseURL)
		if err != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") {
			return errors.New("LANXIN_OAUTH_API_BASE_URL must be an absolute HTTP(S) URL")
		}
	}
	if c.AppEnv == "production" && c.LanxinOAuthEnabled() {
		if !strings.HasPrefix(c.LanxinOAuthAuthorizeURL, "https://") {
			return errors.New("production Lanxin OAuth authorization URL must use HTTPS")
		}
		if !strings.HasPrefix(c.LanxinOAuthAPIBaseURL, "https://") {
			return errors.New("production Lanxin OAuth API base URL must use HTTPS")
		}
	}
	return nil
}

func (c Config) GitHubOAuthEnabled() bool {
	return c.GitHubOAuthClientID != "" && c.GitHubOAuthClientSecret != ""
}

func (c Config) SyntropyIssuesEnabled() bool {
	return strings.TrimSpace(c.SyntropyIssueToken) != ""
}

func (c Config) GitHubOAuthCallbackURL() string {
	return strings.TrimRight(c.ConsoleOrigin, "/") + "/api/v1/auth/github/callback"
}

func (c Config) GoogleOAuthEnabled() bool {
	return c.GoogleOAuthClientID != "" && c.GoogleOAuthClientSecret != ""
}

func (c Config) GoogleOAuthCallbackURL() string {
	return strings.TrimRight(c.ConsoleOrigin, "/") + "/api/v1/auth/google/callback"
}

func (c Config) LanxinOAuthEnabled() bool {
	return c.LanxinOAuthAppID != "" && c.LanxinOAuthAppSecret != "" &&
		c.LanxinOAuthAuthorizeURL != "" && c.LanxinOAuthAPIBaseURL != ""
}

func (c Config) LanxinOAuthCallbackURL() string {
	return strings.TrimRight(c.ConsoleOrigin, "/") + "/api/v1/auth/lanxin/callback"
}

func (c Config) EmailDeliveryEnabled() bool {
	return c.EmailMode == "smtp"
}

func validGitHubRepository(raw string) bool {
	owner, repo, ok := strings.Cut(strings.TrimSpace(raw), "/")
	return ok && validGitHubRepositoryPart(owner) && validGitHubRepositoryPart(repo) && !strings.Contains(repo, "/")
}

func validGitHubRepositoryPart(value string) bool {
	if value == "" || len(value) > 100 {
		return false
	}
	for _, character := range value {
		if character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' ||
			character >= '0' && character <= '9' || character == '-' || character == '_' || character == '.' {
			continue
		}
		return false
	}
	return true
}

func validConnectAddress(raw string) bool {
	host, port, err := net.SplitHostPort(raw)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	if ip == nil || (!ip.IsLoopback() && !ip.IsPrivate()) {
		return false
	}
	portNumber, err := strconv.Atoi(port)
	return err == nil && portNumber > 0 && portNumber <= 65535
}

func parseUpdatePublicKey(raw string) (ed25519.PublicKey, error) {
	block, _ := pem.Decode([]byte(strings.TrimSpace(raw)))
	if block == nil {
		return nil, errors.New("must be an Ed25519 PEM public key")
	}
	key, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, errors.New("must be an Ed25519 PEM public key")
	}
	publicKey, ok := key.(ed25519.PublicKey)
	if !ok {
		return nil, errors.New("must be an Ed25519 PEM public key")
	}
	return publicKey, nil
}
func decodeSecret(raw string) ([]byte, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("is required")
	}
	if decoded, err := base64.StdEncoding.DecodeString(raw); err == nil && len(decoded) >= 32 {
		return decoded, nil
	}
	if len(raw) >= 32 {
		return []byte(raw), nil
	}
	return nil, errors.New("must be base64 or at least 32 raw characters")
}

func env(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func envInt(key string, fallback int) int {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func envDuration(key string, fallback time.Duration) time.Duration {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(value)
	if err != nil {
		return fallback
	}
	return parsed
}

package consoleapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/syntropy/model-gateway/internal/accesskeys"
	"github.com/syntropy/model-gateway/internal/apperr"
	"github.com/syntropy/model-gateway/internal/auth"
	"github.com/syntropy/model-gateway/internal/chatgpt"
	"github.com/syntropy/model-gateway/internal/config"
	"github.com/syntropy/model-gateway/internal/connections"
	"github.com/syntropy/model-gateway/internal/desktauth"
	"github.com/syntropy/model-gateway/internal/gateway"
	"github.com/syntropy/model-gateway/internal/oauth"
	"github.com/syntropy/model-gateway/internal/store"
	"github.com/syntropy/model-gateway/internal/syntropyissues"
)

const sessionCookieName = "syntropy_session"

type Server struct {
	cfg            config.Config
	store          store.Store
	auth           *auth.Service
	connections    *connections.Service
	accessKeys     *accesskeys.Service
	deskAuth       *desktauth.Service
	gateway        *gateway.Service
	githubOAuth    oauth.Provider
	googleOAuth    oauth.Provider
	lanxinOAuth    oauth.Provider
	syntropyIssues syntropyissues.Reporter
	logger         *slog.Logger
	redisPing      func(context.Context) error
	chatgptLogins  *chatGPTLoginStore
	chatgptLoginMu sync.Mutex
	chatgptOAuth   chatgpt.OAuthConfig
	now            func() time.Time
}

type requestContext struct {
	Session    store.SessionContext
	SessionRaw string
}

type contextKey int

const requestContextKey contextKey = 1
const requestIDKey contextKey = 2

type Option func(*Server)

func WithGitHubOAuthProvider(provider oauth.Provider) Option {
	return func(server *Server) {
		server.githubOAuth = provider
	}
}

func WithGoogleOAuthProvider(provider oauth.Provider) Option {
	return func(server *Server) {
		server.googleOAuth = provider
	}
}

func WithLanxinOAuthProvider(provider oauth.Provider) Option {
	return func(server *Server) {
		server.lanxinOAuth = provider
	}
}

func WithSyntropyIssueReporter(reporter syntropyissues.Reporter) Option {
	return func(server *Server) {
		server.syntropyIssues = reporter
	}
}

func WithChatGPTLoginOAuth(config chatgpt.OAuthConfig) Option {
	return func(server *Server) {
		server.chatgptOAuth = config
	}
}

func New(cfg config.Config, st store.Store, authService *auth.Service, connectionService *connections.Service, keyService *accesskeys.Service, gatewayService *gateway.Service, logger *slog.Logger, redisPing func(context.Context) error, options ...Option) *Server {
	desktopAuth, _ := desktauth.New(st, keyService, cfg.AccessKeyHMACSecret, desktauth.Config{
		ConsoleOrigin: cfg.ConsoleOrigin, GatewayBaseURL: cfg.GatewayPublicURL,
		AuthorizationTTL: cfg.DesktopAuthTTL, AccessTokenTTL: cfg.DesktopAccessTokenTTL,
		RefreshTokenTTL: cfg.DesktopRefreshTokenTTL,
	})
	server := &Server{
		cfg: cfg, store: st, auth: authService, connections: connectionService, accessKeys: keyService,
		deskAuth: desktopAuth, gateway: gatewayService, logger: logger, redisPing: redisPing,
		chatgptOAuth: chatgpt.DefaultOAuthConfig(),
		now:          func() time.Time { return time.Now().UTC() },
	}
	if cfg.GitHubOAuthEnabled() {
		server.githubOAuth = oauth.NewGitHub(oauth.GitHubConfig{
			ClientID: cfg.GitHubOAuthClientID, ClientSecret: cfg.GitHubOAuthClientSecret,
			RedirectURL: cfg.GitHubOAuthCallbackURL(), TokenConnect: cfg.GitHubOAuthTokenConnect,
			APIConnect: cfg.GitHubOAuthAPIConnect,
		})
	}

	if cfg.GoogleOAuthEnabled() {
		server.googleOAuth = oauth.NewGoogle(oauth.GoogleConfig{
			ClientID: cfg.GoogleOAuthClientID, ClientSecret: cfg.GoogleOAuthClientSecret,
			RedirectURL: cfg.GoogleOAuthCallbackURL(), TokenConnect: cfg.GoogleOAuthTokenConnect,
			JWKSConnect: cfg.GoogleOAuthJWKSConnect,
		})
	}
	if cfg.LanxinOAuthEnabled() {
		server.lanxinOAuth = oauth.NewLanxin(oauth.LanxinConfig{
			AppID: cfg.LanxinOAuthAppID, AppSecret: cfg.LanxinOAuthAppSecret,
			RedirectURL: cfg.LanxinOAuthCallbackURL(), AuthorizeURL: cfg.LanxinOAuthAuthorizeURL,
			APIBaseURL: cfg.LanxinOAuthAPIBaseURL,
		})
	}
	for _, option := range options {
		option(server)
	}
	return server
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("GET /readyz", s.handleReady)
	mux.HandleFunc("GET /api/v1/public/config", s.handlePublicConfig)
	mux.HandleFunc("GET /api/v1/public/models", s.handlePublicModels)
	mux.HandleFunc("GET /api/v1/public/release", s.requireSession(s.handlePublicRelease))
	mux.HandleFunc("POST /api/v1/device-authorizations", s.handleDeviceAuthorizationStart)
	mux.HandleFunc("POST /api/v1/oauth/token", s.handleOAuthToken)
	mux.HandleFunc("POST /api/v1/oauth/refresh", s.handleOAuthRefresh)
	mux.HandleFunc("POST /api/v1/oauth/revoke", s.handleOAuthRevoke)
	mux.HandleFunc("POST /api/v1/auth/register", s.handleRegister)
	mux.HandleFunc("POST /api/v1/auth/verify-email", s.handleVerifyEmail)
	mux.HandleFunc("POST /api/v1/auth/login", s.handleLogin)
	mux.HandleFunc("GET /api/v1/auth/github/start", s.handleGitHubOAuthStart)
	mux.HandleFunc("GET /api/v1/auth/github/callback", s.handleGitHubOAuthCallback)
	mux.HandleFunc("GET /api/v1/auth/google/start", s.handleGoogleOAuthStart)
	mux.HandleFunc("GET /api/v1/auth/google/callback", s.handleGoogleOAuthCallback)
	mux.HandleFunc("GET /api/v1/auth/lanxin/start", s.handleLanxinOAuthStart)
	mux.HandleFunc("GET /api/v1/auth/lanxin/callback", s.handleLanxinOAuthCallback)
	mux.HandleFunc("POST /api/v1/auth/password-reset/request", s.handlePasswordResetRequest)
	mux.HandleFunc("POST /api/v1/auth/password-reset/confirm", s.handlePasswordResetConfirm)

	mux.HandleFunc("GET /api/v1/session", s.protected(s.handleSession, false))
	mux.HandleFunc("POST /api/v1/auth/logout", s.protected(s.handleLogout, true))
	mux.HandleFunc("PATCH /api/v1/me", s.protected(s.handleUpdateMe, true))
	mux.HandleFunc("POST /api/v1/me/password", s.protected(s.handleChangePassword, true))
	mux.HandleFunc("GET /api/v1/me/sessions", s.protected(s.handleListSessions, false))
	mux.HandleFunc("DELETE /api/v1/me/sessions/{id}", s.protected(s.handleRevokeSession, true))
	mux.HandleFunc("GET /api/v1/oauth/authorize/{id}", s.protected(s.handleOAuthAuthorizeInfo, false))
	mux.HandleFunc("POST /api/v1/oauth/authorize/{id}/approve", s.protected(s.handleOAuthAuthorizeApprove, true))
	mux.HandleFunc("POST /api/v1/oauth/authorize/{id}/deny", s.protected(s.handleOAuthAuthorizeDeny, true))
	mux.HandleFunc("GET /api/v1/account/models", s.handleAccountModels)
	mux.HandleFunc("GET /api/v1/account/desktop-grants", s.protected(s.handleDesktopGrants, false))
	mux.HandleFunc("DELETE /api/v1/account/desktop-grants/{id}", s.protected(s.handleRevokeDesktopGrant, true))

	mux.HandleFunc("GET /api/v1/providers", s.protected(s.handleProviders, false))
	mux.HandleFunc("GET /api/v1/connections", s.protected(s.handleListConnections, false))
	mux.HandleFunc("POST /api/v1/connections", s.protected(s.handleCreateConnection, true))
	mux.HandleFunc("POST /api/v1/connections/chatgpt/device", s.protected(s.handleChatGPTLoginStart, true))
	mux.HandleFunc("GET /api/v1/connections/chatgpt/device/{id}", s.protected(s.handleChatGPTLoginStatus, false))
	mux.HandleFunc("GET /api/v1/connections/{id}", s.protected(s.handleGetConnection, false))
	mux.HandleFunc("PATCH /api/v1/connections/{id}", s.protected(s.handleUpdateConnection, true))
	mux.HandleFunc("DELETE /api/v1/connections/{id}", s.protected(s.handleDeleteConnection, true))
	mux.HandleFunc("POST /api/v1/connections/{id}/verify", s.protected(s.handleVerifyConnection, true))
	mux.HandleFunc("POST /api/v1/connections/{id}/rotate-secret", s.protected(s.handleRotateSecret, true))
	mux.HandleFunc("POST /api/v1/connections/{id}/disable", s.protected(s.handleDisableConnection, true))
	mux.HandleFunc("POST /api/v1/connections/{id}/enable", s.protected(s.handleEnableConnection, true))
	mux.HandleFunc("GET /api/v1/connections/{id}/models", s.protected(s.handleConnectionModels, false))

	mux.HandleFunc("GET /api/v1/access-keys", s.protected(s.requireExternalAccessKeys(s.handleListAccessKeys), false))
	mux.HandleFunc("POST /api/v1/access-keys", s.protected(s.requireExternalAccessKeys(s.handleCreateAccessKey), true))
	mux.HandleFunc("GET /api/v1/access-keys/{id}", s.protected(s.requireExternalAccessKeys(s.handleGetAccessKey), false))
	mux.HandleFunc("PATCH /api/v1/access-keys/{id}", s.protected(s.requireExternalAccessKeys(s.handleUpdateAccessKey), true))
	mux.HandleFunc("DELETE /api/v1/access-keys/{id}", s.protected(s.requireExternalAccessKeys(s.handleDeleteAccessKey), true))
	mux.HandleFunc("POST /api/v1/access-keys/{id}/revoke", s.protected(s.requireExternalAccessKeys(s.handleRevokeAccessKey), true))
	mux.HandleFunc("GET /api/v1/access-keys/{id}/usage", s.protected(s.requireExternalAccessKeys(s.handleAccessKeyUsage), false))

	mux.HandleFunc("POST /api/v1/feedback", s.protected(s.handleCreateFeedback, true))
	mux.HandleFunc("GET /api/v1/models", s.protected(s.handleListModels, false))
	mux.HandleFunc("GET /api/v1/usage/summary", s.protected(s.handleUsageSummary, false))
	mux.HandleFunc("GET /api/v1/usage/timeseries", s.protected(s.handleUsageTimeseries, false))
	mux.HandleFunc("GET /api/v1/usage/breakdown", s.protected(s.handleUsageBreakdown, false))
	mux.HandleFunc("GET /api/v1/requests", s.protected(s.handleListRequests, false))
	mux.HandleFunc("GET /api/v1/requests/{id}", s.protected(s.handleGetRequest, false))

	mux.HandleFunc("GET /api/v1/admin/users", s.admin(s.handleAdminUsers))
	mux.HandleFunc("POST /api/v1/admin/users/{id}/suspend", s.admin(s.handleAdminSuspendUser))
	mux.HandleFunc("POST /api/v1/admin/users/{id}/restore", s.admin(s.handleAdminRestoreUser))
	mux.HandleFunc("PATCH /api/v1/admin/users/{id}/platform-admin", s.admin(s.handleAdminSetPlatformAdmin))
	mux.HandleFunc("PATCH /api/v1/admin/users/{id}/external-access-keys", s.admin(s.handleAdminSetExternalAccessKeys))
	mux.HandleFunc("GET /api/v1/admin/models", s.admin(s.handleAdminModels))
	mux.HandleFunc("GET /api/v1/admin/platform-connections", s.admin(s.handleAdminPlatformConnections))
	mux.HandleFunc("POST /api/v1/admin/platform-connections", s.admin(s.handleAdminCreatePlatformConnection))
	mux.HandleFunc("POST /api/v1/admin/platform-connections/chatgpt/device", s.admin(s.handleAdminChatGPTLoginStart))
	mux.HandleFunc("PATCH /api/v1/admin/platform-connections/{id}/routing", s.admin(s.handleAdminUpdatePlatformRouting))
	mux.HandleFunc("POST /api/v1/admin/platform-connections/{id}/verify", s.admin(s.handleAdminVerifyPlatformConnection))
	mux.HandleFunc("DELETE /api/v1/admin/platform-connections/{id}", s.admin(s.handleAdminDeletePlatformConnection))
	mux.HandleFunc("PATCH /api/v1/admin/models/{id}", s.admin(s.handleAdminUpdateModel))
	mux.HandleFunc("GET /api/v1/admin/health", s.admin(s.handleAdminHealth))
	mux.HandleFunc("GET /api/v1/admin/feedback", s.admin(s.handleAdminFeedback))
	mux.HandleFunc("POST /api/v1/admin/feedback/{id}/status", s.admin(s.handleAdminFeedbackStatus))
	mux.HandleFunc("POST /api/v1/admin/feedback/{id}/retry", s.admin(s.handleAdminFeedbackRetry))
	mux.HandleFunc("GET /api/v1/admin/syntropy-feedback", s.admin(s.handleAdminSyntropyFeedback))
	mux.HandleFunc("GET /api/v1/admin/usage", s.admin(s.handleAdminUsage))
	mux.HandleFunc("GET /api/v1/admin/request-logs", s.admin(s.handleAdminRequestLogs))
	mux.HandleFunc("GET /api/v1/admin/audit", s.admin(s.handleAdminAudit))
	mux.HandleFunc("/", s.serveStatic)

	var handler http.Handler = mux
	handler = s.bodyLimit(handler)
	handler = s.originCheck(handler)
	handler = s.securityHeaders(handler)
	handler = s.recoverer(handler)
	handler = s.requestID(handler)
	return handler
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}

func (s *Server) handleReady(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.store.Ping(ctx); err != nil {
		writeError(w, r, apperr.ErrTemporarilyUnavailable)
		return
	}
	if s.redisPing != nil {
		if err := s.redisPing(ctx); err != nil {
			writeError(w, r, apperr.ErrTemporarilyUnavailable)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ready"})
}

func (s *Server) handlePublicConfig(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"gateway_base_url":            s.cfg.GatewayPublicURL,
		"registration_enabled":        s.cfg.AllowRegistration,
		"environment":                 s.cfg.AppEnv,
		"github_oauth_enabled":        s.cfg.GitHubOAuthEnabled() && s.githubOAuth != nil,
		"google_oauth_enabled":        s.cfg.GoogleOAuthEnabled() && s.googleOAuth != nil,
		"lanxin_oauth_enabled":        s.cfg.LanxinOAuthEnabled() && s.lanxinOAuth != nil,
		"github_oauth_signup_enabled": s.cfg.GitHubOAuthAllowSignup,
		"google_oauth_signup_enabled": s.cfg.GoogleOAuthAllowSignup,
		"lanxin_oauth_signup_enabled": s.cfg.LanxinOAuthAllowSignup,
		"email_delivery_enabled":      s.cfg.EmailDeliveryEnabled(),
		"syntropy_issues_enabled":     s.syntropyIssues != nil,
	})
}

func (s *Server) protected(next http.HandlerFunc, mutating bool) http.HandlerFunc {
	return s.requireSession(func(w http.ResponseWriter, r *http.Request) {
		if mutating {
			s.requireCSRF(next)(w, r)
			return
		}
		next(w, r)
	})
}

func (s *Server) requireExternalAccessKeys(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rc, ok := s.requestContext(r)
		if !ok || !rc.Session.User.ExternalAccessKeysEnabled {
			writeError(w, r, apperr.New(http.StatusForbidden, "external_access_keys_disabled", "External access keys are not enabled for this account. Connect through the Syntropy app instead."))
			return
		}
		next(w, r)
	}
}

func (s *Server) admin(next http.HandlerFunc) http.HandlerFunc {
	return s.requireSession(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			s.requireAdmin(next)(w, r)
			return
		}
		s.requireCSRF(s.requireAdmin(next))(w, r)
	})
}

func (s *Server) requireSession(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		raw, err := s.sessionCookie(r)
		if err != nil {
			writeError(w, r, apperr.ErrAuthenticationRequired)
			return
		}
		sessionCtx, err := s.auth.Session(r.Context(), raw)
		if err != nil {
			writeError(w, r, err)
			return
		}
		ctx := context.WithValue(r.Context(), requestContextKey, requestContext{Session: *sessionCtx, SessionRaw: raw})
		next(w, r.WithContext(ctx))
	}
}

func (s *Server) requireCSRF(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rc, ok := s.requestContext(r)
		if !ok {
			writeError(w, r, apperr.ErrAuthenticationRequired)
			return
		}
		if !s.auth.ValidCSRF(rc.SessionRaw, r.Header.Get("X-CSRF-Token")) {
			writeError(w, r, apperr.ErrCSRF)
			return
		}
		next(w, r)
	}
}

func (s *Server) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rc, ok := s.requestContext(r)
		if !ok || !rc.Session.User.IsPlatformAdmin {
			writeError(w, r, apperr.New(403, "admin_required", "Platform administrator access is required."))
			return
		}
		next(w, r)
	}
}

func (s *Server) requestContext(r *http.Request) (requestContext, bool) {
	value, ok := r.Context().Value(requestContextKey).(requestContext)
	return value, ok
}

func (s *Server) sessionCookie(r *http.Request) (string, error) {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil || strings.TrimSpace(cookie.Value) == "" {
		return "", errors.New("missing session")
	}
	return cookie.Value, nil
}

func (s *Server) setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookieName, Value: token, Path: "/", HttpOnly: true,
		Secure: s.cfg.CookieSecure, SameSite: http.SameSiteLaxMode,
		MaxAge: int(s.cfg.SessionTTL.Seconds()),
	})
}

func (s *Server) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookieName, Value: "", Path: "/", HttpOnly: true,
		Secure: s.cfg.CookieSecure, SameSite: http.SameSiteLaxMode, MaxAge: -1,
	})
}

func (s *Server) requestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(r.Header.Get("X-Request-ID"))
		if id == "" || len(id) > 100 {
			id = fmt.Sprintf("req_%d", time.Now().UnixNano())
		}
		w.Header().Set("X-Request-ID", id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestIDKey, id)))
	})
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				s.logger.Error("http panic", "request_id", requestIDFrom(r.Context()), "method", r.Method, "path", r.URL.Path)
				writeError(w, r, apperr.ErrInternal)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'")
		if s.cfg.CookieSecure {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) originCheck(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch || r.Method == http.MethodDelete {
			if site := r.Header.Get("Sec-Fetch-Site"); site == "cross-site" {
				writeError(w, r, apperr.ErrCSRF)
				return
			}
			if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" && strings.TrimRight(origin, "/") != strings.TrimRight(s.cfg.ConsoleOrigin, "/") {
				writeError(w, r, apperr.ErrCSRF)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) bodyLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) serveStatic(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		writeError(w, r, apperr.ErrNotFound)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, r, apperr.ErrNotFound)
		return
	}
	root, err := filepath.Abs(s.cfg.StaticDir)
	if err != nil {
		writeError(w, r, apperr.ErrNotFound)
		return
	}
	cleanPath := filepath.Clean("/" + r.URL.Path)
	target := filepath.Join(root, cleanPath)
	if !strings.HasPrefix(target, root+string(os.PathSeparator)) && target != root {
		writeError(w, r, apperr.ErrNotFound)
		return
	}
	if info, err := os.Stat(target); err == nil && !info.IsDir() {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		http.ServeFile(w, r, target)
		return
	}
	index := filepath.Join(root, "index.html")
	if _, err := os.Stat(index); err != nil {
		writeError(w, r, apperr.ErrNotFound)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFile(w, r, index)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	status := http.StatusInternalServerError
	code := "internal_error"
	message := "An internal error occurred."
	param := ""
	if mapped := apperr.As(err); mapped != nil {
		status = mapped.Status
		code = mapped.Code
		message = mapped.Message
		param = mapped.Param
	}
	if status == http.StatusInternalServerError {
		message = "An internal error occurred."
	}
	writeJSON(w, status, map[string]any{
		"error": map[string]any{
			"type":       errorType(status),
			"code":       code,
			"message":    message,
			"param":      param,
			"request_id": requestIDFrom(r.Context()),
		},
	})
}

func errorType(status int) string {
	if status >= 500 {
		return "server_error"
	}
	if status == http.StatusUnauthorized {
		return "authentication_error"
	}
	return "invalid_request_error"
}

func requestIDFrom(ctx context.Context) string {
	value, _ := ctx.Value(requestIDKey).(string)
	return value
}

func readJSON(r *http.Request, target any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.UseNumber()
	if err := decoder.Decode(target); err != nil {
		return apperr.New(400, "invalid_request", "The request body must be valid JSON.")
	}
	var extra any
	if err := decoder.Decode(&extra); err == nil {
		return apperr.New(400, "invalid_request", "The request body must contain exactly one JSON object.")
	}
	return nil
}

package consoleapi

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/syntropy/model-gateway/internal/apperr"
	"github.com/syntropy/model-gateway/internal/auth"
	"github.com/syntropy/model-gateway/internal/oauth"
	"github.com/syntropy/model-gateway/internal/secure"
)

const oauthStateCookiePrefix = "syntropy_oauth_state_"
const oauthReturnCookieName = "syntropy_oauth_return_to"

type oauthFlow struct {
	provider       string
	implementation oauth.Provider
	allowSignup    bool
}

func (s *Server) handleGitHubOAuthStart(w http.ResponseWriter, r *http.Request) {
	s.handleOAuthStart(w, r, oauthFlow{provider: oauth.ProviderGitHub, implementation: s.githubOAuth, allowSignup: s.cfg.GitHubOAuthAllowSignup})
}

func (s *Server) handleGitHubOAuthCallback(w http.ResponseWriter, r *http.Request) {
	s.handleOAuthCallback(w, r, oauthFlow{provider: oauth.ProviderGitHub, implementation: s.githubOAuth, allowSignup: s.cfg.GitHubOAuthAllowSignup})
}

func (s *Server) handleGoogleOAuthStart(w http.ResponseWriter, r *http.Request) {
	s.handleOAuthStart(w, r, oauthFlow{provider: oauth.ProviderGoogle, implementation: s.googleOAuth, allowSignup: s.cfg.GoogleOAuthAllowSignup})
}

func (s *Server) handleGoogleOAuthCallback(w http.ResponseWriter, r *http.Request) {
	s.handleOAuthCallback(w, r, oauthFlow{provider: oauth.ProviderGoogle, implementation: s.googleOAuth, allowSignup: s.cfg.GoogleOAuthAllowSignup})
}

func (s *Server) handleLanxinOAuthStart(w http.ResponseWriter, r *http.Request) {
	s.handleOAuthStart(w, r, oauthFlow{provider: oauth.ProviderLanxin, implementation: s.lanxinOAuth, allowSignup: s.cfg.LanxinOAuthAllowSignup})
}

func (s *Server) handleLanxinOAuthCallback(w http.ResponseWriter, r *http.Request) {
	s.handleOAuthCallback(w, r, oauthFlow{provider: oauth.ProviderLanxin, implementation: s.lanxinOAuth, allowSignup: s.cfg.LanxinOAuthAllowSignup})
}

func (s *Server) handleOAuthStart(w http.ResponseWriter, r *http.Request, flow oauthFlow) {
	if flow.implementation == nil {
		s.redirectOAuthError(w, r, flow.provider+"_not_configured")
		return
	}
	state, err := secure.RandomURLToken(32)
	if err != nil {
		s.logger.Error("generate OAuth state", "provider", flow.provider, "request_id", requestIDFrom(r.Context()), "error", err)
		s.redirectOAuthError(w, r, "oauth_unavailable")
		return
	}
	s.setOAuthStateCookie(w, flow.provider, state)
	if returnTo := safeReturnTo(r.URL.Query().Get("return_to")); returnTo != "" {
		s.setOAuthReturnCookie(w, returnTo)
	}
	http.Redirect(w, r, flow.implementation.AuthorizationURL(state), http.StatusFound)
}

func (s *Server) handleOAuthCallback(w http.ResponseWriter, r *http.Request, flow oauthFlow) {
	stateCookie, cookieErr := r.Cookie(oauthStateCookieName(flow.provider))
	returnTo := ""
	if cookie, err := r.Cookie(oauthReturnCookieName); err == nil {
		returnTo = safeReturnTo(cookie.Value)
	}
	s.clearOAuthStateCookie(w, flow.provider)
	s.clearOAuthReturnCookie(w)
	if flow.implementation == nil {
		s.redirectOAuthError(w, r, flow.provider+"_not_configured")
		return
	}
	if r.URL.Query().Get("error") != "" {
		s.redirectOAuthError(w, r, flow.provider+"_access_denied")
		return
	}
	state := strings.TrimSpace(r.URL.Query().Get("state"))
	if cookieErr != nil || state == "" || !secure.Equal([]byte(state), []byte(stateCookie.Value)) {
		s.redirectOAuthError(w, r, "oauth_state_invalid")
		return
	}
	code := strings.TrimSpace(r.URL.Query().Get("code"))
	if code == "" || len(code) > 1024 {
		s.redirectOAuthError(w, r, "oauth_code_invalid")
		return
	}
	account, err := flow.implementation.FetchAccount(r.Context(), code)
	if err != nil {
		s.logger.Warn("OAuth account lookup failed", "provider", flow.provider, "request_id", requestIDFrom(r.Context()), "error", err)
		s.redirectOAuthError(w, r, providerOAuthErrorCode(flow.provider, err))
		return
	}
	result, err := s.auth.LoginOAuth(r.Context(), auth.OAuthLoginInput{
		Provider: flow.provider, Subject: account.Subject, Email: account.Email,
		Login: account.Login, DisplayName: account.DisplayName, AllowSignup: flow.allowSignup,
		ClientIP: s.clientIP(r), UserAgent: r.UserAgent(),
	})
	if err != nil {
		s.logger.Warn("OAuth sign-in failed", "provider", flow.provider, "request_id", requestIDFrom(r.Context()), "error", err)
		s.redirectOAuthError(w, r, providerOAuthErrorCode(flow.provider, err))
		return
	}
	s.setSessionCookie(w, result.SessionToken)
	if returnTo == "" {
		returnTo = "/app/overview"
	}
	http.Redirect(w, r, returnTo, http.StatusSeeOther)
}

func (s *Server) redirectOAuthError(w http.ResponseWriter, r *http.Request, code string) {
	location := "/login?oauth_error=" + url.QueryEscape(code)
	http.Redirect(w, r, location, http.StatusSeeOther)
}

func safeReturnTo(raw string) string {
	value := strings.TrimSpace(raw)
	if value == "" || len(value) > 2048 || !strings.HasPrefix(value, "/") || strings.HasPrefix(value, "//") ||
		strings.ContainsAny(value, "\r\n\x00") {
		return ""
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.IsAbs() || parsed.Host != "" || parsed.Fragment != "" {
		return ""
	}
	if parsed.Path != "/authorize" && parsed.Path != "/download" {
		return ""
	}
	return parsed.String()
}

func (s *Server) setOAuthReturnCookie(w http.ResponseWriter, returnTo string) {
	http.SetCookie(w, &http.Cookie{
		Name: oauthReturnCookieName, Value: returnTo, Path: "/", HttpOnly: true,
		Secure: s.cfg.CookieSecure, SameSite: http.SameSiteLaxMode, MaxAge: 600,
	})
}

func (s *Server) clearOAuthReturnCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: oauthReturnCookieName, Value: "", Path: "/", HttpOnly: true,
		Secure: s.cfg.CookieSecure, SameSite: http.SameSiteLaxMode, MaxAge: -1,
	})
}

func oauthStateCookieName(provider string) string {
	return oauthStateCookiePrefix + provider
}

func (s *Server) setOAuthStateCookie(w http.ResponseWriter, provider, state string) {
	http.SetCookie(w, &http.Cookie{
		Name: oauthStateCookieName(provider), Value: state, Path: "/api/v1/auth/" + provider,
		HttpOnly: true, Secure: s.cfg.CookieSecure, SameSite: http.SameSiteLaxMode, MaxAge: 600,
	})
}

func (s *Server) clearOAuthStateCookie(w http.ResponseWriter, provider string) {
	http.SetCookie(w, &http.Cookie{
		Name: oauthStateCookieName(provider), Value: "", Path: "/api/v1/auth/" + provider,
		HttpOnly: true, Secure: s.cfg.CookieSecure, SameSite: http.SameSiteLaxMode, MaxAge: -1,
	})
}

func providerOAuthErrorCode(provider string, err error) string {
	var providerErr *oauth.Error
	if errors.As(err, &providerErr) {
		switch providerErr.Code {
		case oauth.ErrorEmailUnverified, oauth.ErrorGoogleEmailUnverified:
			return provider + "_email_unverified"
		case oauth.ErrorProfileInvalid, oauth.ErrorGoogleProfileInvalid, oauth.ErrorLanxinProfileInvalid:
			return provider + "_profile_invalid"
		default:
			return provider + "_oauth_failed"
		}
	}
	if mapped := apperr.As(err); mapped != nil {
		switch mapped.Code {
		case "oauth_signup_disabled":
			return provider + "_signup_disabled"
		case "oauth_identity_conflict":
			return provider + "_identity_conflict"
		case "oauth_invalid_email", "oauth_invalid_account":
			return provider + "_invalid_account"
		case "user_suspended", "tenant_suspended":
			return mapped.Code
		case "rate_limit_exceeded":
			return "oauth_rate_limited"
		case "temporarily_unavailable":
			return "oauth_unavailable"
		}
	}
	return "oauth_unavailable"
}

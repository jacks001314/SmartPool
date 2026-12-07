package consoleapi

import (
	"net/http"
	"strings"

	"github.com/syntropy/model-gateway/internal/apperr"
	"github.com/syntropy/model-gateway/internal/auth"
	"github.com/syntropy/model-gateway/internal/store"
)

type registerRequest struct {
	Email       string `json:"email"`
	Password    string `json:"password"`
	DisplayName string `json:"display_name"`
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.AllowRegistration {
		writeError(w, r, apperr.New(403, "registration_disabled", "Registration is disabled on this gateway."))
		return
	}
	var input registerRequest
	if err := readJSON(r, &input); err != nil {
		writeError(w, r, err)
		return
	}
	result, err := s.auth.Register(r.Context(), auth.RegisterInput{
		Email: input.Email, Password: input.Password, DisplayName: input.DisplayName, ClientIP: s.clientIP(r),
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	payload := map[string]any{"message": "If the address can be registered, a verification email has been sent."}
	if result.VerificationToken != "" {
		payload["verification_token"] = result.VerificationToken
	}
	writeJSON(w, http.StatusAccepted, payload)
}

func (s *Server) handleVerifyEmail(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Token string `json:"token"`
	}
	if err := readJSON(r, &input); err != nil {
		writeError(w, r, err)
		return
	}
	if err := s.auth.VerifyEmail(r.Context(), input.Token); err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": "Email verified. You can sign in now."})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := readJSON(r, &input); err != nil {
		writeError(w, r, err)
		return
	}
	result, err := s.auth.Login(r.Context(), auth.LoginInput{
		Email: input.Email, Password: input.Password, ClientIP: s.clientIP(r), UserAgent: r.UserAgent(),
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	s.setSessionCookie(w, result.SessionToken)
	writeJSON(w, http.StatusOK, sessionView(result.Context, result.CSRF))
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	rc, _ := s.requestContext(r)
	_ = s.auth.Logout(r.Context(), rc.Session.Session.ID)
	s.clearSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]any{"message": "Signed out."})
}

func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	rc, ok := s.requestContext(r)
	if !ok {
		writeError(w, r, apperr.ErrAuthenticationRequired)
		return
	}
	writeJSON(w, http.StatusOK, sessionView(rc.Session, s.auth.CSRFForToken(rc.SessionRaw)))
}

func (s *Server) handleUpdateMe(w http.ResponseWriter, r *http.Request) {
	rc, _ := s.requestContext(r)
	var input struct {
		DisplayName string `json:"display_name"`
	}
	if err := readJSON(r, &input); err != nil {
		writeError(w, r, err)
		return
	}
	if err := s.auth.UpdateProfile(r.Context(), rc.Session.User.ID, input.DisplayName); err != nil {
		writeError(w, r, err)
		return
	}
	user, err := s.store.GetUserByID(r.Context(), rc.Session.User.ID)
	if err != nil {
		writeError(w, r, apperr.ErrInternal)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": userView(*user)})
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	rc, _ := s.requestContext(r)
	var input struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := readJSON(r, &input); err != nil {
		writeError(w, r, err)
		return
	}
	if err := s.auth.ChangePassword(r.Context(), rc.Session.User.ID, rc.Session.Session.ID, input.CurrentPassword, input.NewPassword); err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": "Password changed. Other sessions were signed out."})
}

func (s *Server) handleListSessions(w http.ResponseWriter, r *http.Request) {
	rc, _ := s.requestContext(r)
	sessions, err := s.auth.ListSessions(r.Context(), rc.Session.User.ID)
	if err != nil {
		writeError(w, r, apperr.ErrInternal)
		return
	}
	data := make([]map[string]any, 0, len(sessions))
	for _, session := range sessions {
		data = append(data, map[string]any{
			"id": session.ID, "user_agent": session.UserAgent, "created_at": session.CreatedAt,
			"last_seen_at": session.LastSeenAt, "expires_at": session.ExpiresAt,
			"is_current": session.ID == rc.Session.Session.ID,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": data})
}

func (s *Server) handleRevokeSession(w http.ResponseWriter, r *http.Request) {
	rc, _ := s.requestContext(r)
	if err := s.auth.RevokeSession(r.Context(), rc.Session.User.ID, r.PathValue("id")); err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": "Session revoked."})
}

func (s *Server) handlePasswordResetRequest(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Email string `json:"email"`
	}
	if err := readJSON(r, &input); err != nil {
		writeError(w, r, err)
		return
	}
	token, err := s.auth.RequestPasswordReset(r.Context(), input.Email)
	if err != nil {
		writeError(w, r, err)
		return
	}
	payload := map[string]any{"message": "If the account exists, a password reset email has been sent."}
	if token != "" {
		payload["reset_token"] = token
	}
	writeJSON(w, http.StatusAccepted, payload)
}

func (s *Server) handlePasswordResetConfirm(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Token       string `json:"token"`
		NewPassword string `json:"new_password"`
	}
	if err := readJSON(r, &input); err != nil {
		writeError(w, r, err)
		return
	}
	if err := s.auth.ResetPassword(r.Context(), input.Token, input.NewPassword); err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": "Password reset. Sign in with the new password."})
}

func sessionView(ctx store.SessionContext, csrf string) map[string]any {
	return map[string]any{
		"user":       userView(ctx.User),
		"tenant":     map[string]any{"id": ctx.Tenant.ID, "name": ctx.Tenant.Name, "kind": ctx.Tenant.Kind, "status": ctx.Tenant.Status},
		"csrf_token": csrf,
		"session":    map[string]any{"id": ctx.Session.ID, "expires_at": ctx.Session.ExpiresAt, "created_at": ctx.Session.CreatedAt},
	}
}

func (s *Server) clientIP(r *http.Request) string {
	if !s.cfg.TrustProxyHeaders {
		host := r.RemoteAddr
		if index := strings.LastIndex(host, ":"); index >= 0 {
			host = host[:index]
		}
		return host
	}
	if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
		parts := strings.Split(forwarded, ",")
		return strings.TrimSpace(parts[0])
	}
	if realIP := r.Header.Get("X-Real-IP"); realIP != "" {
		return strings.TrimSpace(realIP)
	}
	host := r.RemoteAddr
	if index := strings.LastIndex(host, ":"); index >= 0 {
		host = host[:index]
	}
	return host
}

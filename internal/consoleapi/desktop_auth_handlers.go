package consoleapi

import (
	"net/http"
	"strings"

	"github.com/syntropy/model-gateway/internal/apperr"
	"github.com/syntropy/model-gateway/internal/desktauth"
)

func (s *Server) handleDeviceAuthorizationStart(w http.ResponseWriter, r *http.Request) {
	if s.deskAuth == nil {
		writeError(w, r, apperr.ErrTemporarilyUnavailable)
		return
	}
	var input desktauth.StartInput
	if err := readJSON(r, &input); err != nil {
		writeError(w, r, err)
		return
	}
	result, err := s.deskAuth.Start(r.Context(), input)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

func (s *Server) handleOAuthAuthorizeInfo(w http.ResponseWriter, r *http.Request) {
	if s.deskAuth == nil {
		writeError(w, r, apperr.ErrTemporarilyUnavailable)
		return
	}
	info, err := s.deskAuth.Info(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"authorization": info})
}

func (s *Server) handleOAuthAuthorizeApprove(w http.ResponseWriter, r *http.Request) {
	rc, _ := s.requestContext(r)
	if s.deskAuth == nil {
		writeError(w, r, apperr.ErrTemporarilyUnavailable)
		return
	}
	result, err := s.deskAuth.Approve(r.Context(), r.PathValue("id"), rc.Session.User.ID, rc.Session.Tenant.ID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleOAuthAuthorizeDeny(w http.ResponseWriter, r *http.Request) {
	if s.deskAuth == nil {
		writeError(w, r, apperr.ErrTemporarilyUnavailable)
		return
	}
	if err := s.deskAuth.Deny(r.Context(), r.PathValue("id")); err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": "Authorization denied."})
}

func (s *Server) handleOAuthToken(w http.ResponseWriter, r *http.Request) {
	if s.deskAuth == nil {
		writeError(w, r, apperr.ErrTemporarilyUnavailable)
		return
	}
	var input desktauth.ExchangeInput
	if err := readJSON(r, &input); err != nil {
		writeError(w, r, err)
		return
	}
	result, err := s.deskAuth.Exchange(r.Context(), input)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleOAuthRefresh(w http.ResponseWriter, r *http.Request) {
	if s.deskAuth == nil {
		writeError(w, r, apperr.ErrTemporarilyUnavailable)
		return
	}
	var input struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := readJSON(r, &input); err != nil {
		writeError(w, r, err)
		return
	}
	result, err := s.deskAuth.Refresh(r.Context(), input.RefreshToken)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleOAuthRevoke(w http.ResponseWriter, r *http.Request) {
	if s.deskAuth == nil {
		writeError(w, r, apperr.ErrTemporarilyUnavailable)
		return
	}
	var input struct {
		RefreshToken string `json:"refresh_token"`
		Token        string `json:"token"`
	}
	if err := readJSON(r, &input); err != nil {
		writeError(w, r, err)
		return
	}
	token := strings.TrimSpace(input.RefreshToken)
	if token == "" {
		token = strings.TrimSpace(input.Token)
	}
	if err := s.deskAuth.Revoke(r.Context(), token); err != nil {
		writeError(w, r, apperr.ErrInternal)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": "Authorization revoked."})
}

func (s *Server) handleAccountModels(w http.ResponseWriter, r *http.Request) {
	principal, err := s.gateway.Authenticate(r.Context(), r.Header.Get("Authorization"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	routes, err := s.gateway.ListModels(r.Context(), principal)
	if err != nil {
		writeError(w, r, err)
		return
	}
	data := make([]modelDTO, 0, len(routes))
	for _, route := range routes {
		data = append(data, modelView(route))
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": data})
}

func (s *Server) handleDesktopGrants(w http.ResponseWriter, r *http.Request) {
	rc, _ := s.requestContext(r)
	if s.deskAuth == nil {
		writeError(w, r, apperr.ErrTemporarilyUnavailable)
		return
	}
	grants, err := s.deskAuth.Grants(r.Context(), rc.Session.User.ID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": grants})
}

func (s *Server) handleRevokeDesktopGrant(w http.ResponseWriter, r *http.Request) {
	rc, _ := s.requestContext(r)
	if s.deskAuth == nil {
		writeError(w, r, apperr.ErrTemporarilyUnavailable)
		return
	}
	if err := s.deskAuth.RevokeGrant(r.Context(), rc.Session.User.ID, r.PathValue("id")); err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": "Desktop authorization revoked."})
}

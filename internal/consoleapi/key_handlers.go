package consoleapi

import (
	"net/http"
	"strings"
	"time"

	"github.com/syntropy/model-gateway/internal/accesskeys"
	"github.com/syntropy/model-gateway/internal/apperr"
	"github.com/syntropy/model-gateway/internal/store"
)

type accessKeyRequest struct {
	Name                string   `json:"name"`
	AllowedModels       []string `json:"allowed_models"`
	MonthlyBudgetMicros *int64   `json:"monthly_budget_micros"`
	RPMLimit            *int     `json:"rpm_limit"`
	ConcurrencyLimit    *int     `json:"concurrency_limit"`
	ExpiresAt           string   `json:"expires_at"`
}

func (s *Server) handleListAccessKeys(w http.ResponseWriter, r *http.Request) {
	rc, _ := s.requestContext(r)
	keys, err := s.accessKeys.List(r.Context(), rc.Session.Tenant.ID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	data := make([]accessKeyDTO, 0, len(keys))
	for _, key := range keys {
		data = append(data, keyView(key, s.now()))
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": data})
}

func (s *Server) handleGetAccessKey(w http.ResponseWriter, r *http.Request) {
	rc, _ := s.requestContext(r)
	key, err := s.accessKeys.Get(r.Context(), rc.Session.Tenant.ID, r.PathValue("id"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"access_key": keyView(*key, s.now())})
}

func (s *Server) handleCreateAccessKey(w http.ResponseWriter, r *http.Request) {
	rc, _ := s.requestContext(r)
	var input accessKeyRequest
	if err := readJSON(r, &input); err != nil {
		writeError(w, r, err)
		return
	}
	expiresAt, err := parseExpiry(input.ExpiresAt)
	if err != nil {
		writeError(w, r, err)
		return
	}
	result, err := s.accessKeys.Create(r.Context(), rc.Session.Tenant.ID, rc.Session.User.ID, accesskeys.CreateInput{
		Name: input.Name, AllowedModels: input.AllowedModels, MonthlyBudgetMicros: input.MonthlyBudgetMicros,
		RPMLimit: input.RPMLimit, ConcurrencyLimit: input.ConcurrencyLimit, ExpiresAt: expiresAt,
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"access_key": keyView(result.Key, s.now()),
		"secret":     result.Secret,
	})
}

func (s *Server) handleUpdateAccessKey(w http.ResponseWriter, r *http.Request) {
	rc, _ := s.requestContext(r)
	var input accessKeyRequest
	if err := readJSON(r, &input); err != nil {
		writeError(w, r, err)
		return
	}
	expiresAt, err := parseExpiry(input.ExpiresAt)
	if err != nil {
		writeError(w, r, err)
		return
	}
	key, err := s.accessKeys.Update(r.Context(), rc.Session.Tenant.ID, rc.Session.User.ID, r.PathValue("id"), accesskeys.CreateInput{
		Name: input.Name, AllowedModels: input.AllowedModels, MonthlyBudgetMicros: input.MonthlyBudgetMicros,
		RPMLimit: input.RPMLimit, ConcurrencyLimit: input.ConcurrencyLimit, ExpiresAt: expiresAt,
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"access_key": keyView(*key, s.now())})
}

func (s *Server) handleRevokeAccessKey(w http.ResponseWriter, r *http.Request) {
	rc, _ := s.requestContext(r)
	if err := s.accessKeys.Revoke(r.Context(), rc.Session.Tenant.ID, rc.Session.User.ID, r.PathValue("id")); err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": "Access key revoked."})
}

func (s *Server) handleDeleteAccessKey(w http.ResponseWriter, r *http.Request) {
	rc, _ := s.requestContext(r)
	if err := s.accessKeys.Delete(r.Context(), rc.Session.Tenant.ID, rc.Session.User.ID, r.PathValue("id")); err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": "Access key deleted."})
}

func (s *Server) handleAccessKeyUsage(w http.ResponseWriter, r *http.Request) {
	rc, _ := s.requestContext(r)
	from, to, err := parseRange(r, 30*24*time.Hour)
	if err != nil {
		writeError(w, r, err)
		return
	}
	events, _, err := s.store.ListRequestEvents(r.Context(), rc.Session.Tenant.ID, store.RequestFilter{
		From: &from, To: &to, AccessKeyID: r.PathValue("id"), Limit: 1000,
	})
	if err != nil {
		writeError(w, r, apperr.ErrInternal)
		return
	}
	writeJSON(w, http.StatusOK, summarizeEvents(events))
}

func parseExpiry(raw string) (*time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	formats := []string{time.RFC3339, "2006-01-02T15:04", "2006-01-02"}
	for _, format := range formats {
		if parsed, err := time.Parse(format, raw); err == nil {
			value := parsed.UTC()
			return &value, nil
		}
	}
	return nil, apperr.WithParam(400, "invalid_expiry", "Expiry must be a valid ISO date.", "expires_at")
}

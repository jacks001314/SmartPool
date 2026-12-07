package consoleapi

import (
	"net/http"

	"github.com/syntropy/model-gateway/internal/apperr"
	"github.com/syntropy/model-gateway/internal/connections"
	"github.com/syntropy/model-gateway/internal/store"
)

func (s *Server) handleAdminPlatformConnections(w http.ResponseWriter, r *http.Request) {
	items, err := s.connections.ListPlatform(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	routes, err := s.store.ListModelRoutes(r.Context(), true)
	if err != nil {
		writeError(w, r, apperr.ErrInternal)
		return
	}
	models, err := s.store.ListPlatformConnectionModels(r.Context())
	if err != nil {
		writeError(w, r, apperr.ErrInternal)
		return
	}
	data := make([]connectionDTO, 0, len(items))
	for _, item := range items {
		data = append(data, connectionView(item, routes, models, nil, s.now()))
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": data})
}

func (s *Server) handleAdminCreatePlatformConnection(w http.ResponseWriter, r *http.Request) {
	rc, _ := s.requestContext(r)
	var input struct {
		Provider string `json:"provider"`
		Label    string `json:"label"`
		APIKey   string `json:"api_key"`
		BaseURL  string `json:"base_url"`
		Priority int    `json:"priority"`
		Weight   int    `json:"weight"`
	}
	if err := readJSON(r, &input); err != nil {
		writeError(w, r, err)
		return
	}
	connection, err := s.connections.Create(r.Context(), rc.Session.Tenant.ID, rc.Session.User.ID, connections.CreateInput{
		Provider: input.Provider, Label: input.Label, APIKey: input.APIKey, BaseURL: input.BaseURL,
		Scope: store.ConnectionScopePlatform, Priority: input.Priority, Weight: input.Weight,
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	models, _ := s.store.ListPlatformConnectionModels(r.Context())
	routes, _ := s.store.ListModelRoutes(r.Context(), true)
	writeJSON(w, http.StatusCreated, map[string]any{
		"connection": connectionView(*connection, routes, models, nil, s.now()),
	})
}

func (s *Server) handleAdminUpdatePlatformRouting(w http.ResponseWriter, r *http.Request) {
	rc, _ := s.requestContext(r)
	var input struct {
		Priority int `json:"priority"`
		Weight   int `json:"weight"`
	}
	if err := readJSON(r, &input); err != nil {
		writeError(w, r, err)
		return
	}
	connection, err := s.connections.UpdateRouting(r.Context(), rc.Session.Tenant.ID, rc.Session.User.ID, r.PathValue("id"), input.Priority, input.Weight)
	if err != nil {
		writeError(w, r, err)
		return
	}
	models, _ := s.store.ListPlatformConnectionModels(r.Context())
	routes, _ := s.store.ListModelRoutes(r.Context(), true)
	writeJSON(w, http.StatusOK, map[string]any{
		"connection": connectionView(*connection, routes, models, nil, s.now()),
	})
}

func (s *Server) handleAdminVerifyPlatformConnection(w http.ResponseWriter, r *http.Request) {
	rc, _ := s.requestContext(r)
	current, err := s.connections.GetPlatform(r.Context(), rc.Session.Tenant.ID, r.PathValue("id"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	connection, err := s.connections.Verify(r.Context(), rc.Session.Tenant.ID, rc.Session.User.ID, current.ID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	models, _ := s.store.ListPlatformConnectionModels(r.Context())
	routes, _ := s.store.ListModelRoutes(r.Context(), true)
	writeJSON(w, http.StatusOK, map[string]any{
		"connection": connectionView(*connection, routes, models, nil, s.now()),
	})
}

func (s *Server) handleAdminDeletePlatformConnection(w http.ResponseWriter, r *http.Request) {
	rc, _ := s.requestContext(r)
	current, err := s.connections.GetPlatform(r.Context(), rc.Session.Tenant.ID, r.PathValue("id"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := s.connections.Delete(r.Context(), rc.Session.Tenant.ID, rc.Session.User.ID, current.ID); err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": "Platform connection deleted."})
}

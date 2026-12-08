package consoleapi

import (
	"context"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/syntropy/model-gateway/internal/apperr"
	"github.com/syntropy/model-gateway/internal/connections"
	"github.com/syntropy/model-gateway/internal/modelcatalog"
	"github.com/syntropy/model-gateway/internal/store"
)

func (s *Server) handleProviders(w http.ResponseWriter, r *http.Request) {
	routes, err := s.store.ListModelRoutes(r.Context(), false)
	if err != nil {
		writeError(w, r, apperr.ErrInternal)
		return
	}
	providers := []map[string]any{
		{"id": "openai", "name": "OpenAI", "base_url": s.providerBaseURL("openai"), "key_hint": "sk-...",
			"models": modelsForProvider(routes, "openai")},
		{"id": "deepseek", "name": "DeepSeek", "base_url": s.providerBaseURL("deepseek"), "key_hint": "sk-...",
			"models": modelsForProvider(routes, "deepseek")},
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": providers})
}

func (s *Server) handleListConnections(w http.ResponseWriter, r *http.Request) {
	rc, _ := s.requestContext(r)
	items, err := s.connections.List(r.Context(), rc.Session.Tenant.ID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	routes, err := s.store.ListModelRoutes(r.Context(), true)
	if err != nil {
		writeError(w, r, apperr.ErrInternal)
		return
	}
	connectionModels, err := s.store.ListConnectionModels(r.Context(), rc.Session.Tenant.ID)
	if err != nil {
		writeError(w, r, apperr.ErrInternal)
		return
	}
	metrics, err := s.connectionMetrics(r.Context(), rc.Session.Tenant.ID)
	if err != nil {
		writeError(w, r, apperr.ErrInternal)
		return
	}
	data := make([]connectionDTO, 0, len(items))
	for _, item := range items {
		data = append(data, connectionView(item, routes, connectionModels, metrics[item.ID], s.now()))
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": data})
}

func (s *Server) handleGetConnection(w http.ResponseWriter, r *http.Request) {
	rc, _ := s.requestContext(r)
	connection, err := s.connections.Get(r.Context(), rc.Session.Tenant.ID, r.PathValue("id"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"connection": s.connectionDTO(r.Context(), rc.Session.Tenant.ID, connection)})
}

func (s *Server) handleCreateConnection(w http.ResponseWriter, r *http.Request) {
	rc, _ := s.requestContext(r)
	var input struct {
		Provider string `json:"provider"`
		Label    string `json:"label"`
		APIKey   string `json:"api_key"`
		BaseURL  string `json:"base_url"`
	}
	if err := readJSON(r, &input); err != nil {
		writeError(w, r, err)
		return
	}
	connection, err := s.connections.Create(r.Context(), rc.Session.Tenant.ID, rc.Session.User.ID, connections.CreateInput{
		Provider: input.Provider, Label: input.Label, APIKey: input.APIKey, BaseURL: input.BaseURL,
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"connection": s.connectionDTO(r.Context(), rc.Session.Tenant.ID, connection)})
}

func (s *Server) handleUpdateConnection(w http.ResponseWriter, r *http.Request) {
	rc, _ := s.requestContext(r)
	var input struct {
		Label   string `json:"label"`
		BaseURL string `json:"base_url"`
		Enabled *bool  `json:"enabled"`
	}
	if err := readJSON(r, &input); err != nil {
		writeError(w, r, err)
		return
	}
	current, err := s.connections.Get(r.Context(), rc.Session.Tenant.ID, r.PathValue("id"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	if input.Label == "" {
		input.Label = current.Label
	}
	if input.BaseURL == "" {
		input.BaseURL = current.BaseURL
	}
	enabled := current.Enabled
	if input.Enabled != nil {
		enabled = *input.Enabled
	}
	connection, err := s.connections.Update(r.Context(), rc.Session.Tenant.ID, rc.Session.User.ID, current.ID, connections.UpdateInput{
		Label: input.Label, BaseURL: input.BaseURL, Enabled: enabled,
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"connection": s.connectionDTO(r.Context(), rc.Session.Tenant.ID, connection)})
}

func (s *Server) handleVerifyConnection(w http.ResponseWriter, r *http.Request) {
	rc, _ := s.requestContext(r)
	connection, err := s.connections.Verify(r.Context(), rc.Session.Tenant.ID, rc.Session.User.ID, r.PathValue("id"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"connection": s.connectionDTO(r.Context(), rc.Session.Tenant.ID, connection)})
}

func (s *Server) handleRotateSecret(w http.ResponseWriter, r *http.Request) {
	rc, _ := s.requestContext(r)
	var input struct {
		APIKey string `json:"api_key"`
	}
	if err := readJSON(r, &input); err != nil {
		writeError(w, r, err)
		return
	}
	connection, err := s.connections.RotateSecret(r.Context(), rc.Session.Tenant.ID, rc.Session.User.ID, r.PathValue("id"), input.APIKey)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"connection": s.connectionDTO(r.Context(), rc.Session.Tenant.ID, connection)})
}

func (s *Server) handleDisableConnection(w http.ResponseWriter, r *http.Request) {
	rc, _ := s.requestContext(r)
	if err := s.connections.Disable(r.Context(), rc.Session.Tenant.ID, rc.Session.User.ID, r.PathValue("id")); err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": "Connection disabled."})
}

func (s *Server) handleEnableConnection(w http.ResponseWriter, r *http.Request) {
	rc, _ := s.requestContext(r)
	current, err := s.connections.Get(r.Context(), rc.Session.Tenant.ID, r.PathValue("id"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	connection, err := s.connections.Update(r.Context(), rc.Session.Tenant.ID, rc.Session.User.ID, current.ID, connections.UpdateInput{
		Label: current.Label, BaseURL: current.BaseURL, Enabled: true,
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"connection": s.connectionDTO(r.Context(), rc.Session.Tenant.ID, connection)})
}

func (s *Server) handleDeleteConnection(w http.ResponseWriter, r *http.Request) {
	rc, _ := s.requestContext(r)
	if err := s.connections.Delete(r.Context(), rc.Session.Tenant.ID, rc.Session.User.ID, r.PathValue("id")); err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": "Connection deleted."})
}

func (s *Server) handleConnectionModels(w http.ResponseWriter, r *http.Request) {
	rc, _ := s.requestContext(r)
	models, err := s.connections.Models(r.Context(), rc.Session.Tenant.ID, r.PathValue("id"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	data := make([]map[string]any, 0, len(models))
	for _, model := range models {
		data = append(data, map[string]any{"id": model})
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": data})
}

func (s *Server) handleListModels(w http.ResponseWriter, r *http.Request) {
	rc, _ := s.requestContext(r)
	ownedRoutes, err := modelcatalog.AvailableRoutes(r.Context(), s.store, rc.Session.Tenant.ID, store.CredentialSourceOwned)
	if err != nil {
		writeError(w, r, apperr.ErrInternal)
		return
	}
	platformRoutes, err := modelcatalog.AvailableRoutes(r.Context(), s.store, "", store.CredentialSourcePlatform)
	if err != nil {
		writeError(w, r, apperr.ErrInternal)
		return
	}
	type availableModel struct {
		route   store.ModelRoute
		sources []string
	}
	models := make(map[string]availableModel, len(ownedRoutes)+len(platformRoutes))
	for _, route := range platformRoutes {
		models[route.PublicModelID] = availableModel{route: route, sources: []string{"platform"}}
	}
	for _, route := range ownedRoutes {
		item := models[route.PublicModelID]
		item.route = route
		item.sources = append(item.sources, "personal")
		models[route.PublicModelID] = item
	}
	ids := make([]string, 0, len(models))
	for id := range models {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	data := make([]modelDTO, 0, len(ids))
	for _, id := range ids {
		item := models[id]
		view := modelView(item.route)
		view.Sources = item.sources
		data = append(data, view)
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": data})
}

func (s *Server) connectionMetrics(ctx context.Context, tenantID string) (map[string]*store.ConnectionMetrics, error) {
	items, err := s.store.ConnectionMetrics(ctx, tenantID, s.now().Add(-24*time.Hour))
	if err != nil {
		return nil, err
	}
	result := make(map[string]*store.ConnectionMetrics, len(items))
	for index := range items {
		result[items[index].ConnectionID] = &items[index]
	}
	return result, nil
}

func (s *Server) connectionDTO(ctx context.Context, tenantID string, connection *store.ProviderConnection) connectionDTO {
	routes, _ := s.store.ListModelRoutes(ctx, true)
	connectionModels, _ := s.store.ListConnectionModels(ctx, tenantID)
	return connectionView(*connection, routes, connectionModels, s.connectionMetric(ctx, tenantID, connection.ID), s.now())
}

func (s *Server) connectionMetric(ctx context.Context, tenantID, connectionID string) *store.ConnectionMetrics {
	metrics, err := s.connectionMetrics(ctx, tenantID)
	if err != nil {
		return nil
	}
	return metrics[connectionID]
}

func (s *Server) providerBaseURL(provider string) string {
	switch strings.ToLower(provider) {
	case "deepseek":
		if s.cfg.DeepSeekBaseURL != "" {
			return s.cfg.DeepSeekBaseURL
		}
		return "https://api.deepseek.com/v1"
	default:
		if s.cfg.OpenAIBaseURL != "" {
			return s.cfg.OpenAIBaseURL
		}
		return "https://api.openai.com/v1"
	}
}

func modelsForProvider(routes []store.ModelRoute, provider string) []string {
	result := make([]string, 0)
	for _, route := range routes {
		if route.Provider == provider && route.Enabled {
			result = append(result, route.PublicModelID)
		}
	}
	return result
}

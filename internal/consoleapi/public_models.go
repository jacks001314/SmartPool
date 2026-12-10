package consoleapi

import (
	"net/http"
	"sort"

	"github.com/syntropy/model-gateway/internal/apperr"
	"github.com/syntropy/model-gateway/internal/modelcatalog"
	"github.com/syntropy/model-gateway/internal/store"
)

type publicModelDTO struct {
	ID            string   `json:"id"`
	Label         string   `json:"label"`
	Provider      string   `json:"provider"`
	Context       string   `json:"context"`
	ContextWindow int      `json:"context_window"`
	Abilities     []string `json:"abilities"`
}

func (s *Server) handlePublicModels(w http.ResponseWriter, r *http.Request) {
	routes, err := modelcatalog.AvailableRoutes(r.Context(), s.store, "", store.CredentialSourcePlatform)
	if err != nil {
		writeError(w, r, apperr.ErrInternal)
		return
	}
	models := make([]publicModelDTO, 0, len(routes))
	for _, route := range routes {
		view := modelView(route)
		models = append(models, publicModelDTO{ID: view.ID, Label: view.Label, Provider: view.Provider, Context: view.Context, ContextWindow: view.ContextWindow, Abilities: view.Abilities})
	}
	sort.Slice(models, func(i, j int) bool { return models[i].ID < models[j].ID })
	writeJSON(w, http.StatusOK, map[string]any{"data": models})
}

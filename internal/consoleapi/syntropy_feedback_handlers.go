package consoleapi

import (
	"net/http"
	"strconv"
	"time"

	"github.com/syntropy/model-gateway/internal/apperr"
)

func (s *Server) handleAdminSyntropyFeedback(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	items, err := s.store.ListSyntropyFeedback(r.Context(), limit)
	if err != nil {
		writeError(w, r, apperr.ErrInternal)
		return
	}
	stats, err := s.store.SyntropyFeedbackStats(r.Context(), s.now().Add(-24*time.Hour))
	if err != nil {
		writeError(w, r, apperr.ErrInternal)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": items, "stats": stats})
}

package consoleapi

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/syntropy/model-gateway/internal/apperr"
	"github.com/syntropy/model-gateway/internal/ids"
	"github.com/syntropy/model-gateway/internal/modelcatalog"
	"github.com/syntropy/model-gateway/internal/store"
)

func (s *Server) handleAdminUsers(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	users, err := s.store.ListUsers(r.Context(), r.URL.Query().Get("q"), limit)
	if err != nil {
		writeError(w, r, apperr.ErrInternal)
		return
	}
	usage, _ := s.store.AdminUserUsage(r.Context(), s.now().Add(-30*24*time.Hour))
	data := make([]userDTO, 0, len(users))
	for _, user := range users {
		view := userView(user)
		if summary, ok := usage[user.ID]; ok {
			item := summary
			view.Usage = &item
		}
		data = append(data, view)
	}
	stats, _ := s.store.AdminStats(r.Context(), s.now().Add(-24*time.Hour))
	writeJSON(w, http.StatusOK, map[string]any{"data": data, "stats": stats})
}

func (s *Server) handleAdminSuspendUser(w http.ResponseWriter, r *http.Request) {
	s.setUserStatus(w, r, store.UserSuspended, "admin.user_suspended", "User suspended.")
}

func (s *Server) handleAdminRestoreUser(w http.ResponseWriter, r *http.Request) {
	s.setUserStatus(w, r, store.UserActive, "admin.user_restored", "User restored.")
}

func (s *Server) handleAdminSetPlatformAdmin(w http.ResponseWriter, r *http.Request) {
	rc, _ := s.requestContext(r)
	var input struct {
		Enabled *bool `json:"enabled"`
	}
	if err := readJSON(r, &input); err != nil {
		writeError(w, r, err)
		return
	}
	if input.Enabled == nil {
		writeError(w, r, apperr.WithParam(400, "invalid_request", "Specify whether platform administrator access is enabled.", "enabled"))
		return
	}
	userID := r.PathValue("id")
	if !*input.Enabled && userID == rc.Session.User.ID {
		writeError(w, r, apperr.New(400, "cannot_remove_own_admin", "Platform administrators cannot remove their own administrator access."))
		return
	}
	target, err := s.store.GetUserByID(r.Context(), userID)
	if err != nil {
		writeError(w, r, apperr.ErrNotFound)
		return
	}
	if *input.Enabled && target.Status != store.UserActive {
		writeError(w, r, apperr.WithParam(400, "user_not_active", "Only active users can become platform administrators.", "enabled"))
		return
	}
	if err := s.store.SetUserPlatformAdmin(r.Context(), userID, *input.Enabled, s.now()); err != nil {
		writeError(w, r, apperr.ErrNotFound)
		return
	}
	action := "admin.platform_admin_revoked"
	summary := "Platform administrator access removed."
	if *input.Enabled {
		action = "admin.platform_admin_granted"
		summary = "Platform administrator access granted."
	}
	_ = s.store.CreateAuditLog(r.Context(), &store.AuditLog{
		ID: ids.New("aud_"), ActorUserID: rc.Session.User.ID, Action: action, TargetType: "user",
		TargetID: userID, Summary: summary, RequestID: requestIDFrom(r.Context()), CreatedAt: s.now(),
	})
	writeJSON(w, http.StatusOK, map[string]any{"message": summary, "isPlatformAdmin": *input.Enabled})
}

func (s *Server) handleAdminSetExternalAccessKeys(w http.ResponseWriter, r *http.Request) {
	rc, _ := s.requestContext(r)
	var input struct {
		Enabled bool `json:"enabled"`
	}
	if err := readJSON(r, &input); err != nil {
		writeError(w, r, err)
		return
	}
	userID := r.PathValue("id")
	if err := s.store.SetUserExternalAccessKeys(r.Context(), userID, input.Enabled, s.now()); err != nil {
		writeError(w, r, apperr.ErrNotFound)
		return
	}
	action := "admin.external_access_keys_disabled"
	summary := "External access keys disabled."
	if input.Enabled {
		action = "admin.external_access_keys_enabled"
		summary = "External access keys enabled."
	}
	_ = s.store.CreateAuditLog(r.Context(), &store.AuditLog{
		ID: ids.New("aud_"), ActorUserID: rc.Session.User.ID, Action: action, TargetType: "user",
		TargetID: userID, Summary: summary, RequestID: requestIDFrom(r.Context()), CreatedAt: s.now(),
	})
	writeJSON(w, http.StatusOK, map[string]any{"message": summary})
}

func (s *Server) setUserStatus(w http.ResponseWriter, r *http.Request, status, action, summary string) {
	rc, _ := s.requestContext(r)
	userID := r.PathValue("id")
	if status == store.UserSuspended && userID == rc.Session.User.ID {
		writeError(w, r, apperr.New(400, "cannot_suspend_self", "Platform administrators cannot suspend their own account."))
		return
	}
	if err := s.store.SetUserStatus(r.Context(), userID, status, s.now()); err != nil {
		writeError(w, r, apperr.ErrNotFound)
		return
	}
	if status == store.UserSuspended {
		_ = s.store.RevokeOtherSessions(r.Context(), userID, "", s.now())
	}
	_ = s.store.CreateAuditLog(r.Context(), &store.AuditLog{
		ID: ids.New("aud_"), ActorUserID: rc.Session.User.ID, Action: action, TargetType: "user",
		TargetID: userID, Summary: summary, RequestID: requestIDFrom(r.Context()), CreatedAt: s.now(),
	})
	writeJSON(w, http.StatusOK, map[string]any{"message": summary})
}

func (s *Server) handleAdminModels(w http.ResponseWriter, r *http.Request) {
	routes, err := s.store.ListModelRoutes(r.Context(), true)
	if err != nil {
		writeError(w, r, apperr.ErrInternal)
		return
	}
	platformConnections, err := s.store.ListPlatformConnections(r.Context())
	if err != nil {
		writeError(w, r, apperr.ErrInternal)
		return
	}
	platformModels, err := s.store.ListPlatformConnectionModels(r.Context())
	if err != nil {
		writeError(w, r, apperr.ErrInternal)
		return
	}
	coveredRoutes := make([]store.ModelRoute, 0, len(routes))
	for _, route := range routes {
		if modelcatalog.ConnectionsSupportRoute(route, platformConnections, platformModels) {
			coveredRoutes = append(coveredRoutes, route)
		}
	}
	routes = coveredRoutes
	platformRoutes, err := modelcatalog.AvailableRoutes(r.Context(), s.store, "", store.CredentialSourcePlatform)
	if err != nil {
		writeError(w, r, apperr.ErrInternal)
		return
	}
	seen := make(map[string]bool, len(routes))
	for _, route := range routes {
		seen[route.PublicModelID] = true
	}
	for _, route := range platformRoutes {
		if !seen[route.PublicModelID] {
			routes = append(routes, route)
		}
	}
	data := make([]modelDTO, 0, len(routes))
	for _, route := range routes {
		data = append(data, modelView(route))
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": data})
}

func (s *Server) handleAdminUpdateModel(w http.ResponseWriter, r *http.Request) {
	rc, _ := s.requestContext(r)
	var input struct {
		Enabled                *bool  `json:"enabled"`
		Provider               string `json:"provider"`
		UpstreamID             string `json:"upstream_model_id"`
		DisplayName            string `json:"display_name"`
		ContextWindow          *int   `json:"context_window"`
		InputPriceMicros       *int64 `json:"input_price_micros"`
		OutputPriceMicros      *int64 `json:"output_price_micros"`
		CachedInputPriceMicros *int64 `json:"cached_input_price_micros"`
	}
	if err := readJSON(r, &input); err != nil {
		writeError(w, r, err)
		return
	}
	// Public model IDs contain a provider slash and are encoded by the SPA as a
	// single path segment. ServeMux preserves the escaped value here, so decode
	// it before looking up the existing route.
	modelID := r.PathValue("id")
	if decoded, decodeErr := url.PathUnescape(modelID); decodeErr == nil {
		modelID = decoded
	}
	route, err := s.store.GetModelRoute(r.Context(), modelID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		writeError(w, r, apperr.ErrInternal)
		return
	}
	if route == nil {
		// Models discovered from an administrator-owned platform connection are
		// exposed dynamically until an operator edits them. Resolve that generated
		// route before treating the PATCH as an explicit new route.
		available, availableErr := modelcatalog.AvailableRoutes(r.Context(), s.store, "", store.CredentialSourcePlatform)
		if availableErr != nil {
			writeError(w, r, apperr.ErrInternal)
			return
		}
		for _, candidate := range available {
			if candidate.PublicModelID == modelID {
				route = &candidate
				break
			}
		}
	}
	if route == nil {
		provider := strings.ToLower(strings.TrimSpace(input.Provider))
		upstream := strings.TrimSpace(input.UpstreamID)
		if (provider != "openai" && provider != "deepseek") || upstream == "" {
			writeError(w, r, apperr.WithParam(400, "invalid_request", "Provider and upstream model ID are required for a new model route.", "provider"))
			return
		}
		now := s.now()
		route = &store.ModelRoute{
			PublicModelID: modelID, Provider: provider, UpstreamModelID: upstream,
			DisplayName: upstream, Enabled: true, Capabilities: []string{}, PricingVersion: 0,
			CreatedAt: now, UpdatedAt: now,
		}
	}
	if input.Enabled != nil {
		route.Enabled = *input.Enabled
	}
	if input.DisplayName != "" {
		route.DisplayName = strings.TrimSpace(input.DisplayName)
	}
	if input.ContextWindow != nil {
		if *input.ContextWindow < 0 {
			writeError(w, r, apperr.WithParam(400, "invalid_context_window", "Context window must not be negative.", "context_window"))
			return
		}
		route.ContextWindow = *input.ContextWindow
	}
	pricingUpdated := input.InputPriceMicros != nil || input.OutputPriceMicros != nil || input.CachedInputPriceMicros != nil
	if input.InputPriceMicros != nil {
		if *input.InputPriceMicros < 0 {
			writeError(w, r, apperr.WithParam(400, "invalid_price", "Prices must not be negative.", "input_price_micros"))
			return
		}
		route.InputPerMillionMicros = *input.InputPriceMicros
	}
	if input.OutputPriceMicros != nil {
		if *input.OutputPriceMicros < 0 {
			writeError(w, r, apperr.WithParam(400, "invalid_price", "Prices must not be negative.", "output_price_micros"))
			return
		}
		route.OutputPerMillionMicros = *input.OutputPriceMicros
	}
	if input.CachedInputPriceMicros != nil {
		if *input.CachedInputPriceMicros < 0 {
			writeError(w, r, apperr.WithParam(400, "invalid_price", "Prices must not be negative.", "cached_input_price_micros"))
			return
		}
		route.CachedInputMicros = *input.CachedInputPriceMicros
	}
	if pricingUpdated {
		route.PricingVersion++
	}
	if route.DisplayName == "" {
		route.DisplayName = route.UpstreamModelID
	}
	if err := s.store.UpsertModelRoute(r.Context(), route, s.now()); err != nil {
		writeError(w, r, apperr.ErrInternal)
		return
	}
	_ = s.store.CreateAuditLog(r.Context(), &store.AuditLog{
		ID: ids.New("aud_"), ActorUserID: rc.Session.User.ID, Action: "admin.model_updated",
		TargetType: "model", TargetID: modelID, Summary: "Platform model settings updated.",
		RequestID: requestIDFrom(r.Context()), CreatedAt: s.now(),
	})
	writeJSON(w, http.StatusOK, map[string]any{"model": modelView(*route)})
}

func (s *Server) handleAdminHealth(w http.ResponseWriter, r *http.Request) {
	checkedAt := time.Now().UTC()
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	stats, _ := s.store.AdminStats(ctx, s.now().Add(-24*time.Hour))
	dbStartedAt := time.Now()
	dbStatus := "operational"
	if err := s.store.Ping(ctx); err != nil {
		dbStatus = "unavailable"
	}
	dbLatencyMS := time.Since(dbStartedAt).Milliseconds()

	redisStartedAt := time.Now()
	redisStatus := "operational"
	if s.redisPing != nil {
		if err := s.redisPing(ctx); err != nil {
			redisStatus = "unavailable"
		}
	} else {
		redisStatus = "not_configured"
	}
	redisLatencyMS := time.Since(redisStartedAt).Milliseconds()

	providerStartedAt := time.Now()
	providerStatus := "operational"
	if err := s.gateway.CheckProviderReady(ctx); err != nil {
		providerStatus = "unavailable"
	}
	providerLatencyMS := time.Since(providerStartedAt).Milliseconds()

	registryStatus := "operational"
	connections, connectionsErr := s.connections.ListPlatform(r.Context())
	models, modelsErr := s.store.ListPlatformConnectionModels(r.Context())
	routes, routesErr := s.store.ListModelRoutes(r.Context(), true)
	if connectionsErr != nil || modelsErr != nil || routesErr != nil {
		registryStatus = "unavailable"
	}
	upstreams := make([]upstreamHealthDTO, 0, len(connections))
	if registryStatus == "operational" {
		for _, connection := range connections {
			view := connectionView(connection, routes, models, nil, checkedAt)
			upstreams = append(upstreams, upstreamHealthDTO{
				ID: connection.ID, Provider: connection.Provider, Name: connection.Label,
				Status: connectionStatus(connection, checkedAt), Enabled: connection.Enabled,
				RoutingPriority: connection.RoutingPriority, RoutingWeight: connection.RoutingWeight,
				ModelCount: len(view.EnabledModels), LastVerifiedAt: connection.LastVerifiedAt,
				LastErrorClass: connection.LastErrorClass,
			})
		}
	}

	status := "ok"
	healthyUpstreams := 0
	for _, upstream := range upstreams {
		if upstream.Enabled && upstream.Status == "healthy" {
			healthyUpstreams++
		}
	}
	upstreamsUnavailable := len(upstreams) > 0 && healthyUpstreams == 0
	if dbStatus != "operational" || redisStatus == "unavailable" || providerStatus != "operational" ||
		registryStatus != "operational" || upstreamsUnavailable {
		status = "degraded"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":     status,
		"checked_at": checkedAt,
		"services": []serviceHealthDTO{
			{Name: "PostgreSQL", Status: dbStatus, LatencyMS: dbLatencyMS},
			{Name: "Redis", Status: redisStatus, LatencyMS: redisLatencyMS},
			{Name: "Bifrost Core", Status: providerStatus, LatencyMS: providerLatencyMS},
			{Name: "平台渠道注册表", Status: registryStatus, LatencyMS: 0},
		},
		"upstreams": upstreams,
		"stats":     stats,
	})
}

func (s *Server) handleAdminUsage(w http.ResponseWriter, r *http.Request) {
	from, to, err := parseRange(r, 30*24*time.Hour)
	if err != nil {
		writeError(w, r, err)
		return
	}
	userLimit, _ := strconv.Atoi(r.URL.Query().Get("user_limit"))
	overview, err := s.store.AdminUsageOverview(r.Context(), from, to, userLimit)
	if err != nil {
		writeError(w, r, apperr.ErrInternal)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"from":       from,
		"to":         to,
		"summary":    usageSummaryView(overview.Summary),
		"timeseries": trendPointsView(overview.Timeseries),
		"models":     usageBreakdownView(overview.Models),
		"providers":  usageBreakdownView(overview.Providers),
		"users":      overview.Users,
	})
}

func (s *Server) handleAdminRequestLogs(w http.ResponseWriter, r *http.Request) {
	from, to, err := parseRange(r, 30*24*time.Hour)
	if err != nil {
		writeError(w, r, err)
		return
	}
	outcome := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("outcome")))
	switch outcome {
	case "", "all", "success", "errors", "rate_limited", "canceled":
	default:
		writeError(w, r, apperr.WithParam(400, "invalid_outcome", "Use all, success, errors, rate_limited or canceled.", "outcome"))
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	logs, err := s.store.ListAdminRequestLogs(r.Context(), store.AdminRequestLogFilter{
		Query: strings.TrimSpace(r.URL.Query().Get("q")), Outcome: outcome,
		Provider: strings.TrimSpace(r.URL.Query().Get("provider")),
		From:     &from, To: &to, Limit: limit,
	})
	if err != nil {
		writeError(w, r, apperr.ErrInternal)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"data": logs, "from": from, "to": to, "outcome": outcome, "limit": limit,
	})
}

func (s *Server) handleAdminAudit(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	logs, err := s.store.ListAuditLogs(r.Context(), limit)
	if err != nil {
		writeError(w, r, apperr.ErrInternal)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": logs})
}

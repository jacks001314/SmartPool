package consoleapi

import (
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/syntropy/model-gateway/internal/apperr"
	"github.com/syntropy/model-gateway/internal/chatgpt"
	"github.com/syntropy/model-gateway/internal/connections"
	"github.com/syntropy/model-gateway/internal/ids"
	"github.com/syntropy/model-gateway/internal/store"
)

type chatGPTLogin struct {
	ID           string
	Device       *chatgpt.DeviceCode
	UserID       string
	TenantID     string
	Scope        string
	ConnectionID string
	CreatedAt    time.Time
	PollMu       sync.Mutex
}

type chatGPTLoginStore struct {
	mu      sync.Mutex
	entries map[string]*chatGPTLogin
}

func (s *Server) chatGPTLoginStore() *chatGPTLoginStore {
	s.chatgptLoginMu.Lock()
	defer s.chatgptLoginMu.Unlock()
	if s.chatgptLogins == nil {
		s.chatgptLogins = &chatGPTLoginStore{entries: map[string]*chatGPTLogin{}}
	}
	return s.chatgptLogins
}

func (s *Server) handleChatGPTLoginStart(w http.ResponseWriter, r *http.Request) {
	s.startChatGPTLogin(w, r, store.ConnectionScopeUser)
}

func (s *Server) handleAdminChatGPTLoginStart(w http.ResponseWriter, r *http.Request) {
	s.startChatGPTLogin(w, r, store.ConnectionScopePlatform)
}

func (s *Server) startChatGPTLogin(w http.ResponseWriter, r *http.Request, scope string) {
	rc, _ := s.requestContext(r)
	var input struct {
		ConnectionID string `json:"connection_id"`
	}
	if r.ContentLength != 0 {
		if err := readJSON(r, &input); err != nil {
			writeError(w, r, err)
			return
		}
	}
	connectionID := strings.TrimSpace(input.ConnectionID)
	if connectionID != "" {
		connection, err := s.connections.Get(r.Context(), rc.Session.Tenant.ID, connectionID)
		if err != nil {
			writeError(w, r, apperr.ErrNotFound)
			return
		}
		if connection.AuthKind != chatgpt.AuthKind {
			writeError(w, r, apperr.New(400, "invalid_auth_kind", "This connection does not use ChatGPT account authorization."))
			return
		}
		scope = connection.Scope
	}
	if scope == store.ConnectionScopePlatform && !rc.Session.User.IsPlatformAdmin {
		writeError(w, r, apperr.New(403, "admin_required", "Platform administrator access is required."))
		return
	}
	if scope != store.ConnectionScopeUser && scope != store.ConnectionScopePlatform {
		writeError(w, r, apperr.New(400, "invalid_scope", "Invalid ChatGPT connection scope."))
		return
	}

	device, err := chatgpt.StartDevice(r.Context(), s.chatgptOAuth)
	if err != nil {
		if errors.Is(err, chatgpt.ErrRegionNotSupported) {
			writeError(w, r, apperr.New(503, "chatgpt_region_not_supported", "ChatGPT authorization is unavailable from this server's country or region."))
			return
		}
		writeError(w, r, apperr.New(502, "chatgpt_login_unavailable", "ChatGPT login could not be started."))
		return
	}
	id := ids.New("cgl_")
	loginStore := s.chatGPTLoginStore()
	now := s.now()
	loginStore.mu.Lock()
	for loginID, entry := range loginStore.entries {
		if !now.Before(entry.Device.ExpiresAt) || entry.UserID == rc.Session.User.ID {
			delete(loginStore.entries, loginID)
		}
	}
	loginStore.entries[id] = &chatGPTLogin{
		ID: id, Device: device, UserID: rc.Session.User.ID, TenantID: rc.Session.Tenant.ID,
		Scope: scope, ConnectionID: connectionID, CreatedAt: now,
	}
	loginStore.mu.Unlock()
	writeJSON(w, http.StatusCreated, map[string]any{
		"login_id": id, "user_code": device.UserCode, "verification_uri": s.chatgptOAuth.DeviceVerify,
		"interval": int(device.Interval.Seconds()), "expires_at": device.ExpiresAt,
	})
}

func (s *Server) handleChatGPTLoginStatus(w http.ResponseWriter, r *http.Request) {
	rc, _ := s.requestContext(r)
	loginStore := s.chatGPTLoginStore()
	loginStore.mu.Lock()
	login := loginStore.entries[r.PathValue("id")]
	if login != nil && (login.UserID != rc.Session.User.ID || login.TenantID != rc.Session.Tenant.ID) {
		login = nil
	}
	loginStore.mu.Unlock()
	if login == nil {
		writeError(w, r, apperr.ErrNotFound)
		return
	}

	login.PollMu.Lock()
	defer login.PollMu.Unlock()
	loginStore.mu.Lock()
	current, exists := loginStore.entries[login.ID]
	loginStore.mu.Unlock()
	if !exists || current != login {
		writeError(w, r, apperr.ErrNotFound)
		return
	}
	if !s.now().Before(login.Device.ExpiresAt) {
		loginStore.mu.Lock()
		delete(loginStore.entries, login.ID)
		loginStore.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"status": "expired"})
		return
	}

	credentials, err := chatgpt.PollDevice(r.Context(), s.chatgptOAuth, login.Device)
	if errors.Is(err, chatgpt.ErrAuthorizationPending) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "pending"})
		return
	}
	if err != nil {
		if errors.Is(err, chatgpt.ErrRegionNotSupported) {
			writeError(w, r, apperr.New(503, "chatgpt_region_not_supported", "ChatGPT authorization is unavailable from this server's country or region."))
			return
		}
		writeError(w, r, apperr.New(502, "chatgpt_login_failed", "ChatGPT authorization failed."))
		return
	}
	encoded, err := credentials.Encode()
	if err != nil {
		writeError(w, r, apperr.ErrInternal)
		return
	}
	loginStore.mu.Lock()
	delete(loginStore.entries, login.ID)
	loginStore.mu.Unlock()

	var connection *store.ProviderConnection
	if login.ConnectionID != "" {
		connection, err = s.connections.ReplaceChatGPTCredentials(r.Context(), login.TenantID, login.UserID, login.ConnectionID, encoded)
	} else {
		connection, err = s.connections.Create(r.Context(), login.TenantID, login.UserID, connections.CreateInput{
			Provider: chatgpt.AuthKind, Label: chatGPTLabel(credentials), BaseURL: chatgpt.DefaultBaseURL,
			Scope: login.Scope, ChatGPTCredentials: encoded,
		})
	}
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "complete", "connection": s.connectionDTO(r.Context(), rc.Session.Tenant.ID, connection),
		"account": map[string]any{"email": credentials.Email, "plan": credentials.Plan},
	})
}

func chatGPTLabel(credentials chatgpt.Credentials) string {
	label := strings.TrimSpace(credentials.Email)
	if label == "" {
		label = "ChatGPT Pro"
	}
	if plan := strings.TrimSpace(credentials.Plan); plan != "" {
		return label + " · " + plan
	}
	return label
}

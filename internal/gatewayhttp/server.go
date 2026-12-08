package gatewayhttp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/syntropy/model-gateway/internal/apperr"
	"github.com/syntropy/model-gateway/internal/gateway"
	"github.com/syntropy/model-gateway/internal/store"
)

type Server struct {
	gateway   *gateway.Service
	logger    *slog.Logger
	redisPing func(context.Context) error
}

func New(gatewayService *gateway.Service, logger *slog.Logger, redisPing func(context.Context) error) *Server {
	return &Server{gateway: gatewayService, logger: logger, redisPing: redisPing}
}

type contextKey int

const requestIDKey contextKey = 1

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, map[string]any{"status": "ok"})
	})
	mux.HandleFunc("GET /readyz", s.handleReady)
	mux.HandleFunc("GET /v1/models", s.handleModels)
	mux.HandleFunc("POST /v1/responses", s.handleResponses)
	mux.HandleFunc("POST /v1/feedback", s.handleFeedback)
	var handler http.Handler = mux
	handler = s.bodyLimit(handler)
	handler = s.securityHeaders(handler)
	handler = s.recoverer(handler)
	handler = s.requestID(handler)
	return handler
}

func (s *Server) handleReady(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.gateway.CheckReady(ctx); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "not_ready"})
		return
	}
	if s.redisPing != nil {
		if err := s.redisPing(ctx); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "not_ready"})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ready"})
}

func (s *Server) handleModels(w http.ResponseWriter, r *http.Request) {
	principal, err := s.gateway.Authenticate(r.Context(), r.Header.Get("Authorization"))
	if err != nil {
		writeGatewayError(w, r, err)
		return
	}
	routes, err := s.gateway.ListModels(r.Context(), principal)
	if err != nil {
		writeGatewayError(w, r, err)
		return
	}
	data := make([]map[string]any, 0, len(routes))
	for _, route := range routes {
		data = append(data, gatewayModelResponse(route))
	}
	writeJSON(w, http.StatusOK, map[string]any{"object": "list", "data": data})
}

func gatewayModelResponse(route store.ModelRoute) map[string]any {
	capabilities := append([]string{}, route.Capabilities...)
	return map[string]any{
		"id": route.PublicModelID, "object": "model", "created": route.CreatedAt.Unix(),
		"owned_by": route.Provider, "display_name": route.DisplayName,
		"context_window": route.ContextWindow, "capabilities": capabilities,
	}
}

type streamRequest struct {
	Stream bool `json:"stream"`
}

func (s *Server) handleResponses(w http.ResponseWriter, r *http.Request) {
	principal, err := s.gateway.Authenticate(r.Context(), r.Header.Get("Authorization"))
	if err != nil {
		writeGatewayError(w, r, err)
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeGatewayError(w, r, apperr.New(413, "request_too_large", "The request body exceeds 8 MiB."))
			return
		}
		if errors.Is(err, context.Canceled) {
			return
		}
		writeGatewayError(w, r, apperr.New(400, "invalid_request", "The request body could not be read."))
		return
	}
	if len(body) == 0 {
		writeGatewayError(w, r, apperr.New(400, "invalid_request", "The request body is required."))
		return
	}
	var shape streamRequest
	if err := json.Unmarshal(body, &shape); err != nil {
		writeGatewayError(w, r, apperr.New(400, "invalid_request", "The request body is not valid JSON."))
		return
	}
	if shape.Stream {
		s.streamResponses(w, r, principal, body)
		return
	}
	result, err := s.gateway.Responses(r.Context(), principal, body)
	if err != nil {
		writeGatewayError(w, r, err)
		return
	}
	w.Header().Set("X-Syntropy-Request-ID", result.RequestID)
	w.Header().Set("X-Request-Usage-Source", result.Usage.Source)
	writeRawJSON(w, http.StatusOK, result.Body)
}

func (s *Server) streamResponses(w http.ResponseWriter, r *http.Request, principal *gateway.Principal, body []byte) {
	stream, err := s.gateway.ResponsesStream(r.Context(), principal, body)
	if err != nil {
		writeGatewayError(w, r, err)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		stream.Close(apperr.ErrInternal, 0)
		writeGatewayError(w, r, apperr.ErrInternal)
		return
	}
	w.Header().Set("X-Syntropy-Request-ID", stream.RequestID)
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	if _, err := fmt.Fprint(w, ": syntropy-model-gateway\n\n"); err != nil {
		stream.Close(gateway.ClientClosedError(), 0)
		return
	}
	flusher.Flush()

	var outputBytes int64
	var finalErr error
	defer func() { stream.Close(finalErr, outputBytes) }()
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			finalErr = gateway.ClientClosedError()
			return
		case event, ok := <-stream.Events:
			if !ok {
				return
			}
			outputBytes += int64(len(event.Data))
			name := event.Name
			if name == "" {
				name = "message"
			}
			if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, event.Data); err != nil {
				finalErr = gateway.ClientClosedError()
				return
			}
			flusher.Flush()
		case <-ticker.C:
			if _, err := fmt.Fprint(w, ": keep-alive\n\n"); err != nil {
				finalErr = gateway.ClientClosedError()
				return
			}
			flusher.Flush()
		}
	}
}

func (s *Server) requestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(r.Header.Get("X-Request-ID"))
		if id == "" || len(id) > 100 {
			id = fmt.Sprintf("req_%d", time.Now().UnixNano())
		}
		w.Header().Set("X-Request-ID", id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestIDKey, id)))
	})
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				s.logger.Error("gateway panic", "request_id", requestIDFrom(r.Context()), "method", r.Method, "path", r.URL.Path)
				writeGatewayError(w, r, apperr.ErrInternal)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) bodyLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, 8<<20)
		}
		next.ServeHTTP(w, r)
	})
}

func writeGatewayError(w http.ResponseWriter, r *http.Request, err error) {
	status := 500
	code := "internal_error"
	message := "An internal error occurred."
	param := ""
	if mapped := apperr.As(err); mapped != nil {
		status, code, message, param = mapped.Status, mapped.Code, mapped.Message, mapped.Param
	}
	if status == 499 {
		return
	}
	writeJSON(w, status, map[string]any{"error": map[string]any{
		"type": gatewayErrorType(status), "code": code, "message": message,
		"param": param, "request_id": requestIDFrom(r.Context()),
	}})
}

func gatewayErrorType(status int) string {
	switch {
	case status == 401 || status == 403:
		return "authentication_error"
	case status == 429:
		return "rate_limit_error"
	case status >= 500:
		return "server_error"
	default:
		return "invalid_request_error"
	}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeRawJSON(w http.ResponseWriter, status int, body []byte) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func requestIDFrom(ctx context.Context) string {
	value, _ := ctx.Value(requestIDKey).(string)
	return value
}

package gatewayhttp

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/syntropy/model-gateway/internal/apperr"
	"github.com/syntropy/model-gateway/internal/gateway"
	"github.com/syntropy/model-gateway/internal/store"
)

const maxFeedbackBodyBytes = 64 << 10

type feedbackPayload struct {
	SchemaVersion   int            `json:"schema_version"`
	ReportID        string         `json:"report_id"`
	Fingerprint     string         `json:"fingerprint"`
	OccurrenceCount uint32         `json:"occurrence_count"`
	Event           feedbackEvent  `json:"event"`
	Master          feedbackMaster `json:"master"`
}

type feedbackEvent struct {
	EventID      string            `json:"event_id"`
	Source       string            `json:"source"`
	Kind         string            `json:"kind"`
	Severity     string            `json:"severity"`
	Component    string            `json:"component"`
	ErrorCode    string            `json:"error_code"`
	Message      string            `json:"message"`
	Stack        string            `json:"stack"`
	Route        string            `json:"route"`
	WindowID     string            `json:"window_id"`
	NodeID       string            `json:"node_id"`
	AgentID      string            `json:"agent_id"`
	TaskID       string            `json:"task_id"`
	ThreadID     string            `json:"thread_id"`
	TraceID      string            `json:"trace_id"`
	AppVersion   string            `json:"app_version"`
	BuildVersion string            `json:"build_version"`
	Platform     string            `json:"platform"`
	Architecture string            `json:"architecture"`
	OccurredAtMs int64             `json:"occurred_at_ms"`
	Attributes   map[string]string `json:"attributes"`
}

type feedbackMaster struct {
	ID           string `json:"id"`
	AppVersion   string `json:"app_version"`
	Platform     string `json:"platform"`
	Architecture string `json:"architecture"`
}

// handleFeedback accepts one already-normalized Master event. A 202 response is
// returned only after the event has been persisted for the console.
func (s *Server) handleFeedback(w http.ResponseWriter, r *http.Request) {
	principal, err := s.gateway.Authenticate(r.Context(), r.Header.Get("Authorization"))
	if err != nil {
		writeGatewayError(w, r, err)
		return
	}
	if contentType := strings.TrimSpace(r.Header.Get("Content-Type")); contentType != "" {
		mediaType, _, parseErr := mime.ParseMediaType(contentType)
		if parseErr != nil || mediaType != "application/json" {
			writeGatewayError(w, r, apperr.New(http.StatusUnsupportedMediaType, "unsupported_media_type", "Feedback requests must use application/json."))
			return
		}
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxFeedbackBodyBytes))
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeGatewayError(w, r, apperr.New(http.StatusRequestEntityTooLarge, "request_too_large", "The feedback body exceeds 64 KiB."))
			return
		}
		writeGatewayError(w, r, apperr.New(http.StatusBadRequest, "invalid_request", "The feedback body could not be read."))
		return
	}
	if len(strings.TrimSpace(string(body))) == 0 {
		writeGatewayError(w, r, apperr.New(http.StatusBadRequest, "invalid_request", "The feedback body is required."))
		return
	}
	var payload feedbackPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		writeGatewayError(w, r, apperr.New(http.StatusBadRequest, "invalid_request", "The feedback body is not valid JSON."))
		return
	}
	if validationErr := validateFeedbackPayload(payload); validationErr != nil {
		writeGatewayError(w, r, validationErr)
		return
	}
	if headerReportID := strings.TrimSpace(r.Header.Get("X-Syntropy-Report-ID")); headerReportID != "" && headerReportID != payload.ReportID {
		writeGatewayError(w, r, feedbackInvalid("X-Syntropy-Report-ID must match report_id.", "report_id"))
		return
	}
	stored, err := s.gateway.RecordSyntropyFeedback(r.Context(), principal, payload.storeFeedback())
	if err != nil {
		s.logger.Error("persist Syntropy feedback", "report_id", payload.ReportID, "error", err)
		writeGatewayError(w, r, apperr.New(http.StatusServiceUnavailable, "feedback_storage_unavailable", "The feedback could not be stored."))
		return
	}
	s.logFeedback(principal, payload)
	writeJSON(w, http.StatusAccepted, map[string]any{
		"accepted":  true,
		"stored":    stored,
		"report_id": payload.ReportID,
	})
}

func (payload feedbackPayload) storeFeedback() store.SyntropyFeedback {
	event := payload.Event
	return store.SyntropyFeedback{
		ReportID: payload.ReportID, SchemaVersion: payload.SchemaVersion,
		Fingerprint: payload.Fingerprint, OccurrenceCount: payload.OccurrenceCount,
		EventID: event.EventID, Source: event.Source, Kind: event.Kind, Severity: event.Severity,
		Component: event.Component, ErrorCode: event.ErrorCode, Message: event.Message,
		Stack: event.Stack, Route: event.Route, WindowID: event.WindowID, NodeID: event.NodeID,
		AgentID: event.AgentID, TaskID: event.TaskID, ThreadID: event.ThreadID, TraceID: event.TraceID,
		AppVersion: event.AppVersion, BuildVersion: event.BuildVersion, Platform: event.Platform,
		Architecture: event.Architecture, OccurredAt: time.UnixMilli(event.OccurredAtMs).UTC(),
		Attributes: event.Attributes, MasterID: payload.Master.ID,
		MasterAppVersion: payload.Master.AppVersion, MasterPlatform: payload.Master.Platform,
		MasterArchitecture: payload.Master.Architecture,
	}
}

func (s *Server) logFeedback(principal *gateway.Principal, payload feedbackPayload) {
	event := payload.Event
	s.logger.Info("syntropy feedback received",
		"tenant_id", principal.TenantID,
		"user_id", principal.UserID,
		"access_key_id", principal.AccessKey.ID,
		"access_key_name", principal.KeyName,
		"report_id", payload.ReportID,
		"fingerprint", payload.Fingerprint,
		"occurrence_count", payload.OccurrenceCount,
		"event_id", event.EventID,
		"source", event.Source,
		"kind", event.Kind,
		"severity", event.Severity,
		"component", event.Component,
		"error_code", event.ErrorCode,
		"node_id", event.NodeID,
		"agent_id", event.AgentID,
		"task_id", event.TaskID,
		"thread_id", event.ThreadID,
		"trace_id", event.TraceID,
		"app_version", event.AppVersion,
		"build_version", event.BuildVersion,
		"platform", event.Platform,
		"architecture", event.Architecture,
		"occurred_at_ms", event.OccurredAtMs,
		"master_id", payload.Master.ID,
		"master_app_version", payload.Master.AppVersion,
		"master_platform", payload.Master.Platform,
		"master_architecture", payload.Master.Architecture,
		"route", event.Route,
		"window_id", event.WindowID,
		"message", event.Message,
		"stack", event.Stack,
		"attributes", event.Attributes,
	)
}

func validateFeedbackPayload(payload feedbackPayload) *apperr.Error {
	if payload.SchemaVersion != 1 {
		return feedbackInvalid("Unsupported feedback schema version.", "schema_version")
	}
	if err := validateFeedbackText("report_id", payload.ReportID, 160, true); err != nil {
		return err
	}
	if len(payload.Fingerprint) != 32 || !isLowerHex(payload.Fingerprint) {
		return feedbackInvalid("fingerprint must be a 32-character lowercase hexadecimal value.", "fingerprint")
	}
	if payload.OccurrenceCount == 0 {
		return feedbackInvalid("occurrence_count must be at least 1.", "occurrence_count")
	}
	event := payload.Event
	for _, field := range []struct {
		name     string
		value    string
		limit    int
		required bool
	}{
		{"event.eventId", event.EventID, 256, true},
		{"event.source", event.Source, 80, true},
		{"event.kind", event.Kind, 120, true},
		{"event.severity", event.Severity, 20, true},
		{"event.component", event.Component, 256, false},
		{"event.errorCode", event.ErrorCode, 256, false},
		{"event.message", event.Message, 4000, false},
		{"event.stack", event.Stack, 16000, false},
		{"event.route", event.Route, 500, false},
		{"event.windowId", event.WindowID, 120, false},
		{"event.nodeId", event.NodeID, 256, false},
		{"event.agentId", event.AgentID, 256, false},
		{"event.taskId", event.TaskID, 256, false},
		{"event.threadId", event.ThreadID, 256, false},
		{"event.traceId", event.TraceID, 256, false},
		{"event.appVersion", event.AppVersion, 120, false},
		{"event.buildVersion", event.BuildVersion, 120, false},
		{"event.platform", event.Platform, 40, false},
		{"event.architecture", event.Architecture, 40, false},
		{"master.id", payload.Master.ID, 256, false},
		{"master.app_version", payload.Master.AppVersion, 120, false},
		{"master.platform", payload.Master.Platform, 40, false},
		{"master.architecture", payload.Master.Architecture, 40, false},
	} {
		if err := validateFeedbackText(field.name, field.value, field.limit, field.required); err != nil {
			return err
		}
	}
	if event.Message == "" && event.ErrorCode == "" {
		return feedbackInvalid("event.message or event.errorCode is required.", "event")
	}
	switch event.Severity {
	case "info", "warning", "error", "fatal":
	default:
		return feedbackInvalid("event.severity must be info, warning, error or fatal.", "event.severity")
	}
	if event.OccurredAtMs <= 0 {
		return feedbackInvalid("event.occurredAtMs must be positive.", "event.occurredAtMs")
	}
	if len(event.Attributes) > 32 {
		return feedbackInvalid("event.attributes cannot contain more than 32 entries.", "event.attributes")
	}
	for key, value := range event.Attributes {
		if err := validateFeedbackText("event.attributes.key", key, 100, true); err != nil {
			return err
		}
		if utf8.RuneCountInString(value) > 1000 {
			return feedbackInvalid("event.attributes values cannot exceed 1000 characters.", "event.attributes")
		}
	}
	return nil
}

func validateFeedbackText(name, value string, limit int, required bool) *apperr.Error {
	if required && strings.TrimSpace(value) == "" {
		return feedbackInvalid(name+" is required.", name)
	}
	if utf8.RuneCountInString(value) > limit {
		return feedbackInvalid(name+" exceeds its length limit.", name)
	}
	return nil
}

func feedbackInvalid(message, param string) *apperr.Error {
	return apperr.WithParam(http.StatusBadRequest, "invalid_feedback", message, param)
}

func isLowerHex(value string) bool {
	for _, char := range value {
		if (char < '0' || char > '9') && (char < 'a' || char > 'f') {
			return false
		}
	}
	return value != ""
}

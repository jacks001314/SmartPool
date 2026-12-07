package consoleapi

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/syntropy/model-gateway/internal/apperr"
	"github.com/syntropy/model-gateway/internal/ids"
	"github.com/syntropy/model-gateway/internal/store"
	"github.com/syntropy/model-gateway/internal/syntropyissues"
)

var feedbackCategories = map[string]bool{
	store.FeedbackCategoryBug: true, store.FeedbackCategoryFeature: true,
	store.FeedbackCategoryExperience: true, store.FeedbackCategoryOther: true,
}

var feedbackStatuses = map[string]bool{
	store.FeedbackStatusOpen: true, store.FeedbackStatusInProgress: true, store.FeedbackStatusResolved: true,
}

func (s *Server) handleCreateFeedback(w http.ResponseWriter, r *http.Request) {
	if s.syntropyIssues == nil {
		writeError(w, r, apperr.New(http.StatusServiceUnavailable, "syntropy_issues_disabled", "Syntropy issue reporting is not configured."))
		return
	}
	rc, _ := s.requestContext(r)
	var input struct {
		Category string `json:"category"`
		Message  string `json:"message"`
		PageURL  string `json:"page_url"`
	}
	if err := readJSON(r, &input); err != nil {
		writeError(w, r, err)
		return
	}
	category := strings.TrimSpace(input.Category)
	if !feedbackCategories[category] {
		writeError(w, r, apperr.WithParam(400, "invalid_category", "Choose a valid issue category.", "category"))
		return
	}
	message := strings.TrimSpace(input.Message)
	if length := utf8.RuneCountInString(message); length < 10 || length > 4000 {
		writeError(w, r, apperr.WithParam(400, "invalid_message", "The issue description must be between 10 and 4000 characters.", "message"))
		return
	}
	pageURL := strings.TrimSpace(input.PageURL)
	if utf8.RuneCountInString(pageURL) > 500 {
		pageURL = ""
	}
	now := s.now()
	item := &store.Feedback{
		ID: ids.New("fb_"), TenantID: rc.Session.Tenant.ID, UserID: rc.Session.User.ID,
		Category: category, Message: message, PageURL: pageURL, Status: store.FeedbackStatusOpen,
		DeliveryStatus: store.FeedbackDeliveryPending, CreatedAt: now, UpdatedAt: now,
	}
	if err := s.store.CreateFeedback(r.Context(), item); err != nil {
		writeError(w, r, apperr.ErrInternal)
		return
	}
	created, err := s.createSyntropyIssue(r.Context(), item)
	if err != nil {
		s.recordIssueDeliveryFailure(r.Context(), item, err)
		writeError(w, r, apperr.New(http.StatusBadGateway, "syntropy_issue_delivery_failed", "The Syntropy issue could not be submitted. Please try again."))
		return
	}
	s.recordIssueDeliverySuccess(r.Context(), item, created)
	writeJSON(w, http.StatusCreated, map[string]any{
		"feedback":  item,
		"issue_url": created.URL,
	})
}

func (s *Server) createSyntropyIssue(ctx context.Context, item *store.Feedback) (syntropyissues.CreatedIssue, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return s.syntropyIssues.Create(ctx, syntropyissues.Report{
		ID: item.ID, Category: item.Category, Message: item.Message, PageURL: item.PageURL,
	})
}

func (s *Server) recordIssueDeliverySuccess(ctx context.Context, item *store.Feedback, created syntropyissues.CreatedIssue) {
	now := s.now()
	item.DeliveryStatus = store.FeedbackDeliveryUploaded
	item.ExternalIssueNumber = int64(created.Number)
	item.ExternalIssueURL = created.URL
	item.DeliveryError = ""
	item.UpdatedAt = now
	if err := s.store.UpdateFeedbackDelivery(ctx, item.ID, item.DeliveryStatus, item.ExternalIssueNumber, item.ExternalIssueURL, "", now); err != nil {
		s.logger.Error("persist Syntropy issue delivery", "feedback_id", item.ID, "issue", created.URL, "error", err)
	}
}

func (s *Server) recordIssueDeliveryFailure(ctx context.Context, item *store.Feedback, cause error) {
	now := s.now()
	detail := truncateDeliveryError(cause.Error())
	item.DeliveryStatus = store.FeedbackDeliveryFailed
	item.DeliveryError = detail
	item.UpdatedAt = now
	if err := s.store.UpdateFeedbackDelivery(ctx, item.ID, item.DeliveryStatus, 0, "", detail, now); err != nil {
		s.logger.Error("record Syntropy issue delivery failure", "feedback_id", item.ID, "error", err)
	}
	s.logger.Error("Syntropy issue delivery failed", "feedback_id", item.ID, "error", cause)
}

func truncateDeliveryError(value string) string {
	value = strings.TrimSpace(value)
	if utf8.RuneCountInString(value) <= 1000 {
		return value
	}
	return string([]rune(value)[:1000])
}

func (s *Server) handleAdminFeedback(w http.ResponseWriter, r *http.Request) {
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	if status != "" && !feedbackStatuses[status] {
		writeError(w, r, apperr.WithParam(400, "invalid_status", "Choose a valid feedback status.", "status"))
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	items, err := s.store.ListFeedback(r.Context(), status, limit)
	if err != nil {
		writeError(w, r, apperr.ErrInternal)
		return
	}
	stats, _ := s.store.AdminStats(r.Context(), s.now().Add(-24*time.Hour))
	writeJSON(w, http.StatusOK, map[string]any{"data": items, "stats": stats})
}

func (s *Server) handleAdminFeedbackRetry(w http.ResponseWriter, r *http.Request) {
	if s.syntropyIssues == nil {
		writeError(w, r, apperr.New(http.StatusServiceUnavailable, "syntropy_issues_disabled", "Syntropy issue reporting is not configured."))
		return
	}
	rc, _ := s.requestContext(r)
	item, err := s.store.GetFeedback(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, r, apperr.ErrNotFound)
		return
	}
	if item.DeliveryStatus == store.FeedbackDeliveryUploaded && item.ExternalIssueURL != "" {
		writeJSON(w, http.StatusOK, map[string]any{"feedback": item, "issue_url": item.ExternalIssueURL})
		return
	}
	created, err := s.createSyntropyIssue(r.Context(), item)
	if err != nil {
		s.recordIssueDeliveryFailure(r.Context(), item, err)
		writeError(w, r, apperr.New(http.StatusBadGateway, "syntropy_issue_delivery_failed", "The Syntropy issue could not be submitted. Please try again."))
		return
	}
	s.recordIssueDeliverySuccess(r.Context(), item, created)
	_ = s.store.CreateAuditLog(r.Context(), &store.AuditLog{
		ID: ids.New("aud_"), ActorUserID: rc.Session.User.ID, Action: "admin.syntropy_issue_retried",
		TargetType: "feedback", TargetID: item.ID, Summary: "Syntropy issue delivery retried successfully.",
		RequestID: requestIDFrom(r.Context()), CreatedAt: s.now(),
	})
	writeJSON(w, http.StatusOK, map[string]any{"feedback": item, "issue_url": created.URL})
}

func (s *Server) handleAdminFeedbackStatus(w http.ResponseWriter, r *http.Request) {
	rc, _ := s.requestContext(r)
	var input struct {
		Status    string `json:"status"`
		AdminNote string `json:"admin_note"`
	}
	if err := readJSON(r, &input); err != nil {
		writeError(w, r, err)
		return
	}
	status := strings.TrimSpace(input.Status)
	if !feedbackStatuses[status] {
		writeError(w, r, apperr.WithParam(400, "invalid_status", "Choose a valid feedback status.", "status"))
		return
	}
	note := strings.TrimSpace(input.AdminNote)
	if utf8.RuneCountInString(note) > 2000 {
		writeError(w, r, apperr.WithParam(400, "invalid_admin_note", "The admin note cannot exceed 2000 characters.", "admin_note"))
		return
	}
	id := r.PathValue("id")
	now := s.now()
	var resolvedAt *time.Time
	if status == store.FeedbackStatusResolved {
		resolvedAt = &now
	}
	if err := s.store.UpdateFeedback(r.Context(), id, status, note, now, resolvedAt); err != nil {
		writeError(w, r, apperr.ErrNotFound)
		return
	}
	_ = s.store.CreateAuditLog(r.Context(), &store.AuditLog{
		ID: ids.New("aud_"), ActorUserID: rc.Session.User.ID, Action: "admin.feedback_status_updated",
		TargetType: "feedback", TargetID: id, Summary: "User feedback status updated to " + status + ".",
		RequestID: requestIDFrom(r.Context()), CreatedAt: now,
	})
	writeJSON(w, http.StatusOK, map[string]any{"message": "Feedback status updated."})
}

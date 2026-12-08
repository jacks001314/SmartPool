package gatewayhttp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/syntropy/model-gateway/internal/apperr"
	"github.com/syntropy/model-gateway/internal/store"
)

func TestGatewayModelResponseIncludesContextMetadata(t *testing.T) {
	route := store.ModelRoute{
		PublicModelID: "qax/deepseek-v4-flash",
		Provider:      "qax", UpstreamModelID: "deepseek-v4-flash", DisplayName: "DeepSeek V4 Flash",
		CreatedAt: time.Unix(1790000000, 0).UTC(), ContextWindow: 458752,
		Capabilities: []string{"stream", "tools", "vision"},
	}
	got := gatewayModelResponse(route)
	if got["id"] != route.PublicModelID || got["owned_by"] != route.Provider {
		t.Fatalf("standard model fields missing: %#v", got)
	}
	if got["context_window"] != 458752 {
		t.Fatalf("context window missing: %#v", got)
	}
	capabilities, ok := got["capabilities"].([]string)
	if !ok || len(capabilities) != 3 || capabilities[2] != "vision" {
		t.Fatalf("capabilities missing: %#v", got["capabilities"])
	}
}

func TestWriteGatewayErrorIncludesProviderParam(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	req = req.WithContext(context.WithValue(req.Context(), requestIDKey, "req_test"))
	recorder := httptest.NewRecorder()

	writeGatewayError(recorder, req, apperr.WithParam(
		400, "context_length_exceeded", "The prompt is too long.", "input",
	))

	if recorder.Code != 400 {
		t.Fatalf("status=%d", recorder.Code)
	}
	var response struct {
		Error struct {
			Code      string `json:"code"`
			Message   string `json:"message"`
			Param     string `json:"param"`
			RequestID string `json:"request_id"`
		} `json:"error"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.Error.Code != "context_length_exceeded" ||
		response.Error.Message != "The prompt is too long." ||
		response.Error.Param != "input" ||
		response.Error.RequestID != "req_test" {
		t.Fatalf("unexpected error response: %#v", response)
	}
}

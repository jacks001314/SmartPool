package consoleapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestGatewayFeedbackIngressAuthenticatesAndDoesNotPersist(t *testing.T) {
	env := newTestEnv(t)
	status, keyResponse, raw := env.requestJSON(t, http.MethodPost, env.console.URL+"/api/v1/access-keys", map[string]any{
		"name": "Feedback ingress", "allowed_models": []string{}, "rpm_limit": 60, "concurrency_limit": 2,
	}, env.mutationHeaders())
	if status != http.StatusCreated {
		t.Fatalf("create feedback access key status=%d body=%s", status, raw)
	}
	env.secret, _ = keyResponse["secret"].(string)
	if !strings.HasPrefix(env.secret, "sk_syn_live_") {
		t.Fatalf("unexpected feedback access key %q", env.secret)
	}
	before, err := env.store.ListFeedback(context.Background(), "", 100)
	if err != nil {
		t.Fatal(err)
	}
	env.issues.mu.Lock()
	issuesBefore := len(env.issues.reports)
	env.issues.mu.Unlock()
	payload := map[string]any{
		"schema_version":   1,
		"report_id":        "feedback-test-1",
		"fingerprint":      strings.Repeat("a", 32),
		"occurrence_count": 2,
		"event": map[string]any{
			"event_id":       "feedback-event-1",
			"source":         "node_command",
			"kind":           "command_failed",
			"severity":       "error",
			"component":      "mcp",
			"error_code":     "MCP_START_FAILED",
			"message":        "MCP server exited unexpectedly.",
			"node_id":        "node-test",
			"app_version":    "0.5.36",
			"platform":       "windows",
			"architecture":   "amd64",
			"occurred_at_ms": 1765000000000,
		},
		"master": map[string]any{
			"id": "master-test", "platform": "windows", "architecture": "amd64",
		},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	request := func(secret string, data []byte) (int, map[string]any) {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, env.gateway.URL+"/v1/feedback", bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		if secret != "" {
			req.Header.Set("Authorization", "Bearer "+secret)
		}
		response, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		raw, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatal(err)
		}
		var decoded map[string]any
		_ = json.Unmarshal(raw, &decoded)
		return response.StatusCode, decoded
	}

	if status, _ := request("", body); status != http.StatusUnauthorized {
		t.Fatalf("unauthenticated feedback status=%d, want %d", status, http.StatusUnauthorized)
	}
	status, decoded := request(env.secret, body)
	if status != http.StatusAccepted {
		t.Fatalf("feedback status=%d body=%v, want %d", status, decoded, http.StatusAccepted)
	}
	if decoded["accepted"] != true || decoded["report_id"] != "feedback-test-1" {
		t.Fatalf("unexpected feedback response %v", decoded)
	}

	invalid := bytes.Replace(body, bytes.Repeat([]byte("a"), 32), []byte("not-a-fingerprint"), 1)
	if status, _ := request(env.secret, invalid); status != http.StatusBadRequest {
		t.Fatalf("invalid feedback status=%d, want %d", status, http.StatusBadRequest)
	}
	oversized := []byte(`{"schema_version":1,"padding":"` + strings.Repeat("x", 65<<10) + `"}`)
	if status, _ := request(env.secret, oversized); status != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized feedback status=%d, want %d", status, http.StatusRequestEntityTooLarge)
	}

	after, err := env.store.ListFeedback(context.Background(), "", 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != len(before) {
		t.Fatalf("feedback ingress persisted records: before=%d after=%d", len(before), len(after))
	}
	env.issues.mu.Lock()
	issuesAfter := len(env.issues.reports)
	env.issues.mu.Unlock()
	if issuesAfter != issuesBefore {
		t.Fatalf("feedback ingress created GitHub issues: before=%d after=%d", issuesBefore, issuesAfter)
	}
}

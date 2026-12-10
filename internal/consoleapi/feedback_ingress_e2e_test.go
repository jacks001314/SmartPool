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

func TestGatewayFeedbackIngressPersistsAndIsVisibleToAdmins(t *testing.T) {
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
	consoleFeedbackBefore, err := env.store.ListFeedback(context.Background(), "", 100)
	if err != nil {
		t.Fatal(err)
	}
	env.issues.mu.Lock()
	issuesBefore := len(env.issues.reports)
	env.issues.mu.Unlock()

	request := func(secret, reportHeader string, payload any) (int, map[string]any) {
		t.Helper()
		body, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		req, err := http.NewRequest(http.MethodPost, env.gateway.URL+"/v1/feedback", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		if reportHeader != "" {
			req.Header.Set("X-Syntropy-Report-ID", reportHeader)
		}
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

	// This is the canonical envelope emitted by Syntropy's settings-page test
	// action (api/feedback.NewUploadPayload) with a normalized feedback test event.
	testPayload := map[string]any{
		"schema_version":   1,
		"report_id":        "feedback-test-1",
		"fingerprint":      strings.Repeat("a", 32),
		"occurrence_count": 1,
		"event": map[string]any{
			"event_id":       "feedback-test-event-1",
			"source":         "master",
			"kind":           "feedback.test",
			"severity":       "info",
			"component":      "feedback",
			"message":        "Syntropy feedback reporting test.",
			"platform":       "windows",
			"architecture":   "amd64",
			"app_version":    "0.5.36",
			"occurred_at_ms": 1765000000000,
			"attributes":     map[string]string{"credential_source": "syntropy_account"},
		},
		"master": map[string]any{
			"id": "master-test", "app_version": "0.5.36", "platform": "windows", "architecture": "amd64",
		},
	}
	if status, _ := request("", "", testPayload); status != http.StatusUnauthorized {
		t.Fatalf("unauthenticated feedback status=%d, want %d", status, http.StatusUnauthorized)
	}
	status, decoded := request(env.secret, "feedback-test-1", testPayload)
	if status != http.StatusAccepted {
		t.Fatalf("feedback status=%d body=%v, want %d", status, decoded, http.StatusAccepted)
	}
	if decoded["accepted"] != true || decoded["stored"] != true || decoded["report_id"] != "feedback-test-1" {
		t.Fatalf("unexpected feedback response %v", decoded)
	}

	// Replaying the same report is idempotent and still reports transport success
	// to the Syntropy sender.
	status, decoded = request(env.secret, "feedback-test-1", testPayload)
	if status != http.StatusAccepted || decoded["stored"] != false {
		t.Fatalf("duplicate feedback status=%d body=%v", status, decoded)
	}
	if status, _ := request(env.secret, "different-report-id", testPayload); status != http.StatusBadRequest {
		t.Fatalf("report header mismatch status=%d, want %d", status, http.StatusBadRequest)
	}

	runtimePayload := map[string]any{
		"schema_version":   1,
		"report_id":        "feedback-runtime-2",
		"fingerprint":      strings.Repeat("b", 32),
		"occurrence_count": 2,
		"event": map[string]any{
			"event_id":       "feedback-event-2",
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
			"occurred_at_ms": 1765000001000,
		},
		"master": map[string]any{
			"id": "master-test", "platform": "windows", "architecture": "amd64",
		},
	}
	status, decoded = request(env.secret, "feedback-runtime-2", runtimePayload)
	if status != http.StatusAccepted || decoded["stored"] != true {
		t.Fatalf("runtime feedback status=%d body=%v", status, decoded)
	}

	runtimeBody, _ := json.Marshal(runtimePayload)
	invalid := bytes.Replace(runtimeBody, bytes.Repeat([]byte("b"), 32), []byte("not-a-fingerprint"), 1)
	var invalidPayload map[string]any
	_ = json.Unmarshal(invalid, &invalidPayload)
	if status, _ := request(env.secret, "feedback-runtime-2", invalidPayload); status != http.StatusBadRequest {
		t.Fatalf("invalid feedback status=%d, want %d", status, http.StatusBadRequest)
	}
	oversized := []byte(`{"schema_version":1,"padding":"` + strings.Repeat("x", 65<<10) + `"}`)
	req, _ := http.NewRequest(http.MethodPost, env.gateway.URL+"/v1/feedback", bytes.NewReader(oversized))
	req.Header.Set("Authorization", "Bearer "+env.secret)
	req.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized feedback status=%d, want %d", response.StatusCode, http.StatusRequestEntityTooLarge)
	}

	persisted, err := env.store.ListSyntropyFeedback(context.Background(), 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(persisted) != 2 {
		t.Fatalf("expected two persisted Syntropy feedback events, got %+v", persisted)
	}
	consoleFeedbackAfter, err := env.store.ListFeedback(context.Background(), "", 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(consoleFeedbackAfter) != len(consoleFeedbackBefore) {
		t.Fatalf("runtime feedback entered the GitHub issue flow: before=%d after=%d", len(consoleFeedbackBefore), len(consoleFeedbackAfter))
	}
	env.issues.mu.Lock()
	issuesAfter := len(env.issues.reports)
	env.issues.mu.Unlock()
	if issuesAfter != issuesBefore {
		t.Fatalf("runtime feedback created GitHub issues: before=%d after=%d", issuesBefore, issuesAfter)
	}

	ensureTestAdmin(t, env.store, env.cfg)
	admin := &testEnv{console: env.console, gateway: env.gateway, store: env.store, engine: env.engine, cfg: env.cfg, client: &http.Client{Jar: mustJar(t)}}
	admin.login(t, env.cfg.AdminEmail, env.cfg.AdminPassword)
	status, adminBody, raw := admin.requestJSON(t, http.MethodGet, env.console.URL+"/api/v1/admin/syntropy-feedback", nil, nil)
	if status != http.StatusOK {
		t.Fatalf("admin Syntropy feedback status=%d body=%s", status, raw)
	}
	items, _ := adminBody["data"].([]any)
	if len(items) != 2 {
		t.Fatalf("expected two admin Syntropy feedback rows, got %v", adminBody)
	}
	var testEvent map[string]any
	for _, rawItem := range items {
		item, _ := rawItem.(map[string]any)
		if item["kind"] == "feedback.test" {
			testEvent = item
			break
		}
	}
	if testEvent == nil {
		t.Fatalf("Syntropy test event missing from admin response: %v", items)
	}
	if testEvent["message"] != "Syntropy feedback reporting test." ||
		testEvent["severity"] != "info" || testEvent["source"] != "master" ||
		testEvent["user_email"] != "owner@example.com" ||
		testEvent["access_key_name"] != "Feedback ingress" ||
		testEvent["master_id"] != "master-test" {
		t.Fatalf("Syntropy payload fields did not survive persistence: %v", testEvent)
	}
	attributes, _ := testEvent["attributes"].(map[string]any)
	if attributes["credential_source"] != "syntropy_account" {
		t.Fatalf("Syntropy attributes missing: %v", testEvent)
	}
	stats, _ := adminBody["stats"].(map[string]any)
	if stats["total"] != float64(2) || stats["last_24h"] != float64(2) ||
		stats["errors_24h"] != float64(1) || stats["tests"] != float64(1) {
		t.Fatalf("unexpected Syntropy feedback stats %v", stats)
	}
}

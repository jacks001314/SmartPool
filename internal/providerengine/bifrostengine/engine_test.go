package bifrostengine

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/maximhq/bifrost/core/schemas"
	"github.com/syntropy/model-gateway/internal/providerengine"
)

func TestBifrostDirectKeyResponsesAndStream(t *testing.T) {
	t.Parallel()
	server := newBifrostTestServer(t)
	defer server.Close()

	engine, err := New(context.Background(), Config{
		OpenAIBaseURL: server.URL, DeepSeekBaseURL: server.URL,
		AllowPrivate: true, Timeout: 5 * time.Second, StreamIdle: 5 * time.Second,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer engine.Close()

	openAI := providerengine.Credential{
		ConnectionID: "conn_openai", Provider: "openai", Model: "upstream-openai", APIKey: "test-key-openai",
	}
	result, err := engine.Responses(context.Background(), openAI, json.RawMessage(`{"model":"public/model","input":"hello","store":true}`), "openai/public")
	if err != nil {
		t.Fatalf("Responses: %v", err)
	}
	var response map[string]any
	if err := json.Unmarshal(result.Body, &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response["model"] != "openai/public" {
		t.Fatalf("public model was not restored: %v", response["model"])
	}
	if result.Usage.InputTokens != 12 || result.Usage.OutputTokens != 4 || result.Usage.Source != "provider" {
		t.Fatalf("unexpected usage: %#v", result.Usage)
	}
	if strings.Contains(string(result.Body), "must-not-leak") || strings.Contains(string(result.Body), "raw_request") {
		t.Fatalf("provider internals leaked in response: %s", result.Body)
	}

	stream, err := engine.ResponsesStream(context.Background(), openAI, json.RawMessage(`{"model":"public/model","input":"stream","stream":true}`), "openai/public")
	if err != nil {
		t.Fatalf("ResponsesStream: %v", err)
	}
	defer stream.Close()
	var names []string
	timeout := time.After(5 * time.Second)
	for {
		select {
		case event, ok := <-stream.Events:
			if !ok {
				if err := stream.Err(); err != nil {
					t.Fatalf("stream error: %v", err)
				}
				if !contains(names, "response.completed") {
					t.Fatalf("completed event missing: %v", names)
				}
				if stream.Usage().InputTokens != 12 {
					t.Fatalf("stream usage not captured: %#v", stream.Usage())
				}
				return
			}
			if strings.Contains(string(event.Data), "must-not-leak") || strings.Contains(string(event.Data), "raw_response") {
				t.Fatalf("provider internals leaked in stream event %s: %s", event.Name, event.Data)
			}
			names = append(names, event.Name)
		case <-timeout:
			t.Fatalf("timed out waiting for stream, received %v", names)
		}
	}
}

func TestBifrostDeepSeekResponsesUseChatAdapter(t *testing.T) {
	t.Parallel()
	server := newBifrostTestServer(t)
	defer server.Close()
	engine, err := New(context.Background(), Config{
		OpenAIBaseURL: server.URL, DeepSeekBaseURL: server.URL,
		AllowPrivate: true, Timeout: 5 * time.Second, StreamIdle: 5 * time.Second,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer engine.Close()
	credential := providerengine.Credential{
		ConnectionID: "conn_deepseek", Provider: "deepseek", Model: "deepseek-chat", APIKey: "test-key-deepseek",
	}
	result, err := engine.Responses(context.Background(), credential, json.RawMessage(`{"model":"ignored","input":"hello deepseek"}`), "deepseek/deepseek-chat")
	if err != nil {
		t.Fatalf("Responses: %v", err)
	}
	var response map[string]any
	if err := json.Unmarshal(result.Body, &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response["model"] != "deepseek/deepseek-chat" {
		t.Fatalf("public model was not restored: %v", response["model"])
	}
}

func TestBifrostCustomProviderUsesOpenAIAdapter(t *testing.T) {
	t.Parallel()
	server := newBifrostTestServer(t)
	defer server.Close()
	engine, err := New(context.Background(), Config{
		OpenAIBaseURL: server.URL, DeepSeekBaseURL: server.URL,
		AllowPrivate: true, Timeout: 5 * time.Second, StreamIdle: 5 * time.Second,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer engine.Close()

	result, err := engine.Responses(context.Background(), providerengine.Credential{
		ConnectionID: "conn_custom", Provider: "my-relay", BaseURL: server.URL,
		Model: "custom-model", APIKey: "test-key-custom",
	}, json.RawMessage(`{"input":"hello custom"}`), "my-relay/custom-model")
	if err != nil {
		t.Fatalf("Responses: %v", err)
	}
	var response map[string]any
	if err := json.Unmarshal(result.Body, &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response["model"] != "my-relay/custom-model" {
		t.Fatalf("public model was not restored: %v", response["model"])
	}
}

func TestBifrostDeepSeekResponsesStreamUsesChatAdapter(t *testing.T) {
	t.Parallel()
	server := newBifrostTestServer(t)
	defer server.Close()
	engine, err := New(context.Background(), Config{
		OpenAIBaseURL: server.URL, DeepSeekBaseURL: server.URL,
		AllowPrivate: true, Timeout: 5 * time.Second, StreamIdle: 5 * time.Second,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer engine.Close()
	credential := providerengine.Credential{
		ConnectionID: "conn_deepseek", Provider: "deepseek", Model: "deepseek-chat", APIKey: "test-key-deepseek",
	}
	stream, err := engine.ResponsesStream(context.Background(), credential, json.RawMessage(`{"model":"ignored","input":"stream deepseek","stream":true}`), "deepseek/deepseek-chat")
	if err != nil {
		t.Fatalf("ResponsesStream: %v", err)
	}
	defer stream.Close()
	var names []string
	timeout := time.After(5 * time.Second)
	for {
		select {
		case event, ok := <-stream.Events:
			if !ok {
				if err := stream.Err(); err != nil {
					t.Fatalf("stream error: %v", err)
				}
				if !contains(names, "response.completed") {
					t.Fatalf("completed event missing: %v", names)
				}
				if stream.Usage().InputTokens == 0 || stream.Usage().OutputTokens == 0 {
					t.Fatalf("stream usage not captured: %#v", stream.Usage())
				}
				return
			}
			names = append(names, event.Name)
		case <-timeout:
			t.Fatalf("timed out waiting for stream, received %v", names)
		}
	}
}

func TestBifrostEngineReadinessTracksShutdown(t *testing.T) {
	t.Parallel()
	server := newBifrostTestServer(t)
	defer server.Close()
	engine, err := New(context.Background(), Config{
		OpenAIBaseURL: server.URL, DeepSeekBaseURL: server.URL,
		AllowPrivate: true, Timeout: 5 * time.Second, StreamIdle: 5 * time.Second,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := engine.CheckReady(context.Background()); err != nil {
		t.Fatalf("CheckReady before shutdown: %v", err)
	}
	engine.Close()
	if err := engine.CheckReady(context.Background()); err == nil {
		t.Fatal("CheckReady must fail after shutdown")
	}
}

func TestBifrostForwardsResponsesTools(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/responses" {
			http.NotFound(w, r)
			return
		}
		body := decodeBody(t, r)
		tools, _ := body["tools"].([]any)
		if len(tools) != 1 {
			t.Errorf("expected one forwarded tool, got %#v", body["tools"])
		}
		writeJSON(w, 200, map[string]any{
			"id": "resp_tool", "object": "response", "created_at": time.Now().Unix(), "status": "completed",
			"model": body["model"], "output": []any{map[string]any{
				"id": "fc_test", "type": "function_call", "status": "completed", "call_id": "call_test",
				"name": "shell", "arguments": `{"command":"echo ok"}`,
			}},
			"usage": map[string]any{"input_tokens": 8, "output_tokens": 5, "total_tokens": 13},
		})
	}))
	defer server.Close()
	engine, err := New(context.Background(), Config{
		OpenAIBaseURL: server.URL, DeepSeekBaseURL: server.URL,
		AllowPrivate: true, Timeout: 5 * time.Second, StreamIdle: 5 * time.Second,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer engine.Close()
	body := json.RawMessage(`{"model":"ignored","input":"run a tool","tools":[{"type":"function","name":"shell","description":"Run a command","parameters":{"type":"object","properties":{"command":{"type":"string"}},"required":["command"]}}]}`)
	result, err := engine.Responses(context.Background(), providerengine.Credential{
		ConnectionID: "conn_tool", Provider: "openai", Model: "gpt-5.1", APIKey: "test-key-tool",
	}, body, "openai/gpt-5.1")
	if err != nil {
		t.Fatalf("Responses: %v", err)
	}
	if !strings.Contains(string(result.Body), `"type":"function_call"`) || !strings.Contains(string(result.Body), `"name":"shell"`) {
		t.Fatalf("tool call was not returned: %s", result.Body)
	}
}

func TestBifrostInvalidRequestErrorPreservesSafeProviderDetails(t *testing.T) {
	t.Parallel()
	status := 400
	errorType := "invalid_request_error"
	errorCode := "invalid_request_error"
	message := "The prompt is too long. Bearer sk-test-secret-token must never be exposed."
	param := "input"
	mapped := providerengine.As(mapBifrostError(&schemas.BifrostError{
		StatusCode: &status,
		Error: &schemas.ErrorField{
			Type: &errorType, Code: &errorCode, Message: message, Param: param,
		},
	}))
	if mapped == nil {
		t.Fatal("expected a provider engine error")
	}
	if mapped.Status != 400 || mapped.Code != "context_length_exceeded" || mapped.Param != "input" {
		t.Fatalf("unexpected mapped error: %#v", mapped)
	}
	if !strings.Contains(mapped.Message, "prompt is too long") {
		t.Fatalf("provider message was lost: %q", mapped.Message)
	}
	if strings.Contains(mapped.Message, "sk-test-secret-token") {
		t.Fatalf("provider credential was exposed: %q", mapped.Message)
	}
}

func TestBifrostProviderErrorsAreNormalized(t *testing.T) {
	t.Parallel()
	server := newBifrostTestServer(t)
	defer server.Close()
	engine, err := New(context.Background(), Config{
		OpenAIBaseURL: server.URL, DeepSeekBaseURL: server.URL,
		AllowPrivate: true, Timeout: 5 * time.Second, StreamIdle: 5 * time.Second,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer engine.Close()
	cases := []struct {
		key    string
		status int
		code   string
	}{
		{key: "fail401-key", status: 424, code: "provider_auth_failed"},
		{key: "fail429-key", status: 429, code: "provider_rate_limited"},
		{key: "fail500-key", status: 502, code: "provider_unavailable"},
	}
	for _, testCase := range cases {
		t.Run(testCase.code, func(t *testing.T) {
			_, err := engine.Responses(context.Background(), providerengine.Credential{
				ConnectionID: "conn_error", Provider: "openai", Model: "gpt-5.1", APIKey: testCase.key,
			}, json.RawMessage(`{"input":"error"}`), "openai/gpt-5.1")
			mapped := providerengine.As(err)
			if mapped == nil || mapped.Status != testCase.status || mapped.Code != testCase.code {
				t.Fatalf("unexpected error: %#v (%v)", mapped, err)
			}
		})
	}
}

func newBifrostTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/models", func(w http.ResponseWriter, r *http.Request) {
		if !authorized(r) {
			writeProviderError(w, 401, "invalid_api_key")
			return
		}
		writeJSON(w, 200, map[string]any{"object": "list", "data": []any{map[string]any{"id": "gpt-5.1", "object": "model"}}})
	})
	mux.HandleFunc("POST /v1/responses", func(w http.ResponseWriter, r *http.Request) {
		if rejectProviderKey(w, r) {
			return
		}
		body := decodeBody(t, r)
		if body["store"] != false {
			t.Errorf("store must be forced to false, got %#v", body["store"])
		}
		if body["stream"] == true {
			writeOpenAIStream(w)
			return
		}
		writeJSON(w, 200, map[string]any{
			"id": "resp_test", "object": "response", "created_at": time.Now().Unix(), "status": "completed",
			"model": body["model"], "output": []any{map[string]any{
				"id": "msg_test", "type": "message", "status": "completed", "role": "assistant",
				"content": []any{map[string]any{"type": "output_text", "text": "hello", "annotations": []any{}}},
			}},
			"usage":                 map[string]any{"input_tokens": 12, "output_tokens": 4, "total_tokens": 16},
			"provider_extra_fields": map[string]any{"secret": "must-not-leak"},
		})
	})
	mux.HandleFunc("POST /chat/completions", func(w http.ResponseWriter, r *http.Request) {
		if rejectProviderKey(w, r) {
			return
		}
		body := decodeBody(t, r)
		if body["model"] != "deepseek-chat" {
			t.Errorf("unexpected upstream model: %#v", body["model"])
		}
		if body["stream"] == true {
			writeDeepSeekStream(w)
			return
		}
		writeJSON(w, 200, map[string]any{
			"id": "chatcmpl_test", "object": "chat.completion", "created": time.Now().Unix(), "model": body["model"],
			"choices": []any{map[string]any{"index": 0, "message": map[string]any{"role": "assistant", "content": "deepseek hello"}, "finish_reason": "stop"}},
			"usage":   map[string]any{"prompt_tokens": 9, "completion_tokens": 3, "total_tokens": 12},
		})
	})
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Logf("mock provider request: %s %s", r.Method, r.URL.RequestURI())
		mux.ServeHTTP(w, r)
	}))
}

func writeDeepSeekStream(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/event-stream")
	flusher, _ := w.(http.Flusher)
	chunks := []string{
		`{"id":"chatcmpl_stream","object":"chat.completion.chunk","created":1700000000,"model":"deepseek-chat","choices":[{"index":0,"delta":{"role":"assistant"},"finish_reason":null}]}`,
		`{"id":"chatcmpl_stream","object":"chat.completion.chunk","created":1700000000,"model":"deepseek-chat","choices":[{"index":0,"delta":{"content":"deepseek hello"},"finish_reason":null}]}`,
		`{"id":"chatcmpl_stream","object":"chat.completion.chunk","created":1700000000,"model":"deepseek-chat","choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":9,"completion_tokens":3,"total_tokens":12}}`,
	}
	for _, chunk := range chunks {
		fmt.Fprintf(w, "data: %s\n\n", chunk)
		if flusher != nil {
			flusher.Flush()
		}
	}
	_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
	if flusher != nil {
		flusher.Flush()
	}
}

func rejectProviderKey(w http.ResponseWriter, r *http.Request) bool {
	if !authorized(r) {
		writeProviderError(w, 401, "invalid_api_key")
		return true
	}
	if strings.Contains(strings.ToLower(r.Header.Get("Authorization")), "fail401") {
		writeProviderError(w, 401, "invalid_api_key")
		return true
	}
	if strings.Contains(strings.ToLower(r.Header.Get("Authorization")), "fail429") {
		writeProviderError(w, 429, "rate_limit_exceeded")
		return true
	}
	if strings.Contains(strings.ToLower(r.Header.Get("Authorization")), "fail500") {
		writeProviderError(w, 500, "server_error")
		return true
	}
	return false
}

func authorized(r *http.Request) bool {
	authorization := strings.ToLower(r.Header.Get("Authorization"))
	return strings.HasPrefix(authorization, "bearer test-key-") || strings.Contains(authorization, "fail401") || strings.Contains(authorization, "fail429") || strings.Contains(authorization, "fail500")
}

func decodeBody(t *testing.T, r *http.Request) map[string]any {
	t.Helper()
	defer r.Body.Close()
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatalf("read request: %v", err)
	}
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("decode request: %v: %s", err, raw)
	}
	return body
}

func writeOpenAIStream(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/event-stream")
	flusher, _ := w.(http.Flusher)
	events := []struct {
		name string
		data string
	}{
		{"response.created", `{"type":"response.created","sequence_number":0,"response":{"id":"resp_stream","object":"response","status":"in_progress","model":"gpt-5.1","output":[]}}`},
		{"response.output_text.delta", `{"type":"response.output_text.delta","sequence_number":1,"item_id":"msg_stream","output_index":0,"content_index":0,"delta":"hello"}`},
		{"response.completed", `{"type":"response.completed","sequence_number":2,"response":{"id":"resp_stream","object":"response","status":"completed","model":"gpt-5.1","output":[],"usage":{"input_tokens":12,"output_tokens":4,"total_tokens":16}}}`},
	}
	for _, event := range events {
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event.name, event.data)
		if flusher != nil {
			flusher.Flush()
		}
	}
}

func writeProviderError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]any{"error": map[string]any{"type": "invalid_request_error", "code": code, "message": code}})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

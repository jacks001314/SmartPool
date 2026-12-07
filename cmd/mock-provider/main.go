package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

type responsesRequest struct {
	Model           string            `json:"model"`
	Input           json.RawMessage   `json:"input"`
	Stream          bool              `json:"stream"`
	MaxOutputTokens *int              `json:"max_output_tokens"`
	Tools           []json.RawMessage `json:"tools"`
}

type chatRequest struct {
	Model    string            `json:"model"`
	Messages []json.RawMessage `json:"messages"`
	Stream   bool              `json:"stream"`
	Tools    []json.RawMessage `json:"tools"`
}

func main() {
	listen := os.Getenv("MOCK_ADDR")
	if listen == "" {
		listen = "127.0.0.1:18090"
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, map[string]any{"status": "ok"})
	})
	mux.HandleFunc("GET /v1/models", handleModels)
	mux.HandleFunc("POST /v1/responses", handleResponses)
	mux.HandleFunc("POST /v1/chat/completions", handleChat)
	mux.HandleFunc("GET /models", handleModels)
	mux.HandleFunc("POST /chat/completions", handleChat)
	log.Printf("mock provider listening on %s", listen)
	if err := http.ListenAndServe(listen, mux); err != nil {
		log.Fatal(err)
	}
}

func handleModels(w http.ResponseWriter, r *http.Request) {
	if rejectKey(w, r) {
		return
	}
	models := []string{"gpt-5.1", "gpt-5-mini", "gpt-5-codex", "deepseek-chat", "deepseek-reasoner"}
	data := make([]map[string]any, 0, len(models))
	for _, model := range models {
		data = append(data, map[string]any{"id": model, "object": "model", "created": 1700000000, "owned_by": "mock"})
	}
	writeJSON(w, http.StatusOK, map[string]any{"object": "list", "data": data})
}

func handleResponses(w http.ResponseWriter, r *http.Request) {
	if rejectKey(w, r) {
		return
	}
	var request responsesRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		writeError(w, 400, "invalid_request", "Mock request body is invalid.")
		return
	}
	text := mockText(extractInputText(request.Input))
	if request.Stream {
		streamResponses(w, request, text)
		return
	}
	response := responsesObject(request.Model, text, "completed")
	writeJSON(w, http.StatusOK, response)
}

func handleChat(w http.ResponseWriter, r *http.Request) {
	if rejectKey(w, r) {
		return
	}
	var request chatRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		writeError(w, 400, "invalid_request", "Mock request body is invalid.")
		return
	}
	text := mockText(extractChatText(request.Messages))
	if request.Stream {
		streamChat(w, request.Model, text)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id": "chatcmpl_mock", "object": "chat.completion", "created": time.Now().Unix(), "model": request.Model,
		"choices": []map[string]any{{"index": 0, "message": map[string]any{"role": "assistant", "content": text}, "finish_reason": "stop"}},
		"usage":   map[string]any{"prompt_tokens": 12, "completion_tokens": estimate(text), "total_tokens": 12 + estimate(text)},
	})
}

func streamResponses(w http.ResponseWriter, request responsesRequest, text string) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, 500, "internal_error", "Streaming is unavailable.")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	sequence := 0
	created := responsesObject(request.Model, "", "in_progress")
	created["output"] = []any{}
	sendSSE(w, flusher, "response.created", map[string]any{"type": "response.created", "sequence_number": sequence, "response": created})
	sequence++
	sendSSE(w, flusher, "response.in_progress", map[string]any{"type": "response.in_progress", "sequence_number": sequence, "response": created})
	sequence++
	itemID := "msg_mock"
	sendSSE(w, flusher, "response.output_item.added", map[string]any{
		"type": "response.output_item.added", "sequence_number": sequence, "output_index": 0,
		"item": map[string]any{"id": itemID, "type": "message", "status": "in_progress", "role": "assistant", "content": []any{}},
	})
	sequence++
	sendSSE(w, flusher, "response.content_part.added", map[string]any{
		"type": "response.content_part.added", "sequence_number": sequence, "item_id": itemID,
		"output_index": 0, "content_index": 0, "part": map[string]any{"type": "output_text", "text": "", "annotations": []any{}},
	})
	sequence++
	for _, chunk := range chunks(text, 8) {
		sendSSE(w, flusher, "response.output_text.delta", map[string]any{
			"type": "response.output_text.delta", "sequence_number": sequence, "item_id": itemID,
			"output_index": 0, "content_index": 0, "delta": chunk,
		})
		sequence++
		time.Sleep(20 * time.Millisecond)
	}
	sendSSE(w, flusher, "response.output_text.done", map[string]any{
		"type": "response.output_text.done", "sequence_number": sequence, "item_id": itemID,
		"output_index": 0, "content_index": 0, "text": text,
	})
	sequence++
	sendSSE(w, flusher, "response.content_part.done", map[string]any{
		"type": "response.content_part.done", "sequence_number": sequence, "item_id": itemID,
		"output_index": 0, "content_index": 0, "part": map[string]any{"type": "output_text", "text": text, "annotations": []any{}},
	})
	sequence++
	sendSSE(w, flusher, "response.output_item.done", map[string]any{
		"type": "response.output_item.done", "sequence_number": sequence, "output_index": 0,
		"item": map[string]any{"id": itemID, "type": "message", "status": "completed", "role": "assistant", "content": []map[string]any{{"type": "output_text", "text": text, "annotations": []any{}}}},
	})
	sequence++
	completed := responsesObject(request.Model, text, "completed")
	sendSSE(w, flusher, "response.completed", map[string]any{"type": "response.completed", "sequence_number": sequence, "response": completed})
}

func streamChat(w http.ResponseWriter, model, text string) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, 500, "internal_error", "Streaming is unavailable.")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	base := map[string]any{"id": "chatcmpl_mock", "object": "chat.completion.chunk", "created": time.Now().Unix(), "model": model}
	first := clone(base)
	first["choices"] = []any{map[string]any{"index": 0, "delta": map[string]any{"role": "assistant"}, "finish_reason": nil}}
	sendChatChunk(w, flusher, first)
	for _, chunk := range chunks(text, 8) {
		value := clone(base)
		value["choices"] = []any{map[string]any{"index": 0, "delta": map[string]any{"content": chunk}, "finish_reason": nil}}
		sendChatChunk(w, flusher, value)
		time.Sleep(20 * time.Millisecond)
	}
	last := clone(base)
	last["choices"] = []any{map[string]any{"index": 0, "delta": map[string]any{}, "finish_reason": "stop"}}
	last["usage"] = map[string]any{"prompt_tokens": 12, "completion_tokens": estimate(text), "total_tokens": 12 + estimate(text)}
	sendChatChunk(w, flusher, last)
	_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
	flusher.Flush()
}

func responsesObject(model, text, status string) map[string]any {
	output := []any{}
	if text != "" {
		output = append(output, map[string]any{
			"id": "msg_mock", "type": "message", "status": "completed", "role": "assistant",
			"content": []any{map[string]any{"type": "output_text", "text": text, "annotations": []any{}}},
		})
	}
	return map[string]any{
		"id": "resp_mock", "object": "response", "created_at": time.Now().Unix(), "status": status,
		"model": model, "output": output,
		"usage": map[string]any{
			"input_tokens": 12, "input_tokens_details": map[string]any{"cached_tokens": 0},
			"output_tokens": estimate(text), "total_tokens": 12 + estimate(text),
		},
	}
}

func rejectKey(w http.ResponseWriter, r *http.Request) bool {
	header := r.Header.Get("Authorization")
	if !strings.HasPrefix(header, "Bearer ") || strings.TrimSpace(header) == "Bearer" {
		writeError(w, 401, "invalid_api_key", "Mock provider requires an API key.")
		return true
	}
	key := strings.ToLower(header)
	switch {
	case strings.Contains(key, "fail401"):
		writeError(w, 401, "provider_auth_failed", "Mock provider rejected the key.")
		return true
	case strings.Contains(key, "fail429"):
		writeError(w, 429, "provider_rate_limited", "Mock provider is rate limiting.")
		return true
	case strings.Contains(key, "fail500"):
		writeError(w, 500, "provider_unavailable", "Mock provider failed.")
		return true
	}
	return false
}

func extractInputText(raw json.RawMessage) string {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	var items []map[string]any
	if json.Unmarshal(raw, &items) == nil {
		var result []string
		for _, item := range items {
			if content, ok := item["content"]; ok {
				result = append(result, extractContent(content))
			}
		}
		return strings.Join(result, " ")
	}
	return ""
}

func extractChatText(raw []json.RawMessage) string {
	var result []string
	for _, item := range raw {
		var message map[string]any
		if json.Unmarshal(item, &message) == nil {
			if content, ok := message["content"]; ok {
				result = append(result, extractContent(content))
			}
		}
	}
	return strings.Join(result, " ")
}

func extractContent(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case []any:
		var result []string
		for _, part := range typed {
			switch item := part.(type) {
			case string:
				result = append(result, item)
			case map[string]any:
				if text, ok := item["text"].(string); ok {
					result = append(result, text)
				}
				if text, ok := item["content"].(string); ok {
					result = append(result, text)
				}
			}
		}
		return strings.Join(result, " ")
	default:
		return ""
	}
}

func mockText(input string) string {
	input = strings.TrimSpace(input)
	if input == "" {
		return "OK from mock provider."
	}
	if strings.Contains(strings.ToLower(input), "tool") {
		return "Mock tool request received: " + input
	}
	return "Mock response: " + input
}

func chunks(text string, size int) []string {
	runes := []rune(text)
	var result []string
	for start := 0; start < len(runes); start += size {
		end := start + size
		if end > len(runes) {
			end = len(runes)
		}
		result = append(result, string(runes[start:end]))
	}
	if len(result) == 0 {
		result = []string{""}
	}
	return result
}

func estimate(text string) int {
	count := len([]rune(text)) / 4
	if count < 1 {
		return 1
	}
	return count
}

func sendSSE(w http.ResponseWriter, flusher http.Flusher, event string, value any) {
	data, _ := json.Marshal(value)
	_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, data)
	flusher.Flush()
}

func sendChatChunk(w http.ResponseWriter, flusher http.Flusher, value any) {
	data, _ := json.Marshal(value)
	_, _ = fmt.Fprintf(w, "data: %s\n\n", data)
	flusher.Flush()
}

func clone(value map[string]any) map[string]any {
	result := make(map[string]any, len(value))
	for key, item := range value {
		result[key] = item
	}
	return result
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]any{"type": "invalid_request_error", "code": code, "message": message}})
}

package chatgpt

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const (
	defaultUserAgent     = "codex_cli_rs/0.154.0"
	toolOriginator       = "codex_cli_rs"
	defaultClientVersion = "0.154.0"
)

var droppedFields = []string{
	"previous_response_id", "generate", "prompt_cache_retention", "safety_identifier",
	"max_output_tokens", "max_completion_tokens", "temperature", "top_p", "truncation",
	"prompt_cache_options", "user", "context_management", "metadata", "service_tier_options",
}

type Client struct {
	BaseURL    string
	HTTPClient *http.Client
	Timeout    time.Duration
}

func NewClient(baseURL string, client *http.Client, timeout time.Duration) *Client {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = DefaultBaseURL
	}
	if client == nil {
		client = &http.Client{}
	}
	if timeout <= 0 {
		timeout = 10 * time.Minute
	}
	return &Client{BaseURL: strings.TrimRight(baseURL, "/"), HTTPClient: client, Timeout: timeout}
}

func (c *Client) request(ctx context.Context, method, path string, creds Credentials, body []byte, accept string) (*http.Request, error) {
	request, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "Bearer "+creds.AccessToken)
	request.Header.Set("Accept", accept)
	request.Header.Set("Originator", toolOriginator)
	request.Header.Set("User-Agent", defaultUserAgent)
	if strings.TrimSpace(creds.SessionID) != "" {
		request.Header.Set("session-id", creds.SessionID)
		request.Header.Set("x-client-request-id", creds.SessionID)
	}
	if strings.TrimSpace(creds.AccountID) != "" {
		request.Header.Set("ChatGPT-Account-Id", creds.AccountID)
	}
	if len(body) > 0 {
		request.Header.Set("Content-Type", "application/json")
	}
	return request, nil
}

func (c *Client) Models(ctx context.Context, creds Credentials) ([]string, error) {
	path := "/codex/models?client_version=" + defaultClientVersion
	request, err := c.request(ctx, http.MethodGet, path, creds, nil, "application/json")
	if err != nil {
		return nil, err
	}
	response, err := c.HTTPClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return nil, responseError(response)
	}
	var payload struct {
		Models []struct {
			Slug string `json:"slug"`
		} `json:"models"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 16<<20)).Decode(&payload); err != nil {
		return nil, err
	}
	result := make([]string, 0, len(payload.Models))
	seen := map[string]bool{}
	for _, item := range payload.Models {
		slug := strings.TrimSpace(item.Slug)
		if slug == "" || seen[slug] {
			continue
		}
		seen[slug] = true
		result = append(result, slug)
	}
	return result, nil
}

func PrepareResponses(body []byte, model string) ([]byte, error) {
	if !gjson.ValidBytes(body) {
		return nil, errors.New("invalid JSON body")
	}
	prepared := append([]byte(nil), body...)
	var err error
	set := func(path string, value any) {
		if err == nil {
			prepared, err = sjson.SetBytes(prepared, path, value)
		}
	}
	remove := func(path string) {
		if err == nil {
			prepared, err = sjson.DeleteBytes(prepared, path)
		}
	}
	set("model", model)
	set("stream", true)
	set("store", false)
	for _, field := range droppedFields {
		remove(field)
	}
	if !gjson.GetBytes(prepared, "stream_options.reasoning_summary_delivery").Exists() {
		remove("stream_options")
	}
	if !gjson.GetBytes(prepared, "instructions").Exists() {
		set("instructions", "")
	}
	if input := gjson.GetBytes(prepared, "input"); input.Type == gjson.String {
		set("input", []map[string]any{{
			"type": "message", "role": "user",
			"content": []map[string]string{{"type": "input_text", "text": input.String()}},
		}})
	}
	if err != nil {
		return nil, err
	}
	gjson.GetBytes(prepared, "input").ForEach(func(key, item gjson.Result) bool {
		index := key.String()
		if item.Get("role").String() == "system" {
			set("input."+index+".role", "developer")
		}
		if item.Get("type").String() == "function_call" && strings.TrimSpace(item.Get("arguments").String()) == "" {
			set("input."+index+".arguments", "{}")
		}
		return true
	})
	gjson.GetBytes(prepared, "tools").ForEach(func(key, tool gjson.Result) bool {
		if strings.HasPrefix(tool.Get("type").String(), "web_search_preview") {
			set("tools."+key.String()+".type", "web_search")
		}
		return true
	})
	if !gjson.GetBytes(prepared, "reasoning.effort").Exists() {
		set("reasoning.effort", "medium")
	}
	if !includes(prepared, "reasoning.encrypted_content") {
		include := []string{"reasoning.encrypted_content"}
		gjson.GetBytes(prepared, "include").ForEach(func(_, item gjson.Result) bool {
			include = append(include, item.String())
			return true
		})
		set("include", include)
	}
	if !gjson.GetBytes(prepared, "tools").IsArray() || len(gjson.GetBytes(prepared, "tools").Array()) == 0 {
		remove("parallel_tool_calls")
	} else if !gjson.GetBytes(prepared, "parallel_tool_calls").Exists() {
		set("parallel_tool_calls", true)
	}
	return prepared, err
}

func includes(body []byte, value string) bool {
	found := false
	gjson.GetBytes(body, "include").ForEach(func(_, item gjson.Result) bool {
		if item.String() == value {
			found = true
		}
		return !found
	})
	return found
}

func (c *Client) PostResponses(ctx context.Context, creds Credentials, body []byte) (*http.Response, error) {
	request, err := c.request(ctx, http.MethodPost, "/codex/responses", creds, body, "text/event-stream")
	if err != nil {
		return nil, err
	}
	return c.HTTPClient.Do(request)
}

func (c *Client) PostCompact(ctx context.Context, creds Credentials, body []byte) (*http.Response, error) {
	request, err := c.request(ctx, http.MethodPost, "/codex/responses/compact", creds, body, "application/json")
	if err != nil {
		return nil, err
	}
	return c.HTTPClient.Do(request)
}

func responseError(response *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(response.Body, 64<<10))
	return &HTTPError{Status: response.StatusCode, Body: string(body)}
}

type HTTPError struct {
	Status int
	Body   string
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("chatgpt upstream returned %d: %s", e.Status, strings.TrimSpace(e.Body))
}

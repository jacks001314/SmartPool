package chatgpt

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/syntropy/model-gateway/internal/providerengine"
)

type Engine struct {
	client *Client
}

func NewEngine(baseURL string, timeout time.Duration) *Engine {
	return &Engine{client: NewClient(baseURL, &http.Client{Timeout: timeout}, timeout)}
}

func (e *Engine) credential(cred providerengine.Credential) (Credentials, error) {
	parsed, err := ParseCredentials(cred.APIKey)
	if err != nil {
		return Credentials{}, reauthError()
	}
	parsed.SessionID = cred.RequestID
	return parsed, nil
}

func (e *Engine) Validate(ctx context.Context, cred providerengine.Credential) error {
	_, err := e.Models(ctx, cred)
	return err
}

func (e *Engine) Models(ctx context.Context, cred providerengine.Credential) ([]string, error) {
	parsed, err := e.credential(cred)
	if err != nil {
		return nil, err
	}
	models, err := e.client.Models(ctx, parsed)
	if err != nil {
		return nil, mapHTTPError(err)
	}
	return models, nil
}

func (e *Engine) Responses(ctx context.Context, cred providerengine.Credential, body json.RawMessage, publicModelID string) (*providerengine.Result, error) {
	parsed, err := e.credential(cred)
	if err != nil {
		return nil, err
	}
	prepared, err := PrepareResponses(body, cred.Model)
	if err != nil {
		return nil, invalidRequest()
	}
	response, err := e.client.PostResponses(ctx, parsed, prepared)
	if err != nil {
		return nil, mapHTTPError(err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return nil, mapHTTPError(responseError(response))
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, 16<<20))
	if err != nil {
		return nil, upstreamError()
	}
	result, usage, err := collectCompletion(data, publicModelID)
	if err != nil {
		return nil, err
	}
	return &providerengine.Result{Body: result, Usage: providerengine.Usage{InputTokens: usage.InputTokens, OutputTokens: usage.OutputTokens, Source: "provider"}}, nil
}

package bifrostengine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	bifrost "github.com/maximhq/bifrost/core"
	"github.com/maximhq/bifrost/core/providers/openai"
	"github.com/maximhq/bifrost/core/schemas"
	"github.com/syntropy/model-gateway/internal/policy"
	"github.com/syntropy/model-gateway/internal/providerengine"
)

type Config struct {
	OpenAIBaseURL   string
	DeepSeekBaseURL string
	AllowPrivate    bool
	Timeout         time.Duration
	StreamIdle      time.Duration
}

type Engine struct {
	mu              sync.Mutex
	clients         map[string]*bifrost.Bifrost
	defaultBaseURLs map[string]string
	allowPrivate    bool
	timeout         time.Duration
	streamIdle      time.Duration
}

const maxProviderClients = 256

func New(ctx context.Context, cfg Config) (*Engine, error) {
	if cfg.Timeout <= 0 {
		cfg.Timeout = 10 * time.Minute
	}
	if cfg.StreamIdle <= 0 {
		cfg.StreamIdle = 2 * time.Minute
	}
	urlPolicy := policy.URLPolicy{AllowPrivate: cfg.AllowPrivate}
	openAIBaseURL, err := urlPolicy.Normalize("openai", cfg.OpenAIBaseURL)
	if err != nil {
		return nil, fmt.Errorf("openai base URL: %w", err)
	}
	deepSeekBaseURL, err := urlPolicy.Normalize("deepseek", cfg.DeepSeekBaseURL)
	if err != nil {
		return nil, fmt.Errorf("deepseek base URL: %w", err)
	}
	engine := &Engine{
		clients: map[string]*bifrost.Bifrost{},
		defaultBaseURLs: map[string]string{
			"openai": openAIBaseURL, "deepseek": deepSeekBaseURL,
		},
		allowPrivate: cfg.AllowPrivate,
		timeout:      cfg.Timeout,
		streamIdle:   cfg.StreamIdle,
	}
	if _, err := engine.clientFor(ctx, "openai", openAIBaseURL); err != nil {
		return nil, fmt.Errorf("initialize openai provider: %w", err)
	}
	if _, err := engine.clientFor(ctx, "deepseek", deepSeekBaseURL); err != nil {
		engine.Close()
		return nil, fmt.Errorf("initialize deepseek provider: %w", err)
	}
	return engine, nil
}

func (e *Engine) clientFor(ctx context.Context, provider, rawBaseURL string) (*bifrost.Bifrost, error) {
	provider = strings.ToLower(strings.TrimSpace(provider))
	providerID := providerType(provider)
	if providerID == "" {
		return nil, &providerengine.Error{Status: 400, Code: "unsupported_provider", Message: "The provider is not supported."}
	}
	if strings.TrimSpace(rawBaseURL) == "" {
		rawBaseURL = e.defaultBaseURLs[provider]
	}
	normalized, err := (policy.URLPolicy{AllowPrivate: e.allowPrivate}).Normalize(provider, rawBaseURL)
	if err != nil {
		return nil, &providerengine.Error{Status: 400, Code: "invalid_base_url", Message: "The provider Base URL is not allowed."}
	}
	key := provider + "\n" + normalized
	e.mu.Lock()
	defer e.mu.Unlock()
	if client := e.clients[key]; client != nil {
		return client, nil
	}
	if e.clients == nil {
		return nil, &providerengine.Error{Status: 503, Code: "gateway_shutting_down", Message: "The gateway is shutting down."}
	}
	if len(e.clients) >= maxProviderClients {
		return nil, &providerengine.Error{Status: 503, Code: "provider_capacity", Message: "Too many distinct provider endpoints are configured."}
	}
	account := &directAccount{configs: map[schemas.ModelProvider]*schemas.ProviderConfig{
		providerID: e.providerConfig(normalized),
	}}
	client, err := bifrost.Init(ctx, schemas.BifrostConfig{
		Account:         account,
		Logger:          noopLogger{},
		InitialPoolSize: 32,
	})
	if err != nil {
		return nil, fmt.Errorf("initialize Bifrost for %s: %w", provider, err)
	}
	e.clients[key] = client
	return client, nil
}

func (e *Engine) providerConfig(baseURL string) *schemas.ProviderConfig {
	return &schemas.ProviderConfig{
		NetworkConfig: schemas.NetworkConfig{
			BaseURL:                        providerBaseRoot(baseURL),
			DefaultRequestTimeoutInSeconds: int(e.timeout.Seconds()),
			MaxRetries:                     0,
			StreamIdleTimeoutInSeconds:     int(e.streamIdle.Seconds()),
			KeepAliveTimeoutInSeconds:      30,
			MaxConnsPerHost:                100,
			AllowPrivateNetwork:            e.allowPrivate,
		},
		ConcurrencyAndBufferSize: schemas.ConcurrencyAndBufferSize{
			Concurrency: 100,
			BufferSize:  500,
		},
		OpenAIConfig: &schemas.OpenAIConfig{DisableStore: true},
	}
}

func (e *Engine) CheckReady(context.Context) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.clients == nil {
		return errors.New("provider engine is shut down")
	}
	for provider, baseURL := range e.defaultBaseURLs {
		if e.clients[provider+"\n"+baseURL] == nil {
			return fmt.Errorf("provider engine is missing %s", provider)
		}
	}
	return nil
}

func (e *Engine) Close() {
	if e == nil {
		return
	}
	e.mu.Lock()
	clients := e.clients
	e.clients = nil
	e.mu.Unlock()
	for _, client := range clients {
		if client != nil {
			client.Shutdown()
		}
	}
}

func (e *Engine) BaseURL(provider string) (string, error) {
	value, ok := e.defaultBaseURLs[strings.ToLower(strings.TrimSpace(provider))]
	if !ok {
		return "", fmt.Errorf("unsupported provider %q", provider)
	}
	return value, nil
}

func (e *Engine) Validate(ctx context.Context, cred providerengine.Credential) error {
	client, err := e.clientFor(ctx, cred.Provider, cred.BaseURL)
	if err != nil {
		return err
	}
	bctx, cancel, err := e.contextFor(ctx, cred)
	if err != nil {
		return err
	}
	defer cancel()
	resp, bifrostErr := client.ListModelsRequest(bctx, &schemas.BifrostListModelsRequest{
		Provider: providerType(cred.Provider),
		PageSize: 1000,
	})
	if bifrostErr != nil {
		return mapBifrostError(bifrostErr)
	}
	if resp == nil {
		return &providerengine.Error{Status: 502, Code: "provider_unavailable", Message: "The provider returned an empty model list."}
	}
	return nil
}

func (e *Engine) Models(ctx context.Context, cred providerengine.Credential) ([]string, error) {
	client, err := e.clientFor(ctx, cred.Provider, cred.BaseURL)
	if err != nil {
		return nil, err
	}
	bctx, cancel, err := e.contextFor(ctx, cred)
	if err != nil {
		return nil, err
	}
	defer cancel()
	resp, bifrostErr := client.ListModelsRequest(bctx, &schemas.BifrostListModelsRequest{
		Provider: providerType(cred.Provider),
		PageSize: 1000,
	})
	if bifrostErr != nil {
		return nil, mapBifrostError(bifrostErr)
	}
	if resp == nil {
		return nil, &providerengine.Error{Status: 502, Code: "provider_unavailable", Message: "The provider returned an empty model list."}
	}
	models := make([]string, 0, len(resp.Data))
	for _, model := range resp.Data {
		if strings.TrimSpace(model.ID) != "" {
			models = append(models, model.ID)
		}
	}
	return models, nil
}

func (e *Engine) Responses(ctx context.Context, cred providerengine.Credential, body json.RawMessage, publicModelID string) (*providerengine.Result, error) {
	client, err := e.clientFor(ctx, cred.Provider, cred.BaseURL)
	if err != nil {
		return nil, err
	}
	bctx, cancel, err := e.contextFor(ctx, cred)
	if err != nil {
		return nil, err
	}
	defer cancel()
	request, err := parseRequest(cred, body)
	if err != nil {
		return nil, err
	}
	response, bifrostErr := client.ResponsesRequest(bctx, request)
	if bifrostErr != nil {
		return nil, mapBifrostError(bifrostErr)
	}
	if response == nil {
		return nil, &providerengine.Error{Status: 502, Code: "provider_unavailable", Message: "The provider returned an empty response."}
	}
	safe := sanitizeResponse(response, publicModelID)
	payload, err := schemas.MarshalSorted(safe)
	if err != nil {
		return nil, &providerengine.Error{Status: 500, Code: "internal_error", Message: "Failed to serialize the provider response."}
	}
	return &providerengine.Result{Body: payload, Usage: usageFromResponse(safe.Usage)}, nil
}

func (e *Engine) ResponsesStream(ctx context.Context, cred providerengine.Credential, body json.RawMessage, publicModelID string) (*providerengine.Stream, error) {
	client, err := e.clientFor(ctx, cred.Provider, cred.BaseURL)
	if err != nil {
		return nil, err
	}
	bctx, cancel, err := e.contextFor(ctx, cred)
	if err != nil {
		return nil, err
	}
	request, err := parseRequest(cred, body)
	if err != nil {
		cancel()
		return nil, err
	}
	source, bifrostErr := client.ResponsesStreamRequest(bctx, request)
	if bifrostErr != nil {
		cancel()
		return nil, mapBifrostError(bifrostErr)
	}
	out := make(chan providerengine.StreamEvent, 8)
	var mu sync.RWMutex
	var currentUsage providerengine.Usage
	var streamErr error
	var closeOnce sync.Once
	closeStream := func() { closeOnce.Do(func() { cancel(); close(out) }) }
	go func() {
		defer closeStream()
		for {
			select {
			case <-bctx.Done():
				mu.Lock()
				streamErr = context.Canceled
				mu.Unlock()
				return
			case chunk, ok := <-source:
				if !ok {
					return
				}
				if chunk == nil {
					continue
				}
				if chunk.BifrostError != nil {
					mapped := mapBifrostError(chunk.BifrostError)
					mu.Lock()
					streamErr = mapped
					mu.Unlock()
					_ = sendEvent(bctx, out, providerengine.StreamEvent{Name: "error", Data: errorEventData(mapped)})
					return
				}
				streamResponse := chunk.BifrostResponsesStreamResponse
				if streamResponse == nil {
					continue
				}
				safe := sanitizeStreamResponse(streamResponse, publicModelID)
				if safe == nil || safe.Type == "" {
					continue
				}
				if safe.Response != nil {
					if usage := usageFromResponse(safe.Response.Usage); usage.InputTokens > 0 || usage.OutputTokens > 0 {
						mu.Lock()
						currentUsage = usage
						mu.Unlock()
					}
				}
				data, err := schemas.MarshalSorted(safe)
				if err != nil {
					mapped := &providerengine.Error{Status: 500, Code: "internal_error", Message: "Failed to serialize a provider stream event."}
					mu.Lock()
					streamErr = mapped
					mu.Unlock()
					_ = sendEvent(bctx, out, providerengine.StreamEvent{Name: "error", Data: errorEventData(mapped)})
					return
				}
				if err := sendEvent(bctx, out, providerengine.StreamEvent{Name: string(safe.Type), Data: data}); err != nil {
					mu.Lock()
					streamErr = err
					mu.Unlock()
					return
				}
			}
		}
	}()
	return &providerengine.Stream{
		Events: out,
		Usage: func() providerengine.Usage {
			mu.RLock()
			defer mu.RUnlock()
			return currentUsage
		},
		Err: func() error {
			mu.RLock()
			defer mu.RUnlock()
			return streamErr
		},
		Close: func() { cancel() },
	}, nil
}

func (e *Engine) contextFor(ctx context.Context, cred providerengine.Credential) (*schemas.BifrostContext, context.CancelFunc, error) {
	provider := providerType(cred.Provider)
	if provider == "" {
		return nil, nil, &providerengine.Error{Status: 400, Code: "unsupported_provider", Message: "The provider is not supported."}
	}
	if strings.TrimSpace(cred.APIKey) == "" {
		return nil, nil, &providerengine.Error{Status: 500, Code: "credential_missing", Message: "The provider credential is unavailable."}
	}
	bctx, cancel := schemas.NewBifrostContextWithTimeout(ctx, e.timeout)
	enabled := true
	bctx.SetValue(schemas.BifrostContextKeyDirectKey, schemas.Key{
		ID:      cred.ConnectionID,
		Name:    cred.ConnectionID,
		Value:   schemas.SecretVar{Val: cred.APIKey, SecretType: schemas.SecretTypePlainText},
		Models:  schemas.WhiteList{"*"},
		Weight:  1,
		Enabled: &enabled,
	})
	if cred.RequestID != "" {
		bctx.SetValue(schemas.BifrostContextKeyRequestID, cred.RequestID)
	}
	return bctx, cancel, nil
}

func parseRequest(cred providerengine.Credential, body json.RawMessage) (*schemas.BifrostResponsesRequest, error) {
	var parsed openai.OpenAIResponsesRequest
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, &providerengine.Error{Status: 400, Code: "invalid_request", Message: "The Responses request body is invalid."}
	}
	request := parsed.ToBifrostResponsesRequest(nil)
	if request == nil {
		return nil, &providerengine.Error{Status: 400, Code: "invalid_request", Message: "The Responses request body is invalid."}
	}
	request.Provider = providerType(cred.Provider)
	request.Model = cred.Model
	if request.Params == nil {
		request.Params = &schemas.ResponsesParameters{}
	}
	store := false
	request.Params.Store = &store
	return request, nil
}

func sanitizeResponse(response *schemas.BifrostResponsesResponse, publicModelID string) *schemas.BifrostResponsesResponse {
	safe := response.WithDefaults()
	safe.Model = publicModelID
	safe.ExtraFields = schemas.BifrostResponseExtraFields{}
	safe.ProviderExtraFields = nil
	safe.InputTransformations = nil
	safe.Diagnostics = nil
	safe.SafeguardResults = nil
	safe.Container = nil
	return safe
}

func sanitizeStreamResponse(response *schemas.BifrostResponsesStreamResponse, publicModelID string) *schemas.BifrostResponsesStreamResponse {
	if response == nil {
		return nil
	}
	safe := response.WithDefaults()
	if safe == nil {
		return nil
	}
	safe.ExtraFields = schemas.BifrostResponseExtraFields{}
	safe.SafeguardResults = nil
	if safe.Response != nil {
		safe.Response = sanitizeResponse(safe.Response, publicModelID)
	}
	return safe
}

func usageFromResponse(usage *schemas.ResponsesResponseUsage) providerengine.Usage {
	if usage == nil {
		return providerengine.Usage{Source: "missing"}
	}
	result := providerengine.Usage{
		InputTokens:  int64(usage.InputTokens),
		OutputTokens: int64(usage.OutputTokens),
		Source:       "provider",
	}
	if usage.InputTokensDetails != nil {
		result.CachedInputTokens = int64(usage.InputTokensDetails.CachedReadTokens)
	}
	return result
}

func sendEvent(ctx context.Context, out chan<- providerengine.StreamEvent, event providerengine.StreamEvent) error {
	select {
	case out <- event:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func errorEventData(err error) []byte {
	mapped := providerengine.As(err)
	if mapped == nil {
		mapped = &providerengine.Error{Status: 502, Code: "provider_unavailable", Message: "The provider stream failed."}
	}
	data, _ := json.Marshal(map[string]any{
		"type":    "error",
		"code":    mapped.Code,
		"message": mapped.Message,
	})
	return data
}

func providerBaseRoot(baseURL string) string {
	return strings.TrimSuffix(strings.TrimRight(baseURL, "/"), "/v1")
}

func providerType(provider string) schemas.ModelProvider {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "deepseek":
		return schemas.DeepSeek
	case "":
		return ""
	default:
		// Every custom provider is accepted through the OpenAI-compatible
		// adapter. The provider ID remains part of the public model namespace.
		return schemas.OpenAI
	}
}

func mapBifrostError(err *schemas.BifrostError) error {
	if err == nil {
		return &providerengine.Error{Status: 502, Code: "provider_unavailable", Message: "The provider request failed."}
	}
	status := 502
	if err.StatusCode != nil {
		status = *err.StatusCode
	}
	message := ""
	if err.Error != nil {
		message = strings.ToLower(err.Error.Message)
	}
	if (err.Error != nil && errors.Is(err.Error.Error, context.Canceled)) || strings.Contains(message, "cancelled") || strings.Contains(message, "canceled") {
		return &providerengine.Error{Status: 499, Code: "client_canceled", Message: "The request was canceled."}
	}
	if strings.Contains(message, "deadline") || strings.Contains(message, "timed out") || status == 408 || status == 504 {
		return &providerengine.Error{Status: 504, Code: "gateway_timeout", Message: "The provider request timed out."}
	}
	switch status {
	case 400, 422:
		upstreamCode := providerErrorCode(err)
		upstreamMessage := providerErrorMessage(err)
		code := normalizeProviderInvalidRequestCode(upstreamCode, upstreamMessage)
		if upstreamMessage == "" {
			upstreamMessage = "The provider rejected the request."
		}
		return &providerengine.Error{
			Status: 400, Code: code, Message: upstreamMessage, Param: providerErrorParam(err),
		}
	case 401, 403:
		return &providerengine.Error{Status: 424, Code: "provider_auth_failed", Message: "The provider rejected this API key."}
	case 404:
		return &providerengine.Error{Status: 404, Code: "model_not_found", Message: "The model is not available from the provider."}
	case 429:
		return &providerengine.Error{Status: 429, Code: "provider_rate_limited", Message: "The provider is rate limiting requests.", Retryable: true}
	default:
		if status >= 500 {
			return &providerengine.Error{Status: 502, Code: "provider_unavailable", Message: "The provider is temporarily unavailable.", Retryable: true}
		}
	}
	return &providerengine.Error{Status: 502, Code: "provider_unavailable", Message: "The provider request failed."}
}

var providerCredentialPattern = regexp.MustCompile(`(?i)(bearer\s+[a-z0-9._~+/=-]+|sk[-_][a-z0-9_-]{8,})`)

func providerErrorCode(err *schemas.BifrostError) string {
	if err == nil {
		return ""
	}
	if err.Error != nil {
		if err.Error.Code != nil {
			if code := safeProviderText(*err.Error.Code, 128); code != "" {
				return code
			}
		}
		if err.Error.Type != nil {
			if code := safeProviderText(*err.Error.Type, 128); code != "" {
				return code
			}
		}
	}
	if err.Type != nil {
		return safeProviderText(*err.Type, 128)
	}
	return ""
}

func providerErrorMessage(err *schemas.BifrostError) string {
	if err == nil || err.Error == nil {
		return ""
	}
	return safeProviderText(err.Error.Message, 2000)
}

func providerErrorParam(err *schemas.BifrostError) string {
	if err == nil || err.Error == nil || err.Error.Param == nil {
		return ""
	}
	switch value := err.Error.Param.(type) {
	case string:
		return safeProviderText(value, 256)
	case json.Number:
		return value.String()
	default:
		return ""
	}
}

func normalizeProviderInvalidRequestCode(code, message string) string {
	lowerMessage := strings.ToLower(message)
	for _, marker := range []string{
		"context length", "context window", "too many tokens", "prompt is too long",
		"input is too long", "maximum context", "max context", "token limit",
	} {
		if strings.Contains(lowerMessage, marker) {
			return "context_length_exceeded"
		}
	}
	if code != "" && !strings.EqualFold(code, "invalid_request_error") {
		return code
	}
	return "invalid_request"
}

func safeProviderText(value string, limit int) string {
	value = strings.TrimSpace(providerCredentialPattern.ReplaceAllString(value, "[redacted credential]"))
	if value == "" || limit <= 0 {
		return ""
	}
	if utf8.RuneCountInString(value) <= limit {
		return value
	}
	runes := []rune(value)
	return string(runes[:limit]) + "..."
}

type directAccount struct {
	configs map[schemas.ModelProvider]*schemas.ProviderConfig
}

func (a *directAccount) GetConfiguredProviders() ([]schemas.ModelProvider, error) {
	providers := make([]schemas.ModelProvider, 0, len(a.configs))
	for provider := range a.configs {
		providers = append(providers, provider)
	}
	return providers, nil
}

func (a *directAccount) GetKeysForProvider(context.Context, schemas.ModelProvider) ([]schemas.Key, error) {
	return nil, errors.New("direct request keys are required")
}

func (a *directAccount) GetConfigForProvider(provider schemas.ModelProvider) (*schemas.ProviderConfig, error) {
	config, ok := a.configs[provider]
	if !ok {
		return nil, fmt.Errorf("provider %s is not configured", provider)
	}
	return config, nil
}

type noopLogger struct{}

func (noopLogger) Debug(string, ...any)                   {}
func (noopLogger) Info(string, ...any)                    {}
func (noopLogger) Warn(string, ...any)                    {}
func (noopLogger) Error(string, ...any)                   {}
func (noopLogger) Fatal(msg string, _ ...any)             { panic(msg) }
func (noopLogger) SetLevel(schemas.LogLevel)              {}
func (noopLogger) SetOutputType(schemas.LoggerOutputType) {}
func (noopLogger) LogHTTPRequest(schemas.LogLevel, string) schemas.LogEventBuilder {
	return schemas.NoopLogEvent
}

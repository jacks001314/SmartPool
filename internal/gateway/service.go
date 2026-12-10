package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/syntropy/model-gateway/internal/accesskeys"
	"github.com/syntropy/model-gateway/internal/apperr"
	"github.com/syntropy/model-gateway/internal/chatgpt"
	"github.com/syntropy/model-gateway/internal/credentials"
	"github.com/syntropy/model-gateway/internal/ids"
	"github.com/syntropy/model-gateway/internal/modelcatalog"
	"github.com/syntropy/model-gateway/internal/providerengine"
	"github.com/syntropy/model-gateway/internal/quota"
	"github.com/syntropy/model-gateway/internal/store"
)

type Service struct {
	store               store.Store
	engine              providerengine.Engine
	limiter             quota.Limiter
	credentials         *credentials.Service
	chatgptEngine       providerengine.Engine
	chatgptOAuth        chatgpt.OAuthConfig
	chatgptRefreshAhead time.Duration
	hmacSecret          []byte
	now                 func() time.Time
}

type Option func(*Service)

func WithChatGPTEngine(engine providerengine.Engine) Option {
	return func(service *Service) {
		if engine != nil {
			service.chatgptEngine = engine
		}
	}
}

func WithChatGPTOAuth(config chatgpt.OAuthConfig) Option {
	return func(service *Service) {
		service.chatgptOAuth = config
	}
}

func WithChatGPTRefreshAhead(duration time.Duration) Option {
	return func(service *Service) {
		if duration >= 0 {
			service.chatgptRefreshAhead = duration
		}
	}
}

type Principal struct {
	AccessKey store.AccessKey
	TenantID  string
	UserID    string
	UserEmail string
	KeyName   string
}

type ResponseResult struct {
	RequestID string
	Body      json.RawMessage
	Usage     providerengine.Usage
	Model     store.ModelRoute
}

type StreamResult struct {
	RequestID string
	Events    <-chan providerengine.StreamEvent
	Close     func(error, int64)
}

type upstreamCandidate struct {
	connection store.ProviderConnection
	apiKey     string
}

const maxConnectionAttempts = 3

func New(st store.Store, engine providerengine.Engine, limiter quota.Limiter, creds *credentials.Service, hmacSecret []byte, options ...Option) *Service {
	service := &Service{
		store: st, engine: engine, limiter: limiter, credentials: creds,
		hmacSecret:    append([]byte(nil), hmacSecret...),
		chatgptEngine: chatgpt.NewEngine(chatgpt.DefaultBaseURL, 10*time.Minute),
		chatgptOAuth:  chatgpt.DefaultOAuthConfig(), chatgptRefreshAhead: 5 * time.Minute,
		now: func() time.Time { return time.Now().UTC() },
	}
	for _, option := range options {
		option(service)
	}
	return service
}

func (s *Service) Authenticate(ctx context.Context, authorization string) (*Principal, error) {
	bearer := strings.TrimSpace(strings.TrimPrefix(authorization, "Bearer "))
	if bearer == "" || !strings.HasPrefix(authorization, "Bearer ") {
		return nil, apperr.New(401, "invalid_api_key", "A valid Syntropy access key is required.")
	}
	hash, err := accesskeys.Hash(s.hmacSecret, bearer)
	if err != nil {
		return nil, apperr.New(401, "invalid_api_key", "The access key is invalid or revoked.")
	}
	auth, err := s.store.FindAccessKeyByHash(ctx, hash)
	if err != nil {
		if errors.Is(err, store.ErrRevoked) {
			return nil, apperr.New(401, "access_key_revoked", "This access key has been revoked.")
		}
		if errors.Is(err, store.ErrNotFound) {
			return nil, apperr.New(401, "invalid_api_key", "The access key is invalid or revoked.")
		}
		return nil, apperr.ErrInternal
	}
	now := s.now()
	if auth.Key.ExpiresAt != nil && !auth.Key.ExpiresAt.After(now) {
		return nil, apperr.New(401, "access_key_expired", "This access key has expired.")
	}
	if auth.UserStatus == store.UserSuspended || auth.UserStatus == store.UserDeleted {
		return nil, apperr.New(403, "user_suspended", "This account is suspended.")
	}
	if auth.UserStatus != store.UserActive {
		return nil, apperr.New(403, "user_inactive", "This account is not active.")
	}
	if auth.TenantStatus != store.TenantActive {
		return nil, apperr.New(403, "tenant_suspended", "This workspace is suspended.")
	}
	if auth.Key.CredentialSource == "" {
		auth.Key.CredentialSource = store.CredentialSourceOwned
	}
	if auth.Key.CredentialSource == store.CredentialSourceOwned && !auth.ExternalAccessKeysEnabled {
		return nil, apperr.New(403, "external_access_keys_disabled", "External access keys are not enabled for this account. Connect through the Syntropy app instead.")
	}
	_ = s.store.TouchAccessKey(ctx, auth.Key.ID, now)
	auth.Key.KeyHash = nil
	return &Principal{AccessKey: auth.Key, TenantID: auth.Key.TenantID, UserID: auth.Key.UserID, UserEmail: auth.UserEmail, KeyName: auth.Key.Name}, nil
}

func (s *Service) ListModels(ctx context.Context, principal *Principal) ([]store.ModelRoute, error) {
	routes, err := modelcatalog.AvailableRoutes(ctx, s.store, principal.TenantID, principal.AccessKey.CredentialSource)
	if err != nil {
		return nil, apperr.ErrInternal
	}
	result := make([]store.ModelRoute, 0, len(routes))
	for _, route := range routes {
		if modelAllowed(principal.AccessKey.AllowedModels, route) {
			result = append(result, route)
		}
	}
	return result, nil
}

// RecordSyntropyFeedback persists one normalized runtime event emitted by a
// Syntropy Master. The authenticated access key supplies the owning tenant and
// user so callers cannot forge another account's identity.
func (s *Service) RecordSyntropyFeedback(ctx context.Context, principal *Principal, feedback store.SyntropyFeedback) (bool, error) {
	if principal == nil {
		return false, apperr.ErrInternal
	}
	feedback.TenantID = principal.TenantID
	feedback.UserID = principal.UserID
	feedback.AccessKeyID = principal.AccessKey.ID
	feedback.AccessKeyName = principal.KeyName
	feedback.ReceivedAt = s.now()
	stored, err := s.store.CreateSyntropyFeedback(ctx, &feedback)
	if err != nil {
		return false, fmt.Errorf("create Syntropy feedback: %w", err)
	}
	return stored, nil
}

func (s *Service) Responses(ctx context.Context, principal *Principal, body json.RawMessage) (*ResponseResult, error) {
	requestID := ids.New("req_")
	parsed, route, candidates, err := s.authorize(ctx, principal, body)
	if err != nil {
		return nil, err
	}
	event := s.newEvent(principal, route, &candidates[0].connection, requestID)
	if err := s.store.CreateRequestEvent(ctx, event); err != nil {
		return nil, apperr.ErrInternal
	}
	reserve := reserveCost(route, parsed)
	lease, err := s.limiter.Acquire(ctx, quota.RequestLimit{
		TenantID: principal.TenantID, AccessKeyID: principal.AccessKey.ID, RequestID: requestID,
		Month: quota.MonthKey(s.now()), RPMLimit: valueInt(principal.AccessKey.RPMLimit),
		ConcurrencyLimit: valueInt(principal.AccessKey.ConcurrencyLimit),
		MonthlyBudget:    principal.AccessKey.MonthlyBudgetMicros, ReserveMicros: reserve,
	})
	if err != nil {
		mapped := limitError(err)
		status := 503
		if value := apperr.As(mapped); value != nil {
			status = value.Status
		}
		s.finishEvent(event, status, errorCode(err), providerengine.Usage{}, 0, event.StartedAt, time.Now().UTC())
		return nil, mapped
	}

	started := time.Now()
	var result *providerengine.Result
	var lastErr error
	for index, candidate := range candidates {
		event.ConnectionID = candidate.connection.ID
		result, lastErr = s.responsesForCandidate(ctx, principal.TenantID, route, candidate, body, requestID)
		if lastErr == nil {
			break
		}
		if !shouldRetryWithNextConnection(ctx, lastErr, index+1, len(candidates)) {
			break
		}
	}
	completed := time.Now().UTC()
	if lastErr != nil {
		mapped := mapEngineError(lastErr)
		s.finishEvent(event, mapped.Status, errorCode(lastErr), providerengine.Usage{}, 0, started, completed)
		s.release(lease, 0)
		return nil, mapped
	}
	if result == nil {
		s.finishEvent(event, 500, "internal_error", providerengine.Usage{}, 0, started, completed)
		s.release(lease, 0)
		return nil, apperr.ErrInternal
	}
	usage := result.Usage
	if usage.InputTokens == 0 && usage.OutputTokens == 0 {
		usage.InputTokens = estimateTokens(body)
		usage.Source = "estimated"
	}
	cost := calculateCost(route, usage)
	s.finishEvent(event, 200, "", usage, cost, started, completed)
	s.release(lease, cost)
	return &ResponseResult{RequestID: requestID, Body: result.Body, Usage: usage, Model: *route}, nil
}

func (s *Service) ResponsesStream(ctx context.Context, principal *Principal, body json.RawMessage) (*StreamResult, error) {
	requestID := ids.New("req_")
	parsed, route, candidates, err := s.authorize(ctx, principal, body)
	if err != nil {
		return nil, err
	}
	event := s.newEvent(principal, route, &candidates[0].connection, requestID)
	if err := s.store.CreateRequestEvent(ctx, event); err != nil {
		return nil, apperr.ErrInternal
	}
	reserve := reserveCost(route, parsed)
	lease, err := s.limiter.Acquire(ctx, quota.RequestLimit{
		TenantID: principal.TenantID, AccessKeyID: principal.AccessKey.ID, RequestID: requestID,
		Month: quota.MonthKey(s.now()), RPMLimit: valueInt(principal.AccessKey.RPMLimit),
		ConcurrencyLimit: valueInt(principal.AccessKey.ConcurrencyLimit),
		MonthlyBudget:    principal.AccessKey.MonthlyBudgetMicros, ReserveMicros: reserve,
	})
	if err != nil {
		mapped := limitError(err)
		status := 503
		if value := apperr.As(mapped); value != nil {
			status = value.Status
		}
		s.finishEvent(event, status, errorCode(err), providerengine.Usage{}, 0, event.StartedAt, time.Now().UTC())
		return nil, mapped
	}

	started := time.Now()
	var stream *providerengine.Stream
	var lastErr error
	for index, candidate := range candidates {
		event.ConnectionID = candidate.connection.ID
		stream, lastErr = s.streamForCandidate(ctx, principal.TenantID, route, candidate, body, requestID)
		if lastErr == nil {
			break
		}
		if !shouldRetryWithNextConnection(ctx, lastErr, index+1, len(candidates)) {
			break
		}
	}
	if lastErr != nil {
		mapped := mapEngineError(lastErr)
		s.finishEvent(event, mapped.Status, errorCode(lastErr), providerengine.Usage{}, 0, started, completedNow(started))
		s.release(lease, 0)
		return nil, mapped
	}
	if stream == nil {
		s.finishEvent(event, 500, "internal_error", providerengine.Usage{}, 0, started, completedNow(started))
		s.release(lease, 0)
		return nil, apperr.ErrInternal
	}
	var once sync.Once
	closeStream := func(finalErr error, outputBytes int64) {
		once.Do(func() {
			engineErr := stream.Err()
			stream.Close()
			if finalErr == nil && engineErr != nil {
				finalErr = engineErr
			}
			completed := completedNow(started)
			usage := stream.Usage()
			statusCode := 200
			class := ""
			if finalErr != nil {
				if errors.Is(finalErr, context.Canceled) || errors.Is(finalErr, errClientClosed) {
					statusCode = 499
					class = "client_canceled"
				} else {
					mapped := mapEngineError(finalErr)
					statusCode = mapped.Status
					class = errorCode(finalErr)
				}
			}
			if usage.InputTokens == 0 && usage.OutputTokens == 0 {
				usage.InputTokens = estimateTokens(body)
				usage.OutputTokens = estimateOutputTokens(outputBytes)
				usage.Source = "estimated"
			}
			chargeUsage := (statusCode >= 200 && statusCode < 300) || outputBytes > 0 ||
				errors.Is(finalErr, context.Canceled) || errors.Is(finalErr, errClientClosed)
			cost := int64(0)
			if chargeUsage {
				cost = calculateCost(route, usage)
			}
			s.finishEvent(event, statusCode, class, usage, cost, started, completed)
			s.release(lease, cost)
		})
	}
	return &StreamResult{RequestID: requestID, Events: stream.Events, Close: closeStream}, nil
}

func (s *Service) authorize(ctx context.Context, principal *Principal, body json.RawMessage) (*incomingRequest, *store.ModelRoute, []upstreamCandidate, error) {
	parsed, err := parseIncoming(body)
	if err != nil {
		return nil, nil, nil, err
	}
	route, err := s.resolveModel(ctx, principal, parsed.Model)
	if err != nil {
		return nil, nil, nil, err
	}
	tenantID := principal.TenantID
	if principal.AccessKey.CredentialSource == store.CredentialSourcePlatform {
		tenantID = ""
	}
	connections, err := s.store.ListActiveConnectionsForModel(ctx, tenantID, route.Provider, route.UpstreamModelID)
	if err != nil {
		return nil, nil, nil, apperr.ErrInternal
	}
	if len(connections) == 0 {
		return nil, nil, nil, apperr.New(409, "connection_required", "Connect a provider for this model before sending requests.")
	}
	ranked := rankPooledConnections(connections)
	candidates := make([]upstreamCandidate, 0, min(len(ranked), maxConnectionAttempts))
	var credentialErr error
	for _, connection := range ranked {
		key, decryptErr := s.credentials.Decrypt(connection)
		if decryptErr != nil {
			continue
		}
		key, refreshErr := s.refreshChatGPTConnection(ctx, connection, key)
		if refreshErr != nil {
			if credentialErr == nil {
				credentialErr = refreshErr
			}
			continue
		}
		candidates = append(candidates, upstreamCandidate{connection: connection, apiKey: key})
		if len(candidates) >= maxConnectionAttempts {
			break
		}
	}
	if len(candidates) == 0 {
		if credentialErr != nil {
			return nil, nil, nil, mapEngineError(credentialErr)
		}
		return nil, nil, nil, apperr.New(409, "connection_disabled", "The provider credential is unavailable.")
	}
	return parsed, route, candidates, nil
}

func providerCredential(tenantID string, route *store.ModelRoute, candidate upstreamCandidate, requestID string) providerengine.Credential {
	return providerengine.Credential{
		TenantID: tenantID, ConnectionID: candidate.connection.ID, Provider: candidate.connection.Provider, AuthKind: candidate.connection.AuthKind,
		BaseURL: candidate.connection.BaseURL, Model: route.UpstreamModelID, APIKey: candidate.apiKey, RequestID: requestID,
	}
}

func shouldRetryWithNextConnection(ctx context.Context, err error, attemptsMade, candidateCount int) bool {
	if err == nil || attemptsMade >= candidateCount || ctx.Err() != nil {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, errClientClosed) {
		return false
	}
	mapped := providerengine.As(err)
	if mapped == nil {
		return false
	}
	if mapped.Code == "chatgpt_reauth_required" {
		return true
	}
	return mapped.Retryable || mapped.Status == 404 || mapped.Status == 408 || mapped.Status == 424 || mapped.Status >= 500
}

func (s *Service) resolveModel(ctx context.Context, principal *Principal, rawModel string) (*store.ModelRoute, error) {
	modelID := strings.TrimSpace(rawModel)
	if modelID == "" {
		return nil, apperr.WithParam(400, "invalid_request", "The model field is required.", "model")
	}
	routes, err := modelcatalog.AvailableRoutes(ctx, s.store, principal.TenantID, principal.AccessKey.CredentialSource)
	if err != nil {
		return nil, apperr.ErrInternal
	}
	var route *store.ModelRoute
	if strings.Contains(modelID, "/") {
		for index := range routes {
			if routes[index].PublicModelID == modelID {
				candidate := routes[index]
				route = &candidate
				break
			}
		}
		if route == nil {
			return nil, apperr.New(404, "model_not_found", "The requested model was not found.")
		}
	} else {
		matches := make([]store.ModelRoute, 0, 1)
		for _, candidate := range routes {
			if candidate.UpstreamModelID == modelID || strings.HasSuffix(candidate.PublicModelID, "/"+modelID) {
				matches = append(matches, candidate)
			}
		}
		if len(matches) == 0 {
			return nil, apperr.New(404, "model_not_found", "The requested model was not found.")
		}
		if len(matches) > 1 {
			return nil, apperr.New(400, "model_ambiguous", "Use the provider-qualified model ID returned by /v1/models.")
		}
		route = &matches[0]
	}
	if !route.Enabled {
		return nil, apperr.New(404, "model_not_found", "The requested model is not enabled.")
	}
	if !modelAllowed(principal.AccessKey.AllowedModels, *route) {
		return nil, apperr.WithParam(403, "model_not_allowed", "This access key cannot use the requested model.", "model")
	}
	return route, nil
}

func parseIncoming(body json.RawMessage) (*incomingRequest, error) {
	var parsed incomingRequest
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, apperr.New(400, "invalid_request", "The request body is not valid JSON.")
	}
	if strings.TrimSpace(parsed.Model) == "" {
		return nil, apperr.WithParam(400, "invalid_request", "The model field is required.", "model")
	}
	if len(parsed.Input) == 0 {
		return nil, apperr.WithParam(400, "invalid_request", "The input field is required.", "input")
	}
	return &parsed, nil
}

type incomingRequest struct {
	Model           string          `json:"model"`
	Input           json.RawMessage `json:"input"`
	Instructions    string          `json:"instructions"`
	Stream          bool            `json:"stream"`
	MaxOutputTokens *int            `json:"max_output_tokens"`
}

func modelAllowed(allowed []string, route store.ModelRoute) bool {
	if len(allowed) == 0 {
		return true
	}
	for _, model := range allowed {
		if model == route.PublicModelID || model == route.UpstreamModelID {
			return true
		}
	}
	return false
}

func selectPooledConnection(connections []store.ProviderConnection) *store.ProviderConnection {
	ranked := rankPooledConnections(connections)
	if len(ranked) == 0 {
		return nil
	}
	selected := ranked[0]
	return &selected
}

func rankPooledConnections(connections []store.ProviderConnection) []store.ProviderConnection {
	byPriority := make(map[int][]store.ProviderConnection)
	priorities := make([]int, 0)
	for _, connection := range connections {
		if _, exists := byPriority[connection.RoutingPriority]; !exists {
			priorities = append(priorities, connection.RoutingPriority)
		}
		byPriority[connection.RoutingPriority] = append(byPriority[connection.RoutingPriority], connection)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(priorities)))

	ranked := make([]store.ProviderConnection, 0, len(connections))
	for _, priority := range priorities {
		group := byPriority[priority]
		for len(group) > 0 {
			totalWeight := 0
			for _, connection := range group {
				totalWeight += connectionWeight(connection)
			}
			remaining := rand.Intn(totalWeight)
			selected := 0
			for index, connection := range group {
				weight := connectionWeight(connection)
				if remaining < weight {
					selected = index
					break
				}
				remaining -= weight
			}
			ranked = append(ranked, group[selected])
			group = append(group[:selected], group[selected+1:]...)
		}
	}
	return ranked
}

func connectionWeight(connection store.ProviderConnection) int {
	if connection.RoutingWeight < 1 {
		return 1
	}
	return connection.RoutingWeight
}
func (s *Service) newEvent(principal *Principal, route *store.ModelRoute, connection *store.ProviderConnection, requestID string) *store.RequestEvent {
	return &store.RequestEvent{
		RequestID: requestID, TenantID: principal.TenantID, UserID: principal.UserID,
		AccessKeyID: principal.AccessKey.ID, AccessKeyName: principal.AccessKey.Name,
		ConnectionID: connection.ID, Provider: route.Provider, PublicModelID: route.PublicModelID,
		UpstreamModelID: route.UpstreamModelID, StartedAt: s.now(), StatusCode: 0,
	}
}

func (s *Service) finishEvent(event *store.RequestEvent, status int, errorClass string, usage providerengine.Usage, cost int64, started, completed time.Time) {
	event.StatusCode = status
	event.ErrorClass = errorClass
	event.UsageSource = usage.Source
	event.InputTokens = usage.InputTokens
	event.CachedInputTokens = usage.CachedInputTokens
	event.OutputTokens = usage.OutputTokens
	event.CostMicros = cost
	event.CompletedAt = &completed
	duration := int(completed.Sub(started).Milliseconds())
	if duration < 0 {
		duration = 0
	}
	event.DurationMS = &duration
	if event.StartedAt.IsZero() {
		event.StartedAt = started
	}
	if event.AccessKeyID == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = s.store.FinishRequestEvent(ctx, event)
}

func (s *Service) release(lease *quota.Lease, actualMicros int64) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = s.limiter.Release(ctx, lease, actualMicros)
}

func reserveCost(route *store.ModelRoute, request *incomingRequest) int64 {
	inputTokens := estimateTokens(request.Input)
	maxOutput := 1024
	if request.MaxOutputTokens != nil && *request.MaxOutputTokens > 0 {
		maxOutput = *request.MaxOutputTokens
	}
	if maxOutput > 32768 {
		maxOutput = 32768
	}
	return micros(inputTokens, route.InputPerMillionMicros) + micros(int64(maxOutput), route.OutputPerMillionMicros)
}

func calculateCost(route *store.ModelRoute, usage providerengine.Usage) int64 {
	cached := usage.CachedInputTokens
	if cached < 0 {
		cached = 0
	}
	if cached > usage.InputTokens {
		cached = usage.InputTokens
	}
	uncached := usage.InputTokens - cached
	return micros(uncached, route.InputPerMillionMicros) +
		micros(cached, route.CachedInputMicros) +
		micros(usage.OutputTokens, route.OutputPerMillionMicros)
}

func micros(tokens, pricePerMillion int64) int64 {
	if tokens <= 0 || pricePerMillion <= 0 {
		return 0
	}
	return (tokens*pricePerMillion + 500000) / 1000000
}

func estimateTokens(raw []byte) int64 {
	count := utf8.RuneCount(raw)
	if count < 4 {
		return 1
	}
	tokens := int64(count / 4)
	if tokens < 1 {
		tokens = 1
	}
	if tokens > 1000000 {
		tokens = 1000000
	}
	return tokens
}

func estimateOutputTokens(bytes int64) int64 {
	if bytes <= 0 {
		return 0
	}
	return bytes / 4
}

func valueInt(value *int) int {
	if value == nil {
		return 0
	}
	return *value
}

func limitError(err error) error {
	switch {
	case errors.Is(err, quota.ErrRateLimited):
		return apperr.New(429, "rate_limit_exceeded", "The access key RPM limit was exceeded.")
	case errors.Is(err, quota.ErrConcurrency):
		return apperr.New(429, "concurrency_limit_exceeded", "The access key concurrency limit was exceeded.")
	case errors.Is(err, quota.ErrBudgetExceeded):
		return apperr.New(402, "budget_exhausted", "The access key monthly budget is exhausted.")
	default:
		return apperr.ErrTemporarilyUnavailable
	}
}

func mapEngineError(err error) *apperr.Error {
	if mapped := providerengine.As(err); mapped != nil {
		if mapped.Status == 499 {
			return apperr.New(499, "client_canceled", "The request was canceled.")
		}
		return apperr.WithParam(mapped.Status, mapped.Code, mapped.Message, mapped.Param)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return apperr.New(504, "gateway_timeout", "The provider request timed out.")
	}
	return apperr.ErrInternal
}

func errorCode(err error) string {
	if mapped := providerengine.As(err); mapped != nil {
		return mapped.Code
	}
	if mapped := apperr.As(err); mapped != nil {
		return mapped.Code
	}
	return "internal_error"
}

func completedNow(started time.Time) time.Time {
	now := time.Now().UTC()
	if now.Before(started) {
		return started
	}
	return now
}

var errClientClosed = errors.New("client closed the stream")

func ClientClosedError() error { return errClientClosed }

func (s *Service) CheckReady(ctx context.Context) error {
	if err := s.store.Ping(ctx); err != nil {
		return fmt.Errorf("database: %w", err)
	}
	if err := s.CheckProviderReady(ctx); err != nil {
		return fmt.Errorf("provider engine: %w", err)
	}
	return nil
}

func (s *Service) CheckProviderReady(ctx context.Context) error {
	if checker, ok := s.engine.(providerengine.HealthChecker); ok {
		return checker.CheckReady(ctx)
	}
	return nil
}

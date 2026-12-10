package consoleapi

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/syntropy/model-gateway/internal/chatgpt"
	"github.com/syntropy/model-gateway/internal/store"
)

type connectionDTO struct {
	ID               string    `json:"id"`
	Provider         string    `json:"provider"`
	AuthKind         string    `json:"authKind"`
	Name             string    `json:"name"`
	MaskedKey        string    `json:"maskedKey"`
	Status           string    `json:"status"`
	RoutingPriority  int       `json:"routingPriority"`
	RoutingWeight    int       `json:"routingWeight"`
	EnabledModels    []string  `json:"enabledModels"`
	DiscoveredModels []string  `json:"discoveredModels"`
	LastVerified     string    `json:"lastVerified"`
	LastRequested    string    `json:"lastRequested"`
	BaseURL          string    `json:"baseUrl"`
	RequestCount24h  int       `json:"requestCount24h"`
	ErrorCount24h    int       `json:"errorCount24h"`
	LatencyP95       int       `json:"latencyP95"`
	SecretPrefix     string    `json:"secretPrefix"`
	SecretLast4      string    `json:"secretLast4"`
	LastErrorClass   string    `json:"lastErrorClass,omitempty"`
	Enabled          bool      `json:"enabled"`
	CreatedAt        time.Time `json:"createdAt"`
}

type accessKeyDTO struct {
	ID                  string    `json:"id"`
	Name                string    `json:"name"`
	Prefix              string    `json:"prefix"`
	Models              []string  `json:"models"`
	Budget              *float64  `json:"budget"`
	Used                float64   `json:"used"`
	RPM                 int       `json:"rpm"`
	Concurrency         int       `json:"concurrency"`
	LastUsed            string    `json:"lastUsed"`
	ExpiresAt           *string   `json:"expiresAt"`
	Status              string    `json:"status"`
	RequestsThisMonth   int64     `json:"requestsThisMonth"`
	AllowedModels       []string  `json:"allowedModels"`
	MonthlyBudgetMicros *int64    `json:"monthlyBudgetMicros"`
	RPMLimit            *int      `json:"rpmLimit"`
	ConcurrencyLimit    *int      `json:"concurrencyLimit"`
	SecretLast4         string    `json:"secretLast4"`
	CreatedAt           time.Time `json:"createdAt"`
}

type requestDTO struct {
	ID           string  `json:"id"`
	ShortID      string  `json:"shortId"`
	CreatedAt    string  `json:"createdAt"`
	Model        string  `json:"model"`
	Provider     string  `json:"provider"`
	AccessKey    string  `json:"accessKey"`
	HTTPStatus   int     `json:"httpStatus"`
	Status       string  `json:"status"`
	InputTokens  int64   `json:"inputTokens"`
	OutputTokens int64   `json:"outputTokens"`
	Cost         float64 `json:"cost"`
	TTFT         int     `json:"ttft"`
	Latency      int     `json:"latency"`
	ErrorCode    string  `json:"errorCode,omitempty"`
	ErrorMessage string  `json:"errorMessage,omitempty"`
}

type modelDTO struct {
	ID                     string   `json:"id"`
	Label                  string   `json:"label"`
	Provider               string   `json:"provider"`
	Context                string   `json:"context"`
	ContextWindow          int      `json:"contextWindow"`
	Abilities              []string `json:"abilities"`
	Enabled                bool     `json:"enabled"`
	UpstreamID             string   `json:"upstreamId"`
	InputPriceMicros       int64    `json:"inputPriceMicros"`
	OutputPriceMicros      int64    `json:"outputPriceMicros"`
	CachedInputPriceMicros int64    `json:"cachedInputPriceMicros"`
	PricingConfigured      bool     `json:"pricingConfigured"`
	Sources                []string `json:"sources,omitempty"`
}

type userDTO struct {
	ID                        string                  `json:"id"`
	Email                     string                  `json:"email"`
	DisplayName               string                  `json:"displayName"`
	Status                    string                  `json:"status"`
	IsPlatformAdmin           bool                    `json:"isPlatformAdmin"`
	ExternalAccessKeysEnabled bool                    `json:"externalAccessKeysEnabled"`
	EmailVerifiedAt           *time.Time              `json:"emailVerifiedAt,omitempty"`
	LastLoginAt               *time.Time              `json:"lastLoginAt,omitempty"`
	CreatedAt                 time.Time               `json:"createdAt"`
	Usage                     *store.UserUsageSummary `json:"usage,omitempty"`
}

type serviceHealthDTO struct {
	Name      string `json:"name"`
	Status    string `json:"status"`
	LatencyMS int64  `json:"latency_ms"`
}

type upstreamHealthDTO struct {
	ID              string     `json:"id"`
	Provider        string     `json:"provider"`
	Name            string     `json:"name"`
	Status          string     `json:"status"`
	Enabled         bool       `json:"enabled"`
	RoutingPriority int        `json:"routing_priority"`
	RoutingWeight   int        `json:"routing_weight"`
	ModelCount      int        `json:"model_count"`
	LastVerifiedAt  *time.Time `json:"last_verified_at,omitempty"`
	LastErrorClass  string     `json:"last_error_class,omitempty"`
}

type sessionDTO struct {
	User      userDTO   `json:"user"`
	Tenant    tenantDTO `json:"tenant"`
	CSRFToken string    `json:"csrf_token"`
}

type tenantDTO struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Status string `json:"status"`
}

func connectionView(connection store.ProviderConnection, routes []store.ModelRoute, discoveredByConnection map[string][]string, metrics *store.ConnectionMetrics, now time.Time) connectionDTO {
	discovered := append([]string(nil), discoveredByConnection[connection.ID]...)
	routesByUpstream := make(map[string][]store.ModelRoute)
	for _, route := range routes {
		if route.Provider == connection.Provider && route.Enabled {
			routesByUpstream[route.UpstreamModelID] = append(routesByUpstream[route.UpstreamModelID], route)
		}
	}
	models := make([]string, 0, len(routes)+len(discovered))
	seenModels := make(map[string]struct{})
	appendModel := func(publicModelID string) {
		if _, exists := seenModels[publicModelID]; exists {
			return
		}
		seenModels[publicModelID] = struct{}{}
		models = append(models, publicModelID)
	}
	if len(discovered) == 0 {
		for _, upstreamRoutes := range routesByUpstream {
			for _, route := range upstreamRoutes {
				appendModel(route.PublicModelID)
			}
		}
	} else {
		for _, upstreamModelID := range discovered {
			upstreamRoutes := routesByUpstream[upstreamModelID]
			for _, route := range upstreamRoutes {
				appendModel(route.PublicModelID)
			}
			if len(upstreamRoutes) == 0 {
				appendModel(connection.Provider + "/" + upstreamModelID)
			}
		}
	}
	sort.Strings(models)
	view := connectionDTO{
		ID: connection.ID, Provider: connection.Provider, AuthKind: connection.AuthKind, Name: connection.Label,
		MaskedKey: connection.SecretPrefix + "••••••••" + connection.SecretLast4,
		Status:    connectionStatus(connection, now), RoutingPriority: connection.RoutingPriority,
		RoutingWeight: connection.RoutingWeight, EnabledModels: models, DiscoveredModels: discovered,
		LastVerified: humanTime(connection.LastVerifiedAt, now), LastRequested: "尚无请求",
		BaseURL:      connection.BaseURL,
		SecretPrefix: connection.SecretPrefix, SecretLast4: connection.SecretLast4,
		LastErrorClass: connection.LastErrorClass, Enabled: connection.Enabled, CreatedAt: connection.CreatedAt,
	}
	if connection.AuthKind == chatgpt.AuthKind {
		view.MaskedKey = strings.TrimSpace(connection.SecretPrefix)
		if suffix := strings.TrimSpace(connection.SecretLast4); suffix != "" {
			view.MaskedKey += " · ••••" + suffix
		}
	}
	if metrics != nil {
		view.RequestCount24h = int(metrics.Requests)
		view.ErrorCount24h = int(metrics.Errors)
		view.LatencyP95 = int(metrics.LatencyP95)
		view.LastRequested = humanTime(metrics.LastRequestedAt, now)
	}
	return view
}

func connectionStatus(connection store.ProviderConnection, now time.Time) string {
	if !connection.Enabled || connection.Status == store.ConnectionDisabled || connection.Status == "deleted" {
		return "disabled"
	}
	switch connection.Status {
	case store.ConnectionActive:
		return "healthy"
	case store.ConnectionVerifying:
		return "validating"
	case store.ConnectionNeedsAttention:
		return "action-needed"
	default:
		return "disabled"
	}
}

func keyView(key store.AccessKey, now time.Time) accessKeyDTO {
	models := append([]string(nil), key.AllowedModels...)
	if len(models) == 0 {
		models = []string{"全部可用模型"}
	}
	var budget *float64
	if key.MonthlyBudgetMicros != nil {
		value := float64(*key.MonthlyBudgetMicros) / 1_000_000
		budget = &value
	}
	var expires *string
	if key.ExpiresAt != nil {
		value := key.ExpiresAt.UTC().Format("2006-01-02 15:04")
		expires = &value
	}
	return accessKeyDTO{
		ID: key.ID, Name: key.Name, Prefix: key.KeyPrefix, Models: models, Budget: budget,
		Used: float64(key.UsedMicros) / 1_000_000, RPM: valueOrZero(key.RPMLimit),
		Concurrency: valueOrZero(key.ConcurrencyLimit), LastUsed: humanTime(key.LastUsedAt, now),
		ExpiresAt: expires, Status: accessKeyStatus(key, now), RequestsThisMonth: key.RequestsThisMonth,
		AllowedModels: append([]string(nil), key.AllowedModels...), MonthlyBudgetMicros: key.MonthlyBudgetMicros,
		RPMLimit: key.RPMLimit, ConcurrencyLimit: key.ConcurrencyLimit, SecretLast4: key.SecretLast4,
		CreatedAt: key.CreatedAt,
	}
}

func accessKeyStatus(key store.AccessKey, now time.Time) string {
	if key.RevokedAt != nil {
		return "revoked"
	}
	if key.ExpiresAt != nil {
		if !key.ExpiresAt.After(now) {
			return "expired"
		}
		if key.ExpiresAt.Before(now.Add(7 * 24 * time.Hour)) {
			return "expiring"
		}
	}
	return "active"
}

func requestView(event store.RequestEvent) requestDTO {
	short := event.RequestID
	if len(short) > 4 {
		short = "req_…" + short[len(short)-4:]
	}
	return requestDTO{
		ID: event.RequestID, ShortID: short, CreatedAt: humanTime(&event.StartedAt, time.Now().UTC()),
		Model: event.PublicModelID, Provider: event.Provider, AccessKey: event.AccessKeyName,
		HTTPStatus: event.StatusCode, Status: requestStatus(event), InputTokens: event.InputTokens,
		OutputTokens: event.OutputTokens, Cost: float64(event.CostMicros) / 1_000_000,
		TTFT: valueOrZero(event.FirstTokenMS), Latency: valueOrZero(event.DurationMS),
		ErrorCode: event.ErrorClass, ErrorMessage: requestErrorMessage(event.ErrorClass),
	}
}

func requestStatus(event store.RequestEvent) string {
	switch {
	case event.StatusCode >= 200 && event.StatusCode < 300:
		return "success"
	case event.StatusCode == 401 || event.StatusCode == 403 || event.StatusCode == 424:
		return "unauthorized"
	case event.StatusCode == 429 || event.StatusCode == 402:
		return "rate-limited"
	default:
		return "server-error"
	}
}

func requestErrorMessage(code string) string {
	switch code {
	case "provider_rate_limited", "rate_limit_exceeded":
		return "上游或网关触发了限流，请稍后重试。"
	case "provider_auth_failed":
		return "上游 Provider 拒绝了这个凭据，请在模型连接中检查。"
	case "gateway_timeout":
		return "连接上游超时。可以重试，或检查 Provider 状态。"
	case "client_canceled":
		return "客户端在响应完成前断开了连接。"
	case "budget_exhausted":
		return "访问密钥的月预算已耗尽。"
	case "invalid_api_key", "access_key_revoked", "access_key_expired":
		return "访问密钥无效、已撤销或已过期。"
	default:
		if code == "" {
			return ""
		}
		return "请求未完成。错误分类已记录在网关审计中。"
	}
}

func modelView(route store.ModelRoute) modelDTO {
	abilities := make([]string, 0, len(route.Capabilities))
	for _, capability := range route.Capabilities {
		switch capability {
		case "stream":
			abilities = append(abilities, "流式")
		case "tools":
			abilities = append(abilities, "工具")
		case "reasoning":
			abilities = append(abilities, "推理")
		case "vision":
			abilities = append(abilities, "图像")
		default:
			abilities = append(abilities, capability)
		}
	}
	return modelDTO{
		ID: route.PublicModelID, Label: route.DisplayName, Provider: route.Provider,
		Context: contextLabel(route.ContextWindow), ContextWindow: route.ContextWindow,
		Abilities: abilities, Enabled: route.Enabled,
		UpstreamID: route.UpstreamModelID, InputPriceMicros: route.InputPerMillionMicros,
		OutputPriceMicros: route.OutputPerMillionMicros, CachedInputPriceMicros: route.CachedInputMicros,
		PricingConfigured: route.PricingVersion > 0,
	}
}

func userView(user store.User) userDTO {
	return userDTO{ID: user.ID, Email: user.Email, DisplayName: user.DisplayName, Status: user.Status,
		IsPlatformAdmin: user.IsPlatformAdmin, ExternalAccessKeysEnabled: user.ExternalAccessKeysEnabled, EmailVerifiedAt: user.EmailVerifiedAt,
		LastLoginAt: user.LastLoginAt, CreatedAt: user.CreatedAt}
}

func humanTime(value *time.Time, now time.Time) string {
	if value == nil || value.IsZero() {
		return "从未"
	}
	delta := now.Sub(*value)
	if delta < 0 {
		delta = 0
	}
	switch {
	case delta < time.Minute:
		return "刚刚"
	case delta < time.Hour:
		return fmt.Sprintf("%d 分钟前", int(delta.Minutes()))
	case delta < 24*time.Hour:
		return fmt.Sprintf("%d 小时前", int(delta.Hours()))
	case delta < 7*24*time.Hour:
		return fmt.Sprintf("%d 天前", int(delta.Hours()/24))
	default:
		return value.UTC().Format("2006-01-02")
	}
}

func contextLabel(window int) string {
	if window <= 0 {
		return "未知"
	}
	if window >= 1_000_000 {
		return fmt.Sprintf("%.1fM", float64(window)/1_000_000)
	}
	if window >= 1000 {
		return fmt.Sprintf("%dK", window/1000)
	}
	return fmt.Sprintf("%d", window)
}

func valueOrZero(value *int) int {
	if value == nil {
		return 0
	}
	return *value
}

func joinModels(models []string) string {
	return strings.Join(models, " · ")
}

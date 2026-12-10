package store

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("conflict")
	ErrRevoked  = errors.New("revoked")
)

const (
	UserPending   = "pending"
	UserActive    = "active"
	UserSuspended = "suspended"
	UserDeleted   = "deleted"

	TenantActive    = "active"
	TenantSuspended = "suspended"

	ConnectionVerifying      = "verifying"
	ConnectionActive         = "active"
	ConnectionNeedsAttention = "needs_attention"
	ConnectionDisabled       = "disabled"

	ConnectionScopeUser     = "user"
	ConnectionScopePlatform = "platform"

	CredentialSourceOwned    = "owned"
	CredentialSourcePlatform = "platform"

	DeviceAuthorizationPending  = "pending"
	DeviceAuthorizationApproved = "approved"
	DeviceAuthorizationDenied   = "denied"
	DeviceAuthorizationConsumed = "consumed"
	DeviceAuthorizationExpired  = "expired"
	DeviceAuthorizationFailed   = "failed"

	PurposeEmailVerification = "email_verification"
	PurposePasswordReset     = "password_reset"
)

type User struct {
	ID                        string     `json:"id"`
	Email                     string     `json:"email"`
	DisplayName               string     `json:"display_name"`
	PasswordHash              string     `json:"-"`
	EmailVerifiedAt           *time.Time `json:"email_verified_at,omitempty"`
	Status                    string     `json:"status"`
	IsPlatformAdmin           bool       `json:"is_platform_admin"`
	ExternalAccessKeysEnabled bool       `json:"external_access_keys_enabled"`
	LastLoginAt               *time.Time `json:"last_login_at,omitempty"`
	CreatedAt                 time.Time  `json:"created_at"`
	UpdatedAt                 time.Time  `json:"updated_at"`
}

type ExternalIdentity struct {
	Provider  string    `json:"provider"`
	Subject   string    `json:"subject"`
	UserID    string    `json:"user_id"`
	Email     string    `json:"email"`
	Login     string    `json:"login"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Tenant struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	Name      string    `json:"name"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type TenantMember struct {
	TenantID  string    `json:"tenant_id"`
	UserID    string    `json:"user_id"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

type Session struct {
	ID         string     `json:"id"`
	UserID     string     `json:"user_id"`
	TokenHash  []byte     `json:"-"`
	IPHash     []byte     `json:"-"`
	UserAgent  string     `json:"user_agent,omitempty"`
	ExpiresAt  time.Time  `json:"expires_at"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
	LastSeenAt time.Time  `json:"last_seen_at"`
	CreatedAt  time.Time  `json:"created_at"`
}

type SessionContext struct {
	Session Session `json:"session"`
	User    User    `json:"user"`
	Tenant  Tenant  `json:"tenant"`
}

type OneTimeToken struct {
	ID        string     `json:"id"`
	UserID    string     `json:"user_id"`
	Purpose   string     `json:"purpose"`
	TokenHash []byte     `json:"-"`
	ExpiresAt time.Time  `json:"expires_at"`
	UsedAt    *time.Time `json:"used_at,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
}

type ProviderConnection struct {
	ID                   string     `json:"id"`
	TenantID             string     `json:"tenant_id"`
	UserID               string     `json:"user_id"`
	Scope                string     `json:"scope"`
	Provider             string     `json:"provider"`
	Label                string     `json:"label"`
	AuthKind             string     `json:"auth_kind"`
	BaseURL              string     `json:"base_url"`
	EncryptedSecret      []byte     `json:"-"`
	SecretNonce          []byte     `json:"-"`
	EncryptionKeyVersion int        `json:"-"`
	SecretPrefix         string     `json:"secret_prefix"`
	SecretLast4          string     `json:"secret_last4"`
	Status               string     `json:"status"`
	Enabled              bool       `json:"enabled"`
	RoutingPriority      int        `json:"routing_priority"`
	RoutingWeight        int        `json:"routing_weight"`
	LastVerifiedAt       *time.Time `json:"last_verified_at,omitempty"`
	LastErrorClass       string     `json:"last_error_class,omitempty"`
	CreatedAt            time.Time  `json:"created_at"`
	UpdatedAt            time.Time  `json:"updated_at"`
}

type ConnectionUpdate struct {
	Label           string
	BaseURL         string
	Enabled         bool
	RoutingPriority int
	RoutingWeight   int
}

type AccessKey struct {
	ID                  string     `json:"id"`
	TenantID            string     `json:"tenant_id"`
	UserID              string     `json:"user_id"`
	Name                string     `json:"name"`
	KeyPrefix           string     `json:"key_prefix"`
	KeyHash             []byte     `json:"-"`
	SecretLast4         string     `json:"secret_last4"`
	AllowedModels       []string   `json:"allowed_models"`
	CredentialSource    string     `json:"credential_source"`
	MonthlyBudgetMicros *int64     `json:"monthly_budget_micros"`
	RPMLimit            *int       `json:"rpm_limit"`
	ConcurrencyLimit    *int       `json:"concurrency_limit"`
	ExpiresAt           *time.Time `json:"expires_at,omitempty"`
	LastUsedAt          *time.Time `json:"last_used_at,omitempty"`
	RevokedAt           *time.Time `json:"revoked_at,omitempty"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
	UsedMicros          int64      `json:"used_micros"`
	RequestsThisMonth   int64      `json:"requests_this_month"`
}

type AccessKeyUpdate struct {
	Name                string
	AllowedModels       []string
	MonthlyBudgetMicros *int64
	RPMLimit            *int
	ConcurrencyLimit    *int
	ExpiresAt           *time.Time
}

type AccessKeyAuth struct {
	Key                       AccessKey `json:"key"`
	UserStatus                string    `json:"user_status"`
	ExternalAccessKeysEnabled bool      `json:"external_access_keys_enabled"`
	TenantStatus              string    `json:"tenant_status"`
	UserEmail                 string    `json:"user_email"`
}

type DeviceAuthorization struct {
	ID                  string     `json:"id"`
	ClientID            string     `json:"client_id"`
	ClientVersion       string     `json:"client_version"`
	DeviceName          string     `json:"device_name"`
	RedirectURI         string     `json:"redirect_uri"`
	State               string     `json:"state"`
	CodeChallenge       string     `json:"code_challenge"`
	CodeChallengeMethod string     `json:"code_challenge_method"`
	Scope               string     `json:"scope"`
	Status              string     `json:"status"`
	UserID              string     `json:"user_id,omitempty"`
	TenantID            string     `json:"tenant_id,omitempty"`
	CodeHash            []byte     `json:"-"`
	CodeExpiresAt       *time.Time `json:"code_expires_at,omitempty"`
	ExpiresAt           time.Time  `json:"expires_at"`
	ApprovedAt          *time.Time `json:"approved_at,omitempty"`
	ConsumedAt          *time.Time `json:"consumed_at,omitempty"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

type DesktopGrant struct {
	ID                    string     `json:"id"`
	DeviceAuthorizationID string     `json:"device_authorization_id"`
	UserID                string     `json:"user_id"`
	TenantID              string     `json:"tenant_id"`
	ClientID              string     `json:"client_id"`
	DeviceName            string     `json:"device_name"`
	AccessKeyID           string     `json:"access_key_id"`
	RefreshTokenHash      []byte     `json:"-"`
	RefreshExpiresAt      time.Time  `json:"refresh_expires_at"`
	LastUsedAt            *time.Time `json:"last_used_at,omitempty"`
	RevokedAt             *time.Time `json:"revoked_at,omitempty"`
	CreatedAt             time.Time  `json:"created_at"`
	UpdatedAt             time.Time  `json:"updated_at"`
}

type ModelRoute struct {
	PublicModelID          string    `json:"public_model_id"`
	Provider               string    `json:"provider"`
	UpstreamModelID        string    `json:"upstream_model_id"`
	DisplayName            string    `json:"display_name"`
	Enabled                bool      `json:"enabled"`
	Capabilities           []string  `json:"capabilities"`
	ContextWindow          int       `json:"context_window"`
	PricingVersion         int       `json:"pricing_version"`
	InputPerMillionMicros  int64     `json:"input_per_million_micros"`
	OutputPerMillionMicros int64     `json:"output_per_million_micros"`
	CachedInputMicros      int64     `json:"cached_input_per_million_micros"`
	CreatedAt              time.Time `json:"created_at"`
	UpdatedAt              time.Time `json:"updated_at"`
}

type RequestEvent struct {
	RequestID         string     `json:"request_id"`
	TenantID          string     `json:"tenant_id"`
	UserID            string     `json:"user_id"`
	AccessKeyID       string     `json:"access_key_id"`
	ConnectionID      string     `json:"connection_id"`
	Provider          string     `json:"provider"`
	PublicModelID     string     `json:"public_model_id"`
	UpstreamModelID   string     `json:"upstream_model_id"`
	StartedAt         time.Time  `json:"started_at"`
	CompletedAt       *time.Time `json:"completed_at,omitempty"`
	StatusCode        int        `json:"status_code"`
	ErrorClass        string     `json:"error_class,omitempty"`
	UsageSource       string     `json:"usage_source,omitempty"`
	InputTokens       int64      `json:"input_tokens"`
	CachedInputTokens int64      `json:"cached_input_tokens"`
	OutputTokens      int64      `json:"output_tokens"`
	CostMicros        int64      `json:"cost_micros"`
	FirstTokenMS      *int       `json:"first_token_ms,omitempty"`
	DurationMS        *int       `json:"duration_ms,omitempty"`
	ClientIPHash      []byte     `json:"-"`
	AccessKeyName     string     `json:"access_key_name,omitempty"`
}

type RequestFilter struct {
	From         *time.Time
	To           *time.Time
	Provider     string
	Model        string
	ConnectionID string
	AccessKeyID  string
	Status       string
	Limit        int
	Cursor       string
}

type ConnectionMetrics struct {
	ConnectionID    string
	Requests        int64
	Errors          int64
	LatencyP95      int64
	LastRequestedAt *time.Time
}

type UsageSummary struct {
	Requests          int64 `json:"requests"`
	Successes         int64 `json:"successes"`
	Errors            int64 `json:"errors"`
	InputTokens       int64 `json:"input_tokens"`
	OutputTokens      int64 `json:"output_tokens"`
	CostMicros        int64 `json:"cost_micros"`
	AvgLatencyMS      int64 `json:"avg_latency_ms"`
	P95LatencyMS      int64 `json:"p95_latency_ms"`
	ActiveKeys        int64 `json:"active_keys"`
	ActiveConnections int64 `json:"active_connections"`
}

type TrendPoint struct {
	Label        string `json:"label"`
	Requests     int64  `json:"requests"`
	InputTokens  int64  `json:"input_tokens"`
	OutputTokens int64  `json:"output_tokens"`
	CostMicros   int64  `json:"cost_micros"`
	Errors       int64  `json:"errors"`
}

type Breakdown struct {
	Key        string `json:"key"`
	Label      string `json:"label"`
	Requests   int64  `json:"requests"`
	Tokens     int64  `json:"tokens"`
	CostMicros int64  `json:"cost_micros"`
}

type AuditLog struct {
	ID          string    `json:"id"`
	ActorUserID string    `json:"actor_user_id"`
	Action      string    `json:"action"`
	TargetType  string    `json:"target_type"`
	TargetID    string    `json:"target_id"`
	Summary     string    `json:"summary"`
	RequestID   string    `json:"request_id,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

const (
	FeedbackStatusOpen       = "open"
	FeedbackStatusInProgress = "in_progress"
	FeedbackStatusResolved   = "resolved"
)

const (
	FeedbackCategoryBug        = "bug"
	FeedbackCategoryFeature    = "feature"
	FeedbackCategoryExperience = "experience"
	FeedbackCategoryOther      = "other"
)

const (
	FeedbackDeliveryPending  = "pending"
	FeedbackDeliveryUploaded = "uploaded"
	FeedbackDeliveryFailed   = "failed"
	FeedbackDeliveryLegacy   = "legacy"
)

type Feedback struct {
	ID                  string     `json:"id"`
	TenantID            string     `json:"tenant_id"`
	TenantName          string     `json:"tenant_name"`
	UserID              string     `json:"user_id"`
	UserEmail           string     `json:"user_email"`
	UserDisplayName     string     `json:"user_display_name"`
	Category            string     `json:"category"`
	Message             string     `json:"message"`
	PageURL             string     `json:"page_url,omitempty"`
	Status              string     `json:"status"`
	AdminNote           string     `json:"admin_note,omitempty"`
	DeliveryStatus      string     `json:"delivery_status"`
	ExternalIssueNumber int64      `json:"external_issue_number,omitempty"`
	ExternalIssueURL    string     `json:"external_issue_url,omitempty"`
	DeliveryError       string     `json:"delivery_error,omitempty"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
	ResolvedAt          *time.Time `json:"resolved_at,omitempty"`
}

// SyntropyFeedback is one normalized runtime feedback upload from a Syntropy
// Master. It is separate from Feedback, which represents a console-authored
// report that is delivered to GitHub Issues.
type SyntropyFeedback struct {
	ReportID           string            `json:"report_id"`
	SchemaVersion      int               `json:"schema_version"`
	Fingerprint        string            `json:"fingerprint"`
	OccurrenceCount    uint32            `json:"occurrence_count"`
	EventID            string            `json:"event_id"`
	TenantID           string            `json:"tenant_id"`
	TenantName         string            `json:"tenant_name"`
	UserID             string            `json:"user_id"`
	UserEmail          string            `json:"user_email"`
	UserDisplayName    string            `json:"user_display_name"`
	AccessKeyID        string            `json:"access_key_id"`
	AccessKeyName      string            `json:"access_key_name"`
	Source             string            `json:"source"`
	Kind               string            `json:"kind"`
	Severity           string            `json:"severity"`
	Component          string            `json:"component,omitempty"`
	ErrorCode          string            `json:"error_code,omitempty"`
	Message            string            `json:"message,omitempty"`
	Stack              string            `json:"stack,omitempty"`
	Route              string            `json:"route,omitempty"`
	WindowID           string            `json:"window_id,omitempty"`
	NodeID             string            `json:"node_id,omitempty"`
	AgentID            string            `json:"agent_id,omitempty"`
	TaskID             string            `json:"task_id,omitempty"`
	ThreadID           string            `json:"thread_id,omitempty"`
	TraceID            string            `json:"trace_id,omitempty"`
	AppVersion         string            `json:"app_version,omitempty"`
	BuildVersion       string            `json:"build_version,omitempty"`
	Platform           string            `json:"platform,omitempty"`
	Architecture       string            `json:"architecture,omitempty"`
	OccurredAt         time.Time         `json:"occurred_at"`
	Attributes         map[string]string `json:"attributes,omitempty"`
	MasterID           string            `json:"master_id,omitempty"`
	MasterAppVersion   string            `json:"master_app_version,omitempty"`
	MasterPlatform     string            `json:"master_platform,omitempty"`
	MasterArchitecture string            `json:"master_architecture,omitempty"`
	ReceivedAt         time.Time         `json:"received_at"`
}

type SyntropyFeedbackStats struct {
	Total          int64      `json:"total"`
	Last24h        int64      `json:"last_24h"`
	Errors24h      int64      `json:"errors_24h"`
	Tests          int64      `json:"tests"`
	LastReceivedAt *time.Time `json:"last_received_at,omitempty"`
}

type UserUsageSummary struct {
	Requests      int64      `json:"requests"`
	Errors        int64      `json:"errors"`
	InputTokens   int64      `json:"input_tokens"`
	OutputTokens  int64      `json:"output_tokens"`
	CostMicros    int64      `json:"cost_micros"`
	LastRequestAt *time.Time `json:"last_request_at,omitempty"`
}

type AdminUsageUser struct {
	UserID          string     `json:"user_id"`
	UserEmail       string     `json:"user_email"`
	UserDisplayName string     `json:"user_display_name"`
	TenantID        string     `json:"tenant_id"`
	TenantName      string     `json:"tenant_name"`
	Requests        int64      `json:"requests"`
	Errors          int64      `json:"errors"`
	InputTokens     int64      `json:"input_tokens"`
	OutputTokens    int64      `json:"output_tokens"`
	CostMicros      int64      `json:"cost_micros"`
	LastRequestAt   *time.Time `json:"last_request_at,omitempty"`
}

type AdminUsageOverview struct {
	Summary    *UsageSummary    `json:"summary"`
	Timeseries []TrendPoint     `json:"timeseries"`
	Models     []Breakdown      `json:"models"`
	Providers  []Breakdown      `json:"providers"`
	Users      []AdminUsageUser `json:"users"`
}

type AdminRequestLog struct {
	RequestID       string     `json:"request_id"`
	TenantID        string     `json:"tenant_id"`
	TenantName      string     `json:"tenant_name"`
	UserID          string     `json:"user_id"`
	UserEmail       string     `json:"user_email"`
	AccessKeyName   string     `json:"access_key_name"`
	ConnectionID    string     `json:"connection_id"`
	Provider        string     `json:"provider"`
	PublicModelID   string     `json:"public_model_id"`
	UpstreamModelID string     `json:"upstream_model_id"`
	StartedAt       time.Time  `json:"started_at"`
	CompletedAt     *time.Time `json:"completed_at,omitempty"`
	StatusCode      int        `json:"status_code"`
	ErrorClass      string     `json:"error_class,omitempty"`
	InputTokens     int64      `json:"input_tokens"`
	OutputTokens    int64      `json:"output_tokens"`
	CostMicros      int64      `json:"cost_micros"`
	FirstTokenMS    *int       `json:"first_token_ms,omitempty"`
	DurationMS      *int       `json:"duration_ms,omitempty"`
}

type AdminRequestLogFilter struct {
	Query    string
	Outcome  string
	Provider string
	From     *time.Time
	To       *time.Time
	Limit    int
}

type AdminStats struct {
	Users              int64 `json:"users"`
	ActiveUsers        int64 `json:"active_users"`
	Connections        int64 `json:"connections"`
	ActiveConnections  int64 `json:"active_connections"`
	Requests24h        int64 `json:"requests_24h"`
	Successes24h       int64 `json:"successes_24h"`
	Errors24h          int64 `json:"errors_24h"`
	InputTokens24h     int64 `json:"input_tokens_24h"`
	OutputTokens24h    int64 `json:"output_tokens_24h"`
	CostMicros24h      int64 `json:"cost_micros_24h"`
	AvgLatencyMS24h    int64 `json:"avg_latency_ms_24h"`
	OpenFeedback       int64 `json:"open_feedback"`
	InProgressFeedback int64 `json:"in_progress_feedback"`
	ResolvedFeedback   int64 `json:"resolved_feedback"`
	FeedbackTotal      int64 `json:"feedback_total"`
}

type Store interface {
	Ping(context.Context) error
	Close()

	CreateUser(context.Context, *User, *Tenant, *TenantMember) error
	GetExternalIdentity(context.Context, string, string) (*ExternalIdentity, error)
	CreateExternalIdentity(context.Context, *ExternalIdentity) error
	UpdateExternalIdentity(context.Context, *ExternalIdentity) error
	CreateExternalUser(context.Context, *ExternalIdentity, *User, *Tenant, *TenantMember) error
	GetUserByEmail(context.Context, string) (*User, error)
	GetUserByID(context.Context, string) (*User, error)
	GetPersonalTenant(context.Context, string) (*Tenant, error)
	UpdateLastLogin(context.Context, string, time.Time) error
	MarkEmailVerified(context.Context, string, time.Time) error
	UpdateUserProfile(context.Context, string, string, time.Time) error
	UpdateUserPassword(context.Context, string, string, time.Time) error
	SetUserStatus(context.Context, string, string, time.Time) error
	SetUserPlatformAdmin(context.Context, string, bool, time.Time) error
	SetUserExternalAccessKeys(context.Context, string, bool, time.Time) error
	ListUsers(context.Context, string, int) ([]User, error)
	CreateOneTimeToken(context.Context, *OneTimeToken) error
	ConsumeOneTimeToken(context.Context, []byte, string, time.Time) (string, error)
	CreateSession(context.Context, *Session) error
	GetSession(context.Context, []byte, time.Time) (*SessionContext, error)
	TouchSession(context.Context, string, time.Time) error
	RevokeSession(context.Context, string, time.Time) error
	RevokeOtherSessions(context.Context, string, string, time.Time) error
	ListSessions(context.Context, string) ([]Session, error)

	ListConnections(context.Context, string) ([]ProviderConnection, error)
	ListPlatformConnections(context.Context) ([]ProviderConnection, error)
	GetConnection(context.Context, string, string) (*ProviderConnection, error)
	CreateConnection(context.Context, *ProviderConnection) error
	UpdateConnection(context.Context, string, string, ConnectionUpdate, time.Time) error
	SetConnectionStatus(context.Context, string, string, string, bool, *time.Time, string, time.Time) error
	RotateConnectionSecret(context.Context, string, string, []byte, []byte, int, string, string, time.Time) error
	DeleteConnection(context.Context, string, string, time.Time) error
	FindActiveConnectionForModel(context.Context, string, string, string) (*ProviderConnection, error)
	FindActivePlatformConnectionForModel(context.Context, string, string) (*ProviderConnection, error)
	ListActiveConnectionsForModel(context.Context, string, string, string) ([]ProviderConnection, error)
	UpdateConnectionRouting(context.Context, string, int, int, time.Time) error
	ReplaceConnectionModels(context.Context, string, []string, time.Time) error
	ListConnectionModels(context.Context, string) (map[string][]string, error)
	ListPlatformConnectionModels(context.Context) (map[string][]string, error)

	ListAccessKeys(context.Context, string, time.Time) ([]AccessKey, error)
	GetAccessKey(context.Context, string, string, time.Time) (*AccessKey, error)
	CreateAccessKey(context.Context, *AccessKey) error
	UpdateAccessKey(context.Context, string, string, AccessKeyUpdate, time.Time) error
	RevokeAccessKey(context.Context, string, string, time.Time) error
	DeleteAccessKey(context.Context, string, string, time.Time) error
	FindAccessKeyByHash(context.Context, []byte) (*AccessKeyAuth, error)
	TouchAccessKey(context.Context, string, time.Time) error

	CreateDeviceAuthorization(context.Context, *DeviceAuthorization) error
	GetDeviceAuthorization(context.Context, string) (*DeviceAuthorization, error)
	ApproveDeviceAuthorization(context.Context, string, string, string, []byte, time.Time, time.Time) error
	DenyDeviceAuthorization(context.Context, string, string, time.Time) error
	ConsumeDeviceAuthorization(context.Context, string, []byte, time.Time) (*DeviceAuthorization, error)
	CreateDesktopGrant(context.Context, *DesktopGrant) error
	GetDesktopGrantByRefreshHash(context.Context, []byte) (*DesktopGrant, error)
	RotateDesktopGrant(context.Context, string, []byte, string, []byte, time.Time, time.Time) error
	RevokeDesktopGrant(context.Context, string, time.Time) error
	ListDesktopGrants(context.Context, string) ([]DesktopGrant, error)

	ListModelRoutes(context.Context, bool) ([]ModelRoute, error)
	GetModelRoute(context.Context, string) (*ModelRoute, error)
	UpsertModelRoute(context.Context, *ModelRoute, time.Time) error
	SetModelEnabled(context.Context, string, bool, time.Time) error

	CreateRequestEvent(context.Context, *RequestEvent) error
	FinishRequestEvent(context.Context, *RequestEvent) error
	GetRequestEvent(context.Context, string, string) (*RequestEvent, error)
	ListRequestEvents(context.Context, string, RequestFilter) ([]RequestEvent, string, error)
	ConnectionMetrics(context.Context, string, time.Time) ([]ConnectionMetrics, error)
	UsageSummary(context.Context, string, time.Time, time.Time) (*UsageSummary, error)
	UsageTimeseries(context.Context, string, time.Time, time.Time) ([]TrendPoint, error)
	UsageBreakdown(context.Context, string, time.Time, time.Time) ([]Breakdown, error)

	CreateFeedback(context.Context, *Feedback) error
	GetFeedback(context.Context, string) (*Feedback, error)
	ListFeedback(context.Context, string, int) ([]Feedback, error)
	UpdateFeedback(context.Context, string, string, string, time.Time, *time.Time) error
	UpdateFeedbackDelivery(context.Context, string, string, int64, string, string, time.Time) error
	CreateSyntropyFeedback(context.Context, *SyntropyFeedback) (bool, error)
	ListSyntropyFeedback(context.Context, int) ([]SyntropyFeedback, error)
	SyntropyFeedbackStats(context.Context, time.Time) (*SyntropyFeedbackStats, error)

	CreateAuditLog(context.Context, *AuditLog) error
	ListAuditLogs(context.Context, int) ([]AuditLog, error)
	ListAdminRequestLogs(context.Context, AdminRequestLogFilter) ([]AdminRequestLog, error)
	AdminUserUsage(context.Context, time.Time) (map[string]UserUsageSummary, error)
	AdminUsageOverview(context.Context, time.Time, time.Time, int) (*AdminUsageOverview, error)
	AdminStats(context.Context, time.Time) (*AdminStats, error)
}

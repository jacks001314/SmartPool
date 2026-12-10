import type {
  AccessKey,
  ModelConnection,
  ModelOption,
  ProviderTemplate,
  RequestRecord,
  ThemePreference,
} from './types'

export interface UserInfo {
  id: string
  email: string
  displayName: string
  status: string
  isPlatformAdmin: boolean
  externalAccessKeysEnabled: boolean
  emailVerifiedAt?: string
  lastLoginAt?: string
  createdAt: string
}

export interface TenantInfo {
  id: string
  name: string
  kind: string
  status: string
}

export interface PublicConfig {
  gateway_base_url: string
  registration_enabled: boolean
  github_oauth_enabled: boolean
  github_oauth_signup_enabled: boolean
  google_oauth_enabled: boolean
  google_oauth_signup_enabled: boolean
  lanxin_oauth_enabled: boolean
  lanxin_oauth_signup_enabled: boolean
  email_delivery_enabled: boolean
  syntropy_issues_enabled: boolean
  environment: string
}

export interface SessionResponse {
  user: UserInfo
  tenant: TenantInfo
  csrf_token: string
  session: { id: string; expires_at: string; created_at: string }
}

export interface AdminUserUsage {
  requests: number
  errors: number
  input_tokens: number
  output_tokens: number
  cost_micros: number
  last_request_at?: string
}

export interface AdminUser {
  id: string
  email: string
  displayName: string
  status: string
  isPlatformAdmin: boolean
  externalAccessKeysEnabled: boolean
  emailVerifiedAt?: string
  lastLoginAt?: string
  createdAt: string
  usage?: AdminUserUsage
}

export interface AdminStats {
  users: number
  active_users: number
  connections: number
  active_connections: number
  requests_24h: number
  successes_24h: number
  errors_24h: number
  input_tokens_24h: number
  output_tokens_24h: number
  cost_micros_24h: number
  avg_latency_ms_24h: number
  open_feedback: number
  in_progress_feedback: number
  resolved_feedback: number
  feedback_total: number
}
export const emptyAdminStats: AdminStats = {
  users: 0,
  active_users: 0,
  connections: 0,
  active_connections: 0,
  requests_24h: 0,
  successes_24h: 0,
  errors_24h: 0,
  input_tokens_24h: 0,
  output_tokens_24h: 0,
  cost_micros_24h: 0,
  avg_latency_ms_24h: 0,
  open_feedback: 0,
  in_progress_feedback: 0,
  resolved_feedback: 0,
  feedback_total: 0,
}

export type FeedbackCategory = 'bug' | 'feature' | 'experience' | 'other'
export type FeedbackStatus = 'open' | 'in_progress' | 'resolved'
export type FeedbackDeliveryStatus = 'legacy' | 'pending' | 'uploaded' | 'failed'

export interface FeedbackItem {
  id: string
  tenant_id: string
  tenant_name: string
  user_id: string
  user_email: string
  user_display_name: string
  category: FeedbackCategory
  message: string
  page_url?: string
  status: FeedbackStatus
  admin_note?: string
  delivery_status: FeedbackDeliveryStatus
  external_issue_number?: number
  external_issue_url?: string
  delivery_error?: string
  created_at: string
  updated_at: string
  resolved_at?: string
}

export interface AdminRequestLog {
  request_id: string
  tenant_id: string
  tenant_name: string
  user_id: string
  user_email: string
  access_key_name: string
  connection_id: string
  provider: string
  public_model_id: string
  upstream_model_id: string
  started_at: string
  completed_at?: string
  status_code: number
  error_class?: string
  input_tokens: number
  output_tokens: number
  cost_micros: number
  first_token_ms?: number
  duration_ms?: number
}

export interface SyntropyFeedbackEvent {
  report_id: string
  schema_version: number
  fingerprint: string
  occurrence_count: number
  event_id: string
  tenant_id: string
  tenant_name: string
  user_id: string
  user_email: string
  user_display_name: string
  access_key_id: string
  access_key_name: string
  source: string
  kind: string
  severity: 'info' | 'warning' | 'error' | 'fatal'
  component?: string
  error_code?: string
  message?: string
  stack?: string
  route?: string
  window_id?: string
  node_id?: string
  agent_id?: string
  task_id?: string
  thread_id?: string
  trace_id?: string
  app_version?: string
  build_version?: string
  platform?: string
  architecture?: string
  occurred_at: string
  attributes?: Record<string, string>
  master_id?: string
  master_app_version?: string
  master_platform?: string
  master_architecture?: string
  received_at: string
}

export interface SyntropyFeedbackStats {
  total: number
  last_24h: number
  errors_24h: number
  tests: number
  last_received_at?: string
}

export interface AdminUsageUser {
  user_id: string
  user_email: string
  user_display_name: string
  tenant_id: string
  tenant_name: string
  requests: number
  errors: number
  input_tokens: number
  output_tokens: number
  cost_micros: number
  last_request_at?: string
}

export interface AdminUsageOverview {
  from: string
  to: string
  summary: UsageSummary
  timeseries: TrendPoint[]
  models: BreakdownItem[]
  providers: BreakdownItem[]
  users: AdminUsageUser[]
}

export interface AdminAuditLog {
  id: string
  actor_user_id: string
  action: string
  target_type: string
  target_id: string
  summary: string
  request_id?: string
  created_at: string
}

export interface AdminServiceHealth {
  name: string
  status: string
  latency_ms?: number
}

export interface AdminUpstreamHealth {
  id: string
  provider: ProviderTemplate['id']
  name: string
  status: 'healthy' | 'validating' | 'action-needed' | 'disabled'
  enabled: boolean
  routing_priority: number
  routing_weight: number
  model_count: number
  last_verified_at?: string
  last_error_class?: string
}

export interface AdminHealthResponse {
  status: string
  checked_at?: string
  services: AdminServiceHealth[]
  upstreams: AdminUpstreamHealth[]
  stats: AdminStats
}

export interface LoginSessionInfo {
  id: string
  user_agent: string
  created_at: string
  last_seen_at: string
  expires_at: string
  is_current: boolean
}

export interface UsageSummary {
  requests: number
  successes: number
  errors: number
  input_tokens: number
  output_tokens: number
  cost: number
  avg_latency_ms: number
  p95_latency_ms: number
  active_keys: number
  active_connections: number
}

export interface TrendPoint {
  label: string
  requests: number
  tokens: number
  cost: number
  inputTokens?: number
  outputTokens?: number
  errors?: number
}

export interface BreakdownItem {
  key: string
  label: string
  requests: number
  tokens: number
  cost: number
}

export class ApiError extends Error {
  status: number
  code: string
  param?: string

  constructor(status: number, code: string, message: string, param?: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
    this.param = param
  }
}

let csrfToken = ''

export function setCsrfToken(value: string) {
  csrfToken = value
}

export function clearCsrfToken() {
  csrfToken = ''
}

type RequestOptions = {
  method?: string
  body?: unknown
  csrf?: boolean
}

async function request<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const method = options.method ?? 'GET'
  const headers: Record<string, string> = { Accept: 'application/json' }
  if (options.body !== undefined) headers['Content-Type'] = 'application/json'
  if (options.csrf !== false && method !== 'GET' && method !== 'HEAD' && csrfToken) {
    headers['X-CSRF-Token'] = csrfToken
  }
  const response = await fetch(`/api/v1${path}`, {
    method,
    credentials: 'include',
    headers,
    body: options.body === undefined ? undefined : JSON.stringify(options.body),
  })
  const text = await response.text()
  let payload: unknown = undefined
  if (text) {
    try {
      payload = JSON.parse(text)
    } catch {
      payload = undefined
    }
  }
  if (!response.ok) {
    const error = (payload as { error?: { code?: string; message?: string; param?: string } } | undefined)?.error
    throw new ApiError(
      response.status,
      error?.code ?? 'request_failed',
      error?.message ?? `请求失败（HTTP ${response.status}）。`,
      error?.param,
    )
  }
  return payload as T
}

export const api = {
  publicConfig: () => request<PublicConfig>('/public/config', { csrf: false }),
  login: (email: string, password: string) =>
    request<SessionResponse>('/auth/login', { method: 'POST', body: { email, password }, csrf: false }),
  register: (email: string, password: string, displayName: string) =>
    request<{ message: string; verification_token?: string }>('/auth/register', {
      method: 'POST',
      body: { email, password, display_name: displayName },
      csrf: false,
    }),
  verifyEmail: (token: string) =>
    request<{ message: string }>('/auth/verify-email', { method: 'POST', body: { token }, csrf: false }),
  requestPasswordReset: (email: string) =>
    request<{ message: string; reset_token?: string }>('/auth/password-reset/request', {
      method: 'POST',
      body: { email },
      csrf: false,
    }),
  resetPassword: (token: string, newPassword: string) =>
    request<{ message: string }>('/auth/password-reset/confirm', {
      method: 'POST',
      body: { token, new_password: newPassword },
      csrf: false,
    }),
  authorizeInfo: (id: string) =>
    request<{
      authorization: {
        id: string
        client_id: string
        device_name: string
        client_version: string
        scope: string
        models: string[]
        expires_at: string
        status: string
      }
    }>(`/oauth/authorize/${encodeURIComponent(id)}`),
  approveAuthorization: (id: string) =>
    request<{ redirect_url: string; expires_in: number }>(
      `/oauth/authorize/${encodeURIComponent(id)}/approve`,
      { method: 'POST', body: {} },
    ),
  denyAuthorization: (id: string) =>
    request<{ message: string }>(`/oauth/authorize/${encodeURIComponent(id)}/deny`, {
      method: 'POST',
      body: {},
    }),
  desktopGrants: () =>
    request<{
      data: Array<{
        id: string
        device_name: string
        client_id: string
        created_at: string
        last_used_at?: string
        revoked_at?: string
        expires_at: string
      }>
    }>('/account/desktop-grants'),
  revokeDesktopGrant: (id: string) =>
    request<{ message: string }>(`/account/desktop-grants/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    }),
  session: () => request<SessionResponse>('/session'),
  logout: () => request<{ message: string }>('/auth/logout', { method: 'POST' }),
  updateProfile: (displayName: string) =>
    request<{ user: UserInfo }>('/me', { method: 'PATCH', body: { display_name: displayName } }),
  changePassword: (currentPassword: string, newPassword: string) =>
    request<{ message: string }>('/me/password', {
      method: 'POST',
      body: { current_password: currentPassword, new_password: newPassword },
    }),
  listSessions: () => request<{ data: LoginSessionInfo[] }>('/me/sessions'),
  revokeSession: (id: string) => request<{ message: string }>(`/me/sessions/${id}`, { method: 'DELETE' }),

  listProviders: () => request<{ data: ProviderTemplate[] }>('/providers'),
  listConnections: () => request<{ data: ModelConnection[] }>('/connections'),
  getConnection: (id: string) => request<{ connection: ModelConnection }>(`/connections/${id}`),
  createConnection: (input: { provider: string; label: string; api_key: string; base_url: string }) =>
    request<{ connection: ModelConnection }>('/connections', { method: 'POST', body: input }),
  startChatGPTLogin: (connectionId?: string) =>
    request<{ login_id: string; user_code: string; verification_uri: string; interval: number; expires_at: string }>(
      '/connections/chatgpt/device', { method: 'POST', body: connectionId ? { connection_id: connectionId } : undefined },
    ),
  chatGPTLoginStatus: (id: string) =>
    request<{ status: 'pending' | 'complete' | 'expired'; connection?: ModelConnection; account?: { email: string; plan: string } }>(
      `/connections/chatgpt/device/${encodeURIComponent(id)}`,
    ),
  updateConnection: (id: string, input: { label?: string; base_url?: string; enabled?: boolean }) =>
    request<{ connection: ModelConnection }>(`/connections/${id}`, { method: 'PATCH', body: input }),
  deleteConnection: (id: string) => request<{ message: string }>(`/connections/${id}`, { method: 'DELETE' }),
  verifyConnection: (id: string) => request<{ connection: ModelConnection }>(`/connections/${id}/verify`, { method: 'POST' }),
  rotateConnection: (id: string, apiKey: string) =>
    request<{ connection: ModelConnection }>(`/connections/${id}/rotate-secret`, { method: 'POST', body: { api_key: apiKey } }),
  disableConnection: (id: string) => request<{ message: string }>(`/connections/${id}/disable`, { method: 'POST' }),
  enableConnection: (id: string) => request<{ connection: ModelConnection }>(`/connections/${id}/enable`, { method: 'POST' }),

  listAccessKeys: () => request<{ data: AccessKey[] }>('/access-keys'),
  getAccessKey: (id: string) => request<{ access_key: AccessKey }>(`/access-keys/${id}`),
  createAccessKey: (input: {
    name: string
    allowed_models: string[]
    monthly_budget_micros: number | null
    rpm_limit: number | null
    concurrency_limit: number | null
    expires_at: string | null
  }) => request<{ access_key: AccessKey; secret: string }>('/access-keys', { method: 'POST', body: input }),
  updateAccessKey: (id: string, input: Record<string, unknown>) =>
    request<{ access_key: AccessKey }>(`/access-keys/${id}`, { method: 'PATCH', body: input }),
  revokeAccessKey: (id: string) => request<{ message: string }>(`/access-keys/${id}/revoke`, { method: 'POST' }),
  deleteAccessKey: (id: string) => request<{ message: string }>(`/access-keys/${id}`, { method: 'DELETE' }),

  listModels: () => request<{ data: ModelOption[] }>('/models'),
  usageSummary: (range: string) => request<UsageSummary>(`/usage/summary?range=${encodeURIComponent(range)}`),
  usageTimeseries: (range: string) => request<{ data: TrendPoint[] }>(`/usage/timeseries?range=${encodeURIComponent(range)}`),
  usageBreakdown: (range: string) => request<{ data: BreakdownItem[] }>(`/usage/breakdown?range=${encodeURIComponent(range)}`),
  listRequests: (
    range: string,
    limit = 50,
    filters: { provider?: string; model?: string; status?: string; access_key_id?: string } = {},
  ) => {
    const params = new URLSearchParams({ range, limit: String(limit) })
    for (const [key, value] of Object.entries(filters)) {
      if (value) params.set(key, value)
    }
    return request<{ data: RequestRecord[]; next_cursor: string }>(`/requests?${params.toString()}`)
  },

  adminUsers: (query = '') => request<{ data: AdminUser[]; stats: AdminStats }>(`/admin/users?q=${encodeURIComponent(query)}&limit=200`),
  adminUsage: (range: string, userLimit = 20) =>
    request<AdminUsageOverview>(`/admin/usage?range=${encodeURIComponent(range)}&user_limit=${userLimit}`),
  adminModels: () => request<{ data: Array<ModelOption & { enabled: boolean; upstreamId: string }> }>('/admin/models'),
  adminPlatformConnections: () =>
    request<{ data: ModelConnection[] }>('/admin/platform-connections'),
  adminCreatePlatformConnection: (input: {
    provider: string
    label: string
    api_key: string
    base_url: string
    priority?: number
    weight?: number
  }) =>
    request<{ connection: ModelConnection }>('/admin/platform-connections', {
      method: 'POST',
      body: input,
    }),
  startAdminChatGPTLogin: () =>
    request<{ login_id: string; user_code: string; verification_uri: string; interval: number; expires_at: string }>(
      '/admin/platform-connections/chatgpt/device', { method: 'POST' },
    ),
  adminVerifyPlatformConnection: (id: string) =>
    request<{ connection: ModelConnection }>(`/admin/platform-connections/${id}/verify`, {
      method: 'POST',
    }),
  adminUpdatePlatformRouting: (id: string, priority: number, weight: number) =>
    request<{ connection: ModelConnection }>(`/admin/platform-connections/${id}/routing`, {
      method: 'PATCH',
      body: { priority, weight },
    }),
  adminDeletePlatformConnection: (id: string) =>
    request<{ message: string }>(`/admin/platform-connections/${id}`, { method: 'DELETE' }),
  adminHealth: () => request<AdminHealthResponse>('/admin/health'),
  adminAudit: () => request<{ data: AdminAuditLog[] }>('/admin/audit?limit=200'),
  adminRequestLogs: (input?: {
    outcome?: 'success' | 'errors' | 'rate_limited' | 'canceled'
    range?: '24h' | '7d' | '30d' | '90d'
    q?: string
    limit?: number
  }) => {
    const params = new URLSearchParams({
      range: input?.range ?? '30d',
      limit: String(input?.limit ?? 500),
    })
    if (input?.outcome) params.set('outcome', input.outcome)
    if (input?.q?.trim()) params.set('q', input.q.trim())
    return request<{ data: AdminRequestLog[]; from: string; to: string; outcome: string; limit: number }>(
      `/admin/request-logs?${params.toString()}`,
    )
  },
  adminFeedback: (status = '') => request<{ data: FeedbackItem[]; stats: AdminStats }>(`/admin/feedback?limit=300${status ? `&status=${encodeURIComponent(status)}` : ''}`),
  adminSyntropyFeedback: () =>
    request<{ data: SyntropyFeedbackEvent[]; stats: SyntropyFeedbackStats }>('/admin/syntropy-feedback?limit=300'),
  adminUpdateFeedback: (id: string, status: FeedbackStatus, adminNote: string) =>
    request<{ message: string }>(`/admin/feedback/${encodeURIComponent(id)}/status`, {
      method: 'POST',
      body: { status, admin_note: adminNote },
    }),
  submitFeedback: (input: { category: FeedbackCategory; message: string; page_url: string }) =>
    request<{ feedback: FeedbackItem; issue_url: string }>('/feedback', { method: 'POST', body: input }),
  adminRetryFeedback: (id: string) =>
    request<{ feedback: FeedbackItem; issue_url: string }>(`/admin/feedback/${encodeURIComponent(id)}/retry`, {
      method: 'POST',
    }),
  adminSuspendUser: (id: string) => request<{ message: string }>(`/admin/users/${id}/suspend`, { method: 'POST' }),
  adminRestoreUser: (id: string) => request<{ message: string }>(`/admin/users/${id}/restore`, { method: 'POST' }),
  adminSetPlatformAdmin: (id: string, enabled: boolean) => request<{ message: string; isPlatformAdmin: boolean }>(`/admin/users/${id}/platform-admin`, { method: 'PATCH', body: { enabled } }),
  adminSetExternalAccessKeys: (id: string, enabled: boolean) => request<{ message: string }>(`/admin/users/${id}/external-access-keys`, { method: 'PATCH', body: { enabled } }),
  adminUpdateModel: (
    id: string,
    update: {
      enabled?: boolean
      input_price_micros?: number
      output_price_micros?: number
      cached_input_price_micros?: number
    },
  ) =>
    request<{ model: ModelOption & { enabled: boolean; upstreamId: string } }>(`/admin/models/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      body: update,
    }),
}

export function themePreference(value: string): ThemePreference {
  return value === 'light' || value === 'dark' ? value : 'system'
}

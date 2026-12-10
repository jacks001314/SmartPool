export type Provider = string
export type ConnectionStatus = 'healthy' | 'validating' | 'action-needed' | 'disabled'
export type AccessKeyStatus = 'active' | 'expiring' | 'expired' | 'revoked'
export type RequestStatus = 'success' | 'rate-limited' | 'server-error' | 'unauthorized'
export type ThemePreference = 'system' | 'light' | 'dark'

export interface ProviderTemplate {
  id: Provider
  name: string
  base_url: string
  key_hint: string
  models: string[]
}

export interface ModelOption {
  id: string
  label: string
  provider: Provider
  context: string
  contextWindow?: number
  abilities: string[]
  inputPriceMicros?: number
  outputPriceMicros?: number
  cachedInputPriceMicros?: number
  pricingConfigured?: boolean
  sources?: Array<'platform' | 'personal'>
}

export interface ModelConnection {
  id: string
  provider: Provider
  authKind: 'api_key' | 'chatgpt'
  name: string
  maskedKey: string
  status: ConnectionStatus
  routingPriority?: number
  routingWeight?: number
  enabledModels: string[]
  discoveredModels: string[]
  lastVerified: string
  lastRequested: string
  baseUrl: string
  requestCount24h: number
  errorCount24h: number
  latencyP95: number
  lastErrorClass?: string
  enabled?: boolean
  createdAt?: string
}

export interface AccessKey {
  id: string
  name: string
  prefix: string
  models: string[]
  allowedModels?: string[]
  budget: number | null
  used: number
  rpm: number
  concurrency: number
  lastUsed: string
  expiresAt: string | null
  status: AccessKeyStatus
  requestsThisMonth: number
}

export interface RequestRecord {
  id: string
  shortId: string
  createdAt: string
  model: string
  provider: Provider
  accessKey: string
  httpStatus: number
  status: RequestStatus
  inputTokens: number
  outputTokens: number
  cost: number
  ttft: number
  latency: number
  errorCode?: string
  errorMessage?: string
}

export interface TrendPoint {
  label: string
  requests: number
  tokens: number
  cost: number
}

export interface ToastMessage {
  id: number
  title: string
  description?: string
  tone?: 'success' | 'danger' | 'info'
}


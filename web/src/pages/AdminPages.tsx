import {
  ArrowClockwise,
  CaretLeft,
  CaretRight,
  ChatCircleDots,
  CheckCircle,
  Clock,
  Database,
  DownloadSimple,
  HardDrives,
  ListMagnifyingGlass,
  Plus,
  Pulse,
  ShieldCheck,
  Warning,
} from '@phosphor-icons/react'
import { useEffect, useMemo, useState } from 'react'
import {
  api,
  emptyAdminStats,
  type AdminAuditLog,
  type AdminRequestLog,
  type AdminServiceHealth,
  type AdminStats,
  type AdminUpstreamHealth,
  type AdminUser,
} from '../api'
import {
  Button,
  Card,
  EmptyState,
  Field,
  Modal,
  PageHeader,
  ProviderMark,
  SearchInput,
  Select,
  StatusDot,
  Switch,
  TextInput,
} from '../components/ui'
import { providerLabel } from '../data'
import type { ModelConnection, ModelOption, Provider } from '../types'

type Notify = (title: string, description?: string, tone?: 'success' | 'danger' | 'info') => void
type AdminModel = ModelOption & { enabled: boolean; upstreamId: string }
type ModelPricingDraft = { input: string; output: string; cachedInput: string }
type HealthAttentionItem = { id: string; tone: 'danger' | 'warning' | 'info'; title: string; detail: string }
type RequestOutcomeFilter = 'all' | 'success' | 'errors' | 'rate_limited' | 'canceled'
type RequestRange = '24h' | '7d' | '30d' | '90d'
const platformProviderIDPattern = /^[a-z][a-z0-9._-]{0,47}$/

function platformChannelServesModel(channel: ModelConnection, model: AdminModel) {
  return channel.provider === model.provider &&
    channel.enabled !== false &&
    channel.status === 'healthy' &&
    channel.enabledModels.includes(model.id)
}

function modelPricingDraft(model: AdminModel): ModelPricingDraft {
  return {
    input: String((model.inputPriceMicros ?? 0) / 1_000_000),
    output: String((model.outputPriceMicros ?? 0) / 1_000_000),
    cachedInput: String((model.cachedInputPriceMicros ?? 0) / 1_000_000),
  }
}

function priceMicros(value: string): number | null {
  if (!value.trim()) return 0
  const dollars = Number(value)
  if (!Number.isFinite(dollars) || dollars < 0 || dollars > 9_000_000) return null
  return Math.round(dollars * 1_000_000)
}

function compactPrice(value: number | undefined): string {
  const dollars = (value ?? 0) / 1_000_000
  if (dollars === 0) return '$0'
  if (dollars < 0.01) return `$${dollars.toFixed(4)}`
  return `$${dollars.toFixed(2)}`
}

function AdminModelPricingEditor({
  model,
  notify,
  onSaved,
}: {
  model: AdminModel
  notify: Notify
  onSaved: (model: AdminModel) => void
}) {
  const [draft, setDraft] = useState<ModelPricingDraft>(() => modelPricingDraft(model))
  const [saving, setSaving] = useState(false)
  const [editing, setEditing] = useState(false)

  useEffect(() => {
    setDraft(modelPricingDraft(model))
  }, [
    model.id,
    model.inputPriceMicros,
    model.outputPriceMicros,
    model.cachedInputPriceMicros,
    model.pricingConfigured,
  ])

  async function savePrice() {
    const input = priceMicros(draft.input)
    const output = priceMicros(draft.output)
    const cachedInput = priceMicros(draft.cachedInput)
    if (input === null || output === null || cachedInput === null) {
      notify('价格格式无效', '请输入 0 到 9,000,000 之间的美元单价。', 'danger')
      return
    }
    setSaving(true)
    try {
      const result = await api.adminUpdateModel(model.id, {
        input_price_micros: input,
        output_price_micros: output,
        cached_input_price_micros: cachedInput,
      })
      onSaved(result.model)
      setEditing(false)
      notify('价格已保存', model.label)
    } catch (err) {
      notify('价格保存失败', err instanceof Error ? err.message : '请稍后重试。', 'danger')
    } finally {
      setSaving(false)
    }
  }

  if (!editing) {
    return (
      <button
        type="button"
        className="model-price-summary"
        onClick={() => setEditing(true)}
        aria-label={`编辑 ${model.label} 价格`}
      >
        <span className="model-price-values">
          <strong>{compactPrice(model.inputPriceMicros)}</strong>
          <span>入 · {compactPrice(model.outputPriceMicros)} 出</span>
        </span>
        <span className={model.pricingConfigured ? 'price-state price-state--ready' : 'price-state'}>
          {model.pricingConfigured ? '已定价' : '待定价'}
        </span>
      </button>
    )
  }

  return (
    <div className="model-pricing-editor">
      <div className="model-pricing-fields">
        <label>
          <span>输入</span>
          <TextInput
            aria-label={`${model.label} 输入价格`}
            autoFocus
            inputMode="decimal"
            min="0"
            onChange={(event) => setDraft((current) => ({ ...current, input: event.target.value }))}
            step="0.000001"
            type="number"
            value={draft.input}
          />
        </label>
        <label>
          <span>输出</span>
          <TextInput
            aria-label={`${model.label} 输出价格`}
            inputMode="decimal"
            min="0"
            onChange={(event) => setDraft((current) => ({ ...current, output: event.target.value }))}
            step="0.000001"
            type="number"
            value={draft.output}
          />
        </label>
        <label>
          <span>缓存</span>
          <TextInput
            aria-label={`${model.label} 缓存输入价格`}
            inputMode="decimal"
            min="0"
            onChange={(event) =>
              setDraft((current) => ({ ...current, cachedInput: event.target.value }))
            }
            step="0.000001"
            type="number"
            value={draft.cachedInput}
          />
        </label>
      </div>
      <div className="model-pricing-footer">
        <span>USD / 1M</span>
        <div className="model-pricing-actions">
          <Button size="sm" variant="ghost" onClick={() => setEditing(false)}>
            取消
          </Button>
          <Button size="sm" variant="primary" loading={saving} onClick={() => void savePrice()}>
            保存
          </Button>
        </div>
      </div>
    </div>
  )
}

const emptyStats = emptyAdminStats

export function AdminUsersPage({ notify, currentUserId }: { notify: Notify; currentUserId: string }) {
  const [search, setSearch] = useState('')
  const [users, setUsers] = useState<AdminUser[]>([])
  const [stats, setStats] = useState<AdminStats>(emptyStats)
  const [loading, setLoading] = useState(true)
  const [busyUser, setBusyUser] = useState<string | null>(null)
  const [roleChange, setRoleChange] = useState<{ user: AdminUser; enabled: boolean } | null>(null)

  async function load(query = search) {
    setLoading(true)
    try {
      const result = await api.adminUsers(query)
      setUsers(result.data)
      setStats(result.stats ?? emptyStats)
    } catch (err) {
      notify('用户数据加载失败', err instanceof Error ? err.message : '请稍后重试。', 'danger')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    const timer = window.setTimeout(() => void load(search), search ? 250 : 0)
    return () => window.clearTimeout(timer)
  }, [search])

  async function toggleUser(user: AdminUser) {
    const suspend = user.status !== 'suspended'
    setBusyUser(user.id)
    try {
      if (suspend) await api.adminSuspendUser(user.id)
      else await api.adminRestoreUser(user.id)
      await load(search)
      notify(
        suspend ? '用户已停用' : '用户已恢复',
        `${user.displayName || user.email} 的状态已更新。`,
        suspend ? 'info' : 'success',
      )
    } catch (err) {
      notify('用户状态更新失败', err instanceof Error ? err.message : '请稍后重试。', 'danger')
    } finally {
      setBusyUser(null)
    }
  }

  async function toggleExternalAccessKeys(user: AdminUser) {
    setBusyUser(user.id)
    try {
      await api.adminSetExternalAccessKeys(user.id, !user.externalAccessKeysEnabled)
      await load(search)
      notify(
        user.externalAccessKeysEnabled ? '外部访问密钥已关闭' : '外部访问密钥已开放',
        user.externalAccessKeysEnabled
          ? `${user.displayName || user.email} 只能通过 Syntropy App 使用平台模型。`
          : `${user.displayName || user.email} 现在可以创建并使用外部访问密钥。`,
        user.externalAccessKeysEnabled ? 'info' : 'success',
      )
    } catch (err) {
      notify('访问密钥权限更新失败', err instanceof Error ? err.message : '请稍后重试。', 'danger')
    } finally {
      setBusyUser(null)
    }
  }

  async function changePlatformAdmin() {
    if (!roleChange) return
    const { user, enabled } = roleChange
    setBusyUser(user.id)
    try {
      await api.adminSetPlatformAdmin(user.id, enabled)
      await load(search)
      setRoleChange(null)
      notify(
        enabled ? '已设为平台管理员' : '已移除管理员权限',
        `${user.displayName || user.email} 将${enabled ? '可以访问管理控制台。' : '恢复为普通用户权限。'}`,
        enabled ? 'success' : 'info',
      )
    } catch (err) {
      notify('管理员权限更新失败', err instanceof Error ? err.message : '请稍后重试。', 'danger')
    } finally {
      setBusyUser(null)
    }
  }

  return (
    <div className="page-stack">
      <PageHeader
        title="用户"
        description="查看账户状态与最近 30 天的请求、Token 和费用。"
        actions={
          <Button variant="secondary" icon={ArrowClockwise} loading={loading} onClick={() => void load()}>
            刷新
          </Button>
        }
      />

      <div className="summary-strip" aria-label="用户概览">
        <div><span>用户总数</span><strong>{stats.users.toLocaleString('zh-CN')}</strong></div>
        <div><span>正常用户</span><strong className="text-success">{stats.active_users.toLocaleString('zh-CN')}</strong></div>
        <div><span>24 小时请求</span><strong>{formatCompactNumber(stats.requests_24h)}</strong></div>
        <div><span>24 小时错误</span><strong className={stats.errors_24h > 0 ? 'text-warning' : undefined}>{formatCompactNumber(stats.errors_24h)}</strong></div>
      </div>

      <Card className="table-card">
        <div className="table-toolbar">
          <SearchInput value={search} onChange={setSearch} placeholder="搜索姓名或邮箱" label="搜索用户" />
          <StatusDot tone="info">{users.length} 个已加载账户</StatusDot>
        </div>
        {users.length === 0 && !loading ? (
          <EmptyState icon={ShieldCheck} title="没有匹配的用户" description="调整搜索条件后重试。" />
        ) : (
          <div className="table-wrap">
            <table className="data-table responsive-table admin-users-table">
              <thead>
                <tr>
                  <th>用户</th>
                  <th>账户</th>
                  <th>30 天请求</th>
                  <th>30 天 Token</th>
                  <th>30 天费用</th>
                  <th>最近请求</th>
                  <th>操作</th>
                </tr>
              </thead>
              <tbody>
                {users.map((user) => {
                  const usage = user.usage
                  const requests = usage?.requests ?? 0
                  const errors = usage?.errors ?? 0
                  const tokens = (usage?.input_tokens ?? 0) + (usage?.output_tokens ?? 0)
                  return (
                    <tr key={user.id}>
                      <td data-label="用户">
                        <div className="user-cell">
                          <span className="avatar avatar--small">{(user.displayName || user.email).slice(0, 1)}</span>
                          <div>
                            <strong>{user.displayName || '未命名用户'}</strong>
                            <span>{user.email}</span>
                            <span className="mono" title={user.id}>{user.id}</span>
                          </div>
                        </div>
                      </td>
                      <td data-label="账户">
                        <div className="user-account-state">
                          <UserStatus status={user.status} />
                          <span className="tag">{user.isPlatformAdmin ? '平台管理员' : '用户'}</span>
                          <div className="user-permission-controls">
                            <div className="user-permission-row">
                              <span>管理员权限</span>
                              <Switch
                                checked={user.isPlatformAdmin}
                                disabled={
                                  busyUser === user.id ||
                                  user.id === currentUserId ||
                                  user.status !== 'active'
                                }
                                label={`${user.isPlatformAdmin ? '移除' : '授予'} ${user.displayName || user.email} 的管理员权限`}
                                onChange={(enabled) => setRoleChange({ user, enabled })}
                              />
                            </div>
                            <div className="user-permission-row">
                              <span>外部密钥</span>
                              <Switch
                                checked={user.externalAccessKeysEnabled}
                                disabled={busyUser === user.id || user.status === 'deleted'}
                                label="允许外部访问密钥"
                                onChange={() => void toggleExternalAccessKeys(user)}
                              />
                            </div>
                          </div>
                        </div>
                      </td>
                      <td data-label="30 天请求">
                        <div className="stacked-cell">
                          <strong>{requests ? formatNumber(requests) : '—'}</strong>
                          <span className={errors ? 'text-danger' : undefined}>
                            {errors ? `${formatNumber(errors)} 个错误` : requests ? '无错误' : '暂无请求'}
                          </span>
                        </div>
                      </td>
                      <td data-label="30 天 Token">
                        <div className="stacked-cell">
                          <span>{tokens ? formatCompactNumber(tokens) : '—'}</span>
                          <span>
                            {tokens
                              ? `入 ${formatCompactNumber(usage?.input_tokens ?? 0)} · 出 ${formatCompactNumber(usage?.output_tokens ?? 0)}`
                              : '暂无用量'}
                          </span>
                        </div>
                      </td>
                      <td data-label="30 天费用">
                        <strong>{usage ? formatMicros(usage.cost_micros) : '—'}</strong>
                      </td>
                      <td data-label="最近请求">
                        {usage?.last_request_at ? formatDate(usage.last_request_at) : '—'}
                      </td>
                      <td data-label="操作">
                        <Button
                          variant="ghost"
                          size="sm"
                          loading={busyUser === user.id}
                          disabled={user.isPlatformAdmin || user.status === 'pending' || user.status === 'deleted'}
                          onClick={() => void toggleUser(user)}
                        >
                          {user.status === 'suspended' ? '恢复' : '停用'}
                        </Button>
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        )}
      </Card>
      <Modal
        open={roleChange !== null}
        title={roleChange?.enabled ? '授予管理员权限' : '移除管理员权限'}
        description={roleChange ? `${roleChange.user.displayName || roleChange.user.email} · ${roleChange.user.email}` : ''}
        onClose={() => {
          if (!busyUser) setRoleChange(null)
        }}
        footer={
          <>
            <Button variant="ghost" disabled={Boolean(busyUser)} onClick={() => setRoleChange(null)}>
              取消
            </Button>
            <Button
              variant={roleChange?.enabled ? 'primary' : 'danger'}
              loading={Boolean(busyUser)}
              onClick={() => void changePlatformAdmin()}
            >
              {roleChange?.enabled ? '确认授予' : '确认移除'}
            </Button>
          </>
        }
      >
        <p className="field-hint">
          {roleChange?.enabled
            ? '该用户将可以访问用户、用量、模型渠道、反馈、系统状态和日志管理页面。'
            : '该用户将立即失去全部平台管理权限，普通工作区数据不会受影响。'}
        </p>
      </Modal>
    </div>
  )
}
export function AdminModelsPage({ notify }: { notify: Notify }) {
  const [models, setModels] = useState<AdminModel[]>([])
  const [channels, setChannels] = useState<ModelConnection[]>([])
  const [loading, setLoading] = useState(true)
  const [busyModel, setBusyModel] = useState<string | null>(null)
  const [busyChannel, setBusyChannel] = useState<string | null>(null)
  const [creatingChannel, setCreatingChannel] = useState(false)
  const [customChannelProvider, setCustomChannelProvider] = useState(false)
  const [channelModalOpen, setChannelModalOpen] = useState(false)
  const [chatgptLogin, setChatgptLogin] = useState<{ id: string; userCode: string; verificationUri: string; interval: number } | null>(null)
  const [chatgptBusy, setChatgptBusy] = useState(false)
  const [chatgptError, setChatgptError] = useState('')
  const [chatgptReauthID, setChatgptReauthID] = useState<string | null>(null)
  const [routingChannel, setRoutingChannel] = useState<ModelConnection | null>(null)
  const [routingDraft, setRoutingDraft] = useState({ priority: '0', weight: '1' })
  const [savingRouting, setSavingRouting] = useState(false)
  const [modelSearch, setModelSearch] = useState('')
  const [providerFilter, setProviderFilter] = useState<'all' | Provider>('all')
  const [visibilityFilter, setVisibilityFilter] = useState<'all' | 'public' | 'unpriced' | 'disabled'>('all')
  const [page, setPage] = useState(1)
  const [channelForm, setChannelForm] = useState({
    provider: 'deepseek' as Provider,
    label: '平台 DeepSeek',
    base_url: 'https://api.deepseek.com/v1',
    api_key: '',
    priority: '0',
    weight: '1',
  })
  const pageSize = 20

  async function load() {
    setLoading(true)
    try {
      const [modelResult, channelResult] = await Promise.all([
        api.adminModels(),
        api.adminPlatformConnections(),
      ])
      setModels(modelResult.data)
      setChannels(channelResult.data)
    } catch (err) {
      notify('模型目录加载失败', err instanceof Error ? err.message : '请稍后重试。', 'danger')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => { void load() }, [])

  useEffect(() => {
    if (!channelModalOpen || !chatgptLogin) return
    let cancelled = false
    let timer: number | undefined
    const poll = async () => {
      try {
        const result = await api.chatGPTLoginStatus(chatgptLogin.id)
        if (cancelled) return
        if (result.status === 'complete' && result.connection) {
          setChatgptLogin(null)
          setChatgptReauthID(null)
          setChannelModalOpen(false)
          await load()
          notify(chatgptReauthID ? 'ChatGPT 平台渠道已重新授权' : 'ChatGPT 平台渠道已接入', result.connection.name)
          return
        }
        if (result.status === 'expired') {
          setChatgptLogin(null)
          setChatgptError('授权码已过期，请重新发起授权。')
          return
        }
        timer = window.setTimeout(poll, chatgptLogin.interval * 1000)
      } catch (err) {
        if (cancelled) return
        setChatgptError(err instanceof Error ? err.message : '等待 ChatGPT 授权失败。')
        timer = window.setTimeout(poll, chatgptLogin.interval * 1000)
      }
    }
    timer = window.setTimeout(poll, chatgptLogin.interval * 1000)
    return () => {
      cancelled = true
      if (timer) window.clearTimeout(timer)
    }
  }, [channelModalOpen, chatgptLogin, chatgptReauthID])

  const filteredModels = useMemo(() => {
    const query = modelSearch.trim().toLowerCase()
    return [...models]
      .filter((model) => {
        if (providerFilter !== 'all' && model.provider !== providerFilter) return false
        if (visibilityFilter === 'public' && !(model.enabled && channels.some((channel) => platformChannelServesModel(channel, model)))) return false
        if (visibilityFilter === 'unpriced' && model.pricingConfigured) return false
        if (visibilityFilter === 'disabled' && model.enabled) return false
        if (!query) return true
        return `${model.label} ${model.id} ${model.upstreamId} ${model.provider}`.toLowerCase().includes(query)
      })
      .sort((left, right) => {
        if (left.pricingConfigured !== right.pricingConfigured) return left.pricingConfigured ? -1 : 1
        if (left.enabled !== right.enabled) return left.enabled ? -1 : 1
        return left.label.localeCompare(right.label, 'zh-CN')
      })
  }, [modelSearch, models, providerFilter, visibilityFilter])

  const providerOptions = useMemo(
    () => Array.from(new Set(models.map((model) => model.provider)))
      .sort((left, right) => providerLabel(left).localeCompare(providerLabel(right), 'zh-CN')),
    [models],
  )

  const pageCount = Math.max(1, Math.ceil(filteredModels.length / pageSize))
  const currentPage = Math.min(page, pageCount)
  const pageModels = filteredModels.slice((currentPage - 1) * pageSize, currentPage * pageSize)
  const publicModelCount = models.filter((model) =>
    model.enabled && channels.some((channel) => platformChannelServesModel(channel, model)),
  ).length

  useEffect(() => {
    setPage(1)
  }, [modelSearch, providerFilter, visibilityFilter, channels])

  function openChannelModal() {
    setCustomChannelProvider(false)
    setChatgptLogin(null)
    setChatgptError('')
    setChatgptReauthID(null)
    setChannelForm({
      provider: 'deepseek',
      label: '平台 DeepSeek',
      base_url: 'https://api.deepseek.com/v1',
      api_key: '',
      priority: '0',
      weight: '1',
    })
    setChannelModalOpen(true)
  }

  async function startChatGPTChannelLogin(connectionID?: string) {
    setChatgptBusy(true)
    setChatgptError('')
    try {
      const result = connectionID ? await api.startChatGPTLogin(connectionID) : await api.startAdminChatGPTLogin()
      setChatgptLogin({
        id: result.login_id,
        userCode: result.user_code,
        verificationUri: result.verification_uri,
        interval: Math.max(2, result.interval || 5),
      })
      window.open(result.verification_uri, '_blank', 'noopener,noreferrer')
    } catch (err) {
      setChatgptError(err instanceof Error ? err.message : '无法启动 ChatGPT 授权。')
    } finally {
      setChatgptBusy(false)
    }
  }

  function reauthorizePlatformChannel(channel: ModelConnection) {
    setCustomChannelProvider(false)
    setChatgptLogin(null)
    setChatgptError('')
    setChatgptReauthID(channel.id)
    setChannelForm({
      provider: 'chatgpt',
      label: channel.name,
      base_url: 'https://chatgpt.com/backend-api',
      api_key: '',
      priority: String(channel.routingPriority ?? 0),
      weight: String(channel.routingWeight ?? 1),
    })
    setChannelModalOpen(true)
    void startChatGPTChannelLogin(channel.id)
  }

  async function createPlatformChannel() {
    if (!channelForm.api_key.trim() || !channelForm.base_url.trim() || !channelForm.label.trim()) {
      notify('请补全渠道信息', undefined, 'danger')
      return
    }
    const provider = channelForm.provider.trim().toLowerCase()
    if (!platformProviderIDPattern.test(provider)) {
      notify('Provider ID 格式无效', '必须以小写字母开头，仅使用小写字母、数字、点、下划线和短横线。', 'danger')
      return
    }
    const priority = Number(channelForm.priority)
    const weight = Number(channelForm.weight)
    if (!Number.isInteger(priority) || priority < 0 || priority > 1000) {
      notify('优先级格式无效', '请输入 0 到 1000 之间的整数。', 'danger')
      return
    }
    if (!Number.isInteger(weight) || weight < 1 || weight > 100) {
      notify('权重格式无效', '请输入 1 到 100 之间的整数。', 'danger')
      return
    }
    setCreatingChannel(true)
    try {
      await api.adminCreatePlatformConnection({
        provider,
        label: channelForm.label,
        base_url: channelForm.base_url,
        api_key: channelForm.api_key,
        priority,
        weight,
      })
      setChannelForm((current) => ({ ...current, api_key: '' }))
      setChannelModalOpen(false)
      await load()
      notify('渠道已接入')
    } catch (err) {
      notify('渠道接入失败', err instanceof Error ? err.message : '请检查上游凭据。', 'danger')
    } finally {
      setCreatingChannel(false)
    }
  }

  function openRouting(channel: ModelConnection) {
    setRoutingChannel(channel)
    setRoutingDraft({
      priority: String(channel.routingPriority ?? 0),
      weight: String(channel.routingWeight ?? 1),
    })
  }

  async function saveRouting() {
    if (!routingChannel) return
    const priority = Number(routingDraft.priority)
    const weight = Number(routingDraft.weight)
    if (!Number.isInteger(priority) || priority < 0 || priority > 1000) {
      notify('优先级格式无效', '请输入 0 到 1000 之间的整数。', 'danger')
      return
    }
    if (!Number.isInteger(weight) || weight < 1 || weight > 100) {
      notify('权重格式无效', '请输入 1 到 100 之间的整数。', 'danger')
      return
    }
    setSavingRouting(true)
    try {
      await api.adminUpdatePlatformRouting(routingChannel.id, priority, weight)
      setRoutingChannel(null)
      await load()
      notify('路由策略已保存', `${routingChannel.name} · 优先级 ${priority} · 权重 ${weight}`)
    } catch (err) {
      notify('路由策略保存失败', err instanceof Error ? err.message : '请稍后重试。', 'danger')
    } finally {
      setSavingRouting(false)
    }
  }

  async function verifyPlatformChannel(channel: ModelConnection) {
    setBusyChannel(channel.id)
    try {
      await api.adminVerifyPlatformConnection(channel.id)
      await load()
      notify('渠道验证成功', channel.name)
    } catch (err) {
      notify('渠道验证失败', err instanceof Error ? err.message : '请检查上游地址和凭据。', 'danger')
    } finally {
      setBusyChannel(null)
    }
  }

  async function removePlatformChannel(channel: ModelConnection) {
    setBusyChannel(channel.id)
    try {
      await api.adminDeletePlatformConnection(channel.id)
      await load()
      notify('渠道已删除', channel.name, 'info')
    } catch (err) {
      notify('渠道删除失败', err instanceof Error ? err.message : '请稍后重试。', 'danger')
    } finally {
      setBusyChannel(null)
    }
  }

  async function toggleModel(model: AdminModel) {
    setBusyModel(model.id)
    try {
      await api.adminUpdateModel(model.id, { enabled: !model.enabled })
      setModels((items) => items.map((item) => item.id === model.id ? { ...item, enabled: !model.enabled } : item))
      notify(model.enabled ? '模型已停用' : '模型已启用', model.label)
    } catch (err) {
      notify('模型状态更新失败', err instanceof Error ? err.message : '请稍后重试。', 'danger')
    } finally {
      setBusyModel(null)
    }
  }

  function clearModelFilters() {
    setModelSearch('')
    setProviderFilter('all')
    setVisibilityFilter('all')
  }

  return (
    <div className="page-stack">
      <PageHeader
        title="模型与渠道"
        description="同一公开模型命中多个渠道时，优先使用高优先级分组，同组按权重分流。"
        actions={
          <>
            <Button variant="secondary" icon={ArrowClockwise} loading={loading} onClick={() => void load()}>
              刷新
            </Button>
            <Button variant="primary" icon={Plus} onClick={openChannelModal}>
              添加渠道
            </Button>
          </>
        }
      />

      <Card className="platform-channel-card">
        <div className="card-heading-row table-card-heading">
          <div>
            <h2>平台渠道</h2>
            <span>{channels.length} 个已接入</span>
          </div>
          <StatusDot tone={channels.length ? 'success' : 'warning'}>
            {channels.length ? '运行中' : '未配置'}
          </StatusDot>
        </div>
        <p className="routing-policy-note">只有已发现该模型的渠道参与路由；数字越大越优先。</p>
        {channels.length ? (
          <div className="platform-channel-list">
            {channels.map((channel) => (
              <div className="platform-channel-row" key={channel.id}>
                <ProviderMark provider={channel.provider} size="sm" />
                <div className="platform-channel-copy">
                  <strong>{channel.name}</strong>
                  <span>{channel.baseUrl}</span>
                </div>
                <div className="channel-meta">
                  <span className="channel-model-count">{channel.enabledModels.length} 模型</span>
                  <span className="channel-routing">P{channel.routingPriority ?? 0} · W{channel.routingWeight ?? 1}</span>
                </div>
                <span className="mono channel-key">{channel.maskedKey}</span>
                <StatusDot tone={channel.status === 'healthy' ? 'success' : channel.status === 'action-needed' ? 'warning' : 'info'}>
                  {channel.status === 'healthy' ? '可用' : channel.status === 'action-needed' ? '需检查' : '已停用'}
                </StatusDot>
                <div className="settings-inline-actions">
                  <Button
                    size="sm"
                    variant="ghost"
                    disabled={busyChannel === channel.id}
                    onClick={() => openRouting(channel)}
                  >
                    路由
                  </Button>
                  <Button
                    size="sm"
                    variant="ghost"
                    disabled={channel.authKind !== 'chatgpt' || busyChannel === channel.id}
                    onClick={() => reauthorizePlatformChannel(channel)}
                  >
                    重新授权
                  </Button>
                  <Button
                    size="sm"
                    variant="ghost"
                    loading={busyChannel === channel.id}
                    onClick={() => void verifyPlatformChannel(channel)}
                  >
                    验证
                  </Button>
                  <Button
                    size="sm"
                    variant="ghost"
                    disabled={busyChannel === channel.id}
                    onClick={() => void removePlatformChannel(channel)}
                  >
                    删除
                  </Button>
                </div>
              </div>
            ))}
          </div>
        ) : (
          <button type="button" className="channel-empty" onClick={openChannelModal}>
            <Plus size={18} weight="bold" aria-hidden="true" />
            <span>添加第一个平台渠道</span>
          </button>
        )}
      </Card>

      <Card className="table-card model-catalog-card">
        <div className="card-heading-row table-card-heading model-catalog-heading">
          <div>
            <h2>平台模型</h2>
            <span>{models.length} 个模型</span>
          </div>
          <StatusDot tone={publicModelCount ? 'success' : 'warning'}>
            {publicModelCount} 个公开
          </StatusDot>
        </div>
        <div className="table-toolbar model-table-toolbar">
          <SearchInput
            value={modelSearch}
            onChange={setModelSearch}
            placeholder="搜索模型名称或 ID"
            label="搜索平台模型"
          />
          <div className="toolbar-actions">
            <Select
              aria-label="按 Provider 筛选"
              value={providerFilter}
              onChange={(event) => setProviderFilter(event.target.value as typeof providerFilter)}
            >
              <option value="all">全部 Provider</option>
              {providerOptions.map((provider) => (
                <option value={provider} key={provider}>{providerLabel(provider)}</option>
              ))}
            </Select>
            <Select
              aria-label="按公开状态筛选"
              value={visibilityFilter}
              onChange={(event) => setVisibilityFilter(event.target.value as typeof visibilityFilter)}
            >
              <option value="all">全部状态</option>
              <option value="public">已公开</option>
              <option value="unpriced">待定价</option>
              <option value="disabled">已停用</option>
            </Select>
          </div>
        </div>

        {filteredModels.length === 0 ? (
          <EmptyState
            icon={Database}
            title={models.length ? '没有匹配的模型' : '模型目录为空'}
            description={models.length ? '调整筛选条件。' : '添加平台渠道后会读取上游模型。'}
            action={models.length ? <Button onClick={clearModelFilters}>清除筛选</Button> : undefined}
          />
        ) : (
          <>
            <div className="table-wrap">
              <table className="data-table responsive-table model-catalog-table">
                <thead>
                  <tr><th>模型</th><th>Provider</th><th>价格 / 1M</th><th>公开</th></tr>
                </thead>
                <tbody>
                  {pageModels.map((model) => {
                    const servingChannels = channels.filter((channel) => platformChannelServesModel(channel, model)).length
                    const publicModel = model.enabled && servingChannels > 0
                    return (
                      <tr key={model.id}>
                        <td data-label="模型">
                          <div className="model-catalog-main">
                            <div className="model-catalog-title">
                              <strong>{model.label}</strong>
                              <span className="mono">{model.id}</span>
                            </div>
                            <div className="model-catalog-meta">
                              <span>{model.context}</span>
                              {model.abilities.map((ability) => <span className="tag" key={ability}>{ability}</span>)}
                              <span className={servingChannels === 0 ? 'model-channel-count is-empty' : servingChannels > 1 ? 'model-channel-count is-pooled' : 'model-channel-count'}>
                                {servingChannels} 平台渠道
                              </span>
                            </div>
                          </div>
                        </td>
                        <td data-label="Provider">
                          <span className="provider-name-cell">
                            <ProviderMark provider={model.provider} size="sm" />
                            {providerLabel(model.provider)}
                          </span>
                        </td>
                        <td data-label="价格 / 1M">
                          <AdminModelPricingEditor
                            model={model}
                            notify={notify}
                            onSaved={(updated) =>
                              setModels((items) => items.map((item) => (item.id === updated.id ? updated : item)))
                            }
                          />
                        </td>
                        <td data-label="公开">
                          <div className="model-publication">
                            <Switch
                              checked={model.enabled}
                              onChange={() => void toggleModel(model)}
                              label={`启用 ${model.label}`}
                              disabled={busyModel === model.id}
                            />
                            <span className={publicModel ? 'text-success' : undefined}>
                              {publicModel ? '公开' : model.enabled ? '未公开' : '停用'}
                            </span>
                          </div>
                        </td>
                      </tr>
                    )
                  })}
                </tbody>
              </table>
            </div>
            <div className="table-pagination">
              <span>{filteredModels.length} 个模型 · 第 {currentPage} / {pageCount} 页</span>
              <div>
                <Button
                  size="sm"
                  variant="ghost"
                  icon={CaretLeft}
                  disabled={currentPage <= 1}
                  onClick={() => setPage((current) => Math.max(1, current - 1))}
                >
                  上一页
                </Button>
                <span className="page-number">{currentPage}</span>
                <Button
                  size="sm"
                  variant="ghost"
                  iconRight={CaretRight}
                  disabled={currentPage >= pageCount}
                  onClick={() => setPage((current) => Math.min(pageCount, current + 1))}
                >
                  下一页
                </Button>
              </div>
            </div>
          </>
        )}
      </Card>

      <Modal
        open={channelModalOpen}
        title="添加平台渠道"
        onClose={() => setChannelModalOpen(false)}
        dismissible={!creatingChannel}
        footer={
          <>
            <Button onClick={() => setChannelModalOpen(false)} disabled={creatingChannel}>取消</Button>
            <Button
              variant="primary"
              loading={customChannelProvider ? creatingChannel : channelForm.provider === 'chatgpt' ? chatgptBusy : creatingChannel}
              disabled={channelForm.provider === 'chatgpt' && Boolean(chatgptLogin)}
              onClick={() => void (channelForm.provider === 'chatgpt' ? startChatGPTChannelLogin(chatgptReauthID ?? undefined) : createPlatformChannel())}
            >
              {channelForm.provider === 'chatgpt' ? (chatgptLogin ? '等待账号授权' : '授权并添加') : '验证并添加'}
            </Button>
          </>
        }
      >
        <div className="modal-form channel-modal-form">
          <Field label="Provider" htmlFor="platform-provider">
            <Select
              id="platform-provider"
              value={customChannelProvider ? '__custom__' : channelForm.provider}
              onChange={(event) => {
                const selected = event.target.value
                if (selected === '__custom__') {
                  setCustomChannelProvider(true)
                  setChatgptLogin(null)
                  setChatgptError('')
                  setChatgptReauthID(null)
                  setChannelForm((current) => ({
                    ...current,
                    provider: '',
                    label: '平台自定义上游',
                    base_url: '',
                  }))
                  return
                }
                const provider = selected as Provider
                setCustomChannelProvider(false)
                setChatgptLogin(null)
                setChatgptError('')
                setChatgptReauthID(null)
                setChannelForm((current) => ({
                  ...current,
                  provider,
                  label: provider === 'deepseek' ? '平台 DeepSeek' : provider === 'chatgpt' ? '平台 ChatGPT 订阅' : '平台 OpenAI',
                  base_url: provider === 'deepseek'
                    ? 'https://api.deepseek.com/v1'
                    : provider === 'chatgpt' ? 'https://chatgpt.com/backend-api' : 'https://api.openai.com/v1',
                  api_key: '',
                }))
              }}
            >
              <option value="deepseek">DeepSeek</option>
              <option value="openai">OpenAI</option>
              <option value="chatgpt">ChatGPT 订阅账号</option>
              <option value="__custom__">自定义 OpenAI 兼容上游</option>
            </Select>
          </Field>
          {customChannelProvider && (
            <Field label="Provider ID" htmlFor="platform-provider-id" hint="作为公开模型 ID 前缀，例如 qax 或 my-relay。">
              <TextInput
                id="platform-provider-id"
                value={channelForm.provider}
                onChange={(event) => setChannelForm((current) => ({ ...current, provider: event.target.value }))}
                placeholder="my-provider"
                spellCheck={false}
              />
            </Field>
          )}
          <Field label="渠道名称" htmlFor="platform-label">
            <TextInput
              id="platform-label"
              value={channelForm.label}
              onChange={(event) => setChannelForm((current) => ({ ...current, label: event.target.value }))}
            />
          </Field>
          <Field label="Base URL" htmlFor="platform-base-url">
            <TextInput
              id="platform-base-url"
              value={channelForm.base_url}
              onChange={(event) => setChannelForm((current) => ({ ...current, base_url: event.target.value }))}
              spellCheck={false}
            />
          </Field>
          {channelForm.provider === 'chatgpt' ? (
            <div className="inline-alert inline-alert--info" role="status">
              <ShieldCheck size={17} weight="duotone" aria-hidden="true" />
              <div>
                <strong>ChatGPT 账号授权</strong>
                <p>浏览器会打开 ChatGPT 授权页。授权完成后会创建平台渠道，该账号的上游额度由所有使用此渠道的请求共享。</p>
                {chatgptLogin && (
                  <p className="mono">
                    验证码：{chatgptLogin.userCode} ·{' '}
                    <a href={chatgptLogin.verificationUri} target="_blank" rel="noreferrer">打开授权页面</a>
                  </p>
                )}
                {chatgptError && <p>{chatgptError}</p>}
              </div>
            </div>
          ) : (
            <Field label="API Key" htmlFor="platform-api-key">
              <TextInput
                id="platform-api-key"
                type="password"
                autoComplete="off"
                placeholder="sk-…"
                value={channelForm.api_key}
                onChange={(event) => setChannelForm((current) => ({ ...current, api_key: event.target.value }))}
              />
            </Field>
          )}
          <Field label="路由优先级" htmlFor="platform-priority" hint="0–1000，数字越大越优先">
            <TextInput
              id="platform-priority"
              type="number"
              inputMode="numeric"
              min="0"
              max="1000"
              step="1"
              value={channelForm.priority}
              onChange={(event) => setChannelForm((current) => ({ ...current, priority: event.target.value }))}
            />
          </Field>
          <Field label="渠道权重" htmlFor="platform-weight" hint="1–100，同级渠道按权重分流">
            <TextInput
              id="platform-weight"
              type="number"
              inputMode="numeric"
              min="1"
              max="100"
              step="1"
              value={channelForm.weight}
              onChange={(event) => setChannelForm((current) => ({ ...current, weight: event.target.value }))}
            />
          </Field>
        </div>
      </Modal>

      <Modal
        open={Boolean(routingChannel)}
        title="渠道路由策略"
        description={routingChannel ? routingChannel.name : undefined}
        onClose={() => setRoutingChannel(null)}
        dismissible={!savingRouting}
        width={540}
        footer={
          <>
            <Button onClick={() => setRoutingChannel(null)} disabled={savingRouting}>取消</Button>
            <Button variant="primary" loading={savingRouting} onClick={() => void saveRouting()}>保存策略</Button>
          </>
        }
      >
        {routingChannel && (
          <div className="routing-form">
            <div className="routing-form-channel">
              <ProviderMark provider={routingChannel.provider} size="sm" />
              <div>
                <strong>{routingChannel.name}</strong>
                <span>{routingChannel.baseUrl}</span>
              </div>
            </div>
            <div className="routing-field-grid">
              <Field label="优先级" htmlFor="channel-routing-priority" hint="0–1000">
                <TextInput
                  id="channel-routing-priority"
                  type="number"
                  inputMode="numeric"
                  min="0"
                  max="1000"
                  step="1"
                  value={routingDraft.priority}
                  onChange={(event) => setRoutingDraft((current) => ({ ...current, priority: event.target.value }))}
                />
              </Field>
              <Field label="权重" htmlFor="channel-routing-weight" hint="1–100">
                <TextInput
                  id="channel-routing-weight"
                  type="number"
                  inputMode="numeric"
                  min="1"
                  max="100"
                  step="1"
                  value={routingDraft.weight}
                  onChange={(event) => setRoutingDraft((current) => ({ ...current, weight: event.target.value }))}
                />
              </Field>
            </div>
            <div className="routing-help">
              <strong>如何选择渠道</strong>
              <p>请求先进入优先级最高的渠道组，同组内按权重随机分流。只有已发现该公开模型且状态可用的渠道参与选择。</p>
            </div>
          </div>
        )}
      </Modal>
    </div>
  )
}

export function AdminHealthPage({
  notify,
  navigate,
}: {
  notify: Notify
  navigate: (path: string) => void
}) {
  const [services, setServices] = useState<AdminServiceHealth[]>([])
  const [upstreams, setUpstreams] = useState<AdminUpstreamHealth[]>([])
  const [stats, setStats] = useState<AdminStats>(emptyStats)
  const [status, setStatus] = useState('unknown')
  const [loading, setLoading] = useState(true)
  const [checkingAll, setCheckingAll] = useState(false)
  const [verifyingUpstream, setVerifyingUpstream] = useState<string | null>(null)
  const [updatedAt, setUpdatedAt] = useState<Date | null>(null)

  async function load() {
    setLoading(true)
    try {
      const result = await api.adminHealth()
      setServices(result.services ?? [])
      setUpstreams(result.upstreams ?? [])
      setStats(result.stats ?? emptyStats)
      setStatus(result.status)
      setUpdatedAt(result.checked_at ? new Date(result.checked_at) : new Date())
    } catch (err) {
      setStatus('unavailable')
      notify('系统状态读取失败', err instanceof Error ? err.message : '控制面 API 无法访问。', 'danger')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => { void load() }, [])

  const serviceCards: AdminServiceHealth[] = [
    { name: 'Console API', status: status === 'unavailable' ? 'unavailable' : 'operational' },
    ...services,
  ]
  const operationalServices = serviceCards.filter((service) => service.status === 'operational').length
  const healthyUpstreams = upstreams.filter((upstream) => upstream.enabled && upstream.status === 'healthy').length
  const successRate = stats.requests_24h ? Math.round((stats.successes_24h / stats.requests_24h) * 100) : 0
  const errorRate = stats.requests_24h ? Math.round((stats.errors_24h / stats.requests_24h) * 100) : 0
  const totalTokens = stats.input_tokens_24h + stats.output_tokens_24h
  const statusCopy = healthStatusCopy(status)

  const attentionItems = useMemo(() => {
    const items: HealthAttentionItem[] = []
    const now = Date.now()
    for (const service of services) {
      if (service.status === 'unavailable') {
        items.push({
          id: `service-${service.name}`,
          tone: 'danger',
          title: `${service.name} 不可用`,
          detail: '依赖探针失败，相关能力可能暂时不可用。',
        })
      } else if (service.status === 'not_configured') {
        items.push({
          id: `service-${service.name}`,
          tone: 'warning',
          title: `${service.name} 尚未配置`,
          detail: '依赖未接入，对应的限流或服务能力可能未生效。',
        })
      }
    }
    for (const upstream of upstreams) {
      if (!upstream.enabled || upstream.status === 'disabled') continue
      if (upstream.status === 'action-needed') {
        items.push({
          id: `upstream-${upstream.id}`,
          tone: 'danger',
          title: `${upstream.name} 验证未通过`,
          detail: upstream.last_error_class
            ? `${providerLabel(upstream.provider)} · ${providerErrorLabel(upstream.last_error_class)}`
            : '请检查上游地址和凭据，然后重新验证。',
        })
        continue
      }
      if (!upstream.last_verified_at) {
        items.push({
          id: `verified-${upstream.id}`,
          tone: 'warning',
          title: `${upstream.name} 尚未验证`,
          detail: '该渠道没有可用的最近验证记录。',
        })
        continue
      }
      const verifiedAt = new Date(upstream.last_verified_at).getTime()
      if (Number.isFinite(verifiedAt) && now - verifiedAt > 24 * 60 * 60 * 1000) {
        items.push({
          id: `verified-${upstream.id}`,
          tone: 'warning',
          title: `${upstream.name} 超过 24 小时未验证`,
          detail: '建议重新验证凭据与模型目录，确认渠道仍然可用。',
        })
      }
    }
    if (stats.requests_24h >= 10 && successRate < 95) {
      items.push({
        id: 'request-success-rate',
        tone: successRate < 80 ? 'danger' : 'warning',
        title: '24 小时成功率低于 95%',
        detail: `当前 ${successRate}% · ${formatNumber(stats.errors_24h)} 个错误请求。`,
      })
    }
    if (upstreams.length === 0) {
      items.push({
        id: 'no-upstreams',
        tone: 'info',
        title: '尚未配置平台渠道',
        detail: '平台模型暂时无法通过公共渠道对外提供服务。',
      })
    }
    return items
  }, [services, stats.errors_24h, stats.requests_24h, successRate, upstreams])

  async function verifyUpstream(upstream: AdminUpstreamHealth) {
    if (!upstream.enabled || upstream.status === 'disabled') return
    setVerifyingUpstream(upstream.id)
    try {
      await api.adminVerifyPlatformConnection(upstream.id)
      await load()
      notify('渠道验证成功', `${upstream.name} 的凭据和模型目录可正常读取。`)
    } catch (err) {
      await load()
      notify('渠道验证失败', err instanceof Error ? err.message : '请检查上游地址和凭据。', 'danger')
    } finally {
      setVerifyingUpstream(null)
    }
  }

  async function verifyAllUpstreams() {
    const verifiable = upstreams.filter((upstream) => upstream.enabled && upstream.status !== 'disabled')
    if (verifiable.length === 0) {
      notify('没有可检测的渠道', '请先启用平台渠道，再执行健康检查。', 'info')
      return
    }
    setCheckingAll(true)
    let succeeded = 0
    let failed = 0
    for (const upstream of verifiable) {
      setVerifyingUpstream(upstream.id)
      try {
        await api.adminVerifyPlatformConnection(upstream.id)
        succeeded++
      } catch {
        failed++
      }
    }
    setVerifyingUpstream(null)
    await load()
    setCheckingAll(false)
    if (failed === 0) {
      notify('渠道健康检查完成', `${succeeded} 个渠道均验证通过。`)
    } else {
      notify('渠道健康检查完成', `${succeeded} 个通过，${failed} 个需要处理。`, failed === verifiable.length ? 'danger' : 'info')
    }
  }

  return (
    <div className="page-stack">
      <PageHeader
        title="系统状态"
        description="核对核心依赖、平台渠道与最近 24 小时调用质量，并从异常直接进入复核。"
        actions={
          <>
            <Button variant="secondary" icon={ArrowClockwise} loading={loading} onClick={() => void load()}>
              刷新
            </Button>
            <Button
              variant="primary"
              icon={Pulse}
              loading={checkingAll}
              disabled={!upstreams.some((upstream) => upstream.enabled && upstream.status !== 'disabled') || verifyingUpstream !== null}
              onClick={() => void verifyAllUpstreams()}
            >
              检查全部渠道
            </Button>
          </>
        }
      />

      <section className={`health-hero health-hero--${status}`} aria-label="系统运行概况">
        <div className="health-hero-main">
          <span className="health-hero-icon">{status === 'ok' ? <CheckCircle size={25} weight="duotone" /> : <Pulse size={25} weight="duotone" />}</span>
          <div>
            <span className="page-eyebrow">运行态势</span>
            <h2>{statusCopy.title}</h2>
            <p>{statusCopy.description}</p>
          </div>
        </div>
        <div className="health-hero-stats">
          <div><span>服务探针</span><strong>{operationalServices}<small> / {serviceCards.length}</small></strong><small>运行正常</small></div>
          <div><span>平台渠道</span><strong>{healthyUpstreams}<small> / {upstreams.length}</small></strong><small>健康可用</small></div>
          <div><span>24h 成功率</span><strong>{stats.requests_24h ? `${successRate}%` : '—'}</strong><small>{stats.errors_24h ? `${errorRate}% 错误` : '暂无错误'}</small></div>
          <div><span>待关注</span><strong className={attentionItems.length ? 'text-warning' : 'text-success'}>{attentionItems.length}</strong><small>{attentionItems.length ? '项异常或提醒' : '状态稳定'}</small></div>
        </div>
        <div className="health-hero-foot">
          <StatusDot tone={status === 'ok' ? 'success' : status === 'degraded' ? 'warning' : 'danger'}>
            {status === 'unknown' ? '等待首次检查' : status === 'unavailable' ? '控制面不可访问' : `Health API · ${status}`}
          </StatusDot>
          <span>{updatedAt ? `检查于 ${updatedAt.toLocaleString('zh-CN', { hour12: false })}` : '尚未完成检查'}</span>
        </div>
      </section>

      <div className="health-ops-grid">
        <Card className="health-ops-card">
          <div className="card-heading-row health-panel-heading">
            <div>
              <h2>核心服务</h2>
              <p>每次刷新都会执行依赖探针，并记录本轮响应时间。</p>
            </div>
            <StatusDot tone={operationalServices === serviceCards.length ? 'success' : 'warning'}>
              {operationalServices} / {serviceCards.length} 正常
            </StatusDot>
          </div>
          <div className="health-service-list">
            {serviceCards.map((service) => {
              const operational = service.status === 'operational'
              const Icon = service.name.includes('PostgreSQL') ? Database : service.name.includes('Redis') ? HardDrives : service.name.includes('Bifrost') ? ShieldCheck : service.name.includes('注册表') ? ListMagnifyingGlass : Pulse
              return (
                <div className="health-service-row" key={service.name}>
                  <span className={`service-icon service-icon--${operational ? 'success' : service.status === 'not_configured' ? 'warning' : 'danger'}`}>
                    <Icon size={19} weight="duotone" />
                  </span>
                  <div className="health-service-copy">
                    <strong>{service.name}</strong>
                    <span>{service.status === 'operational' ? '依赖可访问' : service.status === 'not_configured' ? '尚未接入' : '探针未通过'}</span>
                  </div>
                  <span className="health-service-latency mono">
                    {service.latency_ms == null ? '本地' : `${formatNumber(service.latency_ms)} ms`}
                  </span>
                  <StatusDot tone={operational ? 'success' : service.status === 'not_configured' ? 'warning' : 'danger'}>
                    {operational ? '正常' : service.status === 'not_configured' ? '未配置' : '不可用'}
                  </StatusDot>
                </div>
              )
            })}
          </div>
        </Card>

        <Card className="health-ops-card health-attention-card">
          <div className="card-heading-row health-panel-heading">
            <div>
              <h2>需要关注</h2>
              <p>按当前探针、渠道验证和 24 小时调用质量汇总。</p>
            </div>
            <span className={attentionItems.length ? 'health-attention-count is-active' : 'health-attention-count'}>{attentionItems.length}</span>
          </div>
          {attentionItems.length ? (
            <div className="health-attention-list">
              {attentionItems.map((item) => (
                <div className={`health-attention-item health-attention-item--${item.tone}`} key={item.id}>
                  <span>{item.tone === 'danger' ? <Warning size={17} weight="fill" /> : item.tone === 'warning' ? <Warning size={17} weight="duotone" /> : <Pulse size={17} />}</span>
                  <div><strong>{item.title}</strong><p>{item.detail}</p></div>
                </div>
              ))}
            </div>
          ) : (
            <div className="health-clear-state">
              <span><CheckCircle size={22} weight="duotone" /></span>
              <div><strong>当前没有需要处理的异常</strong><p>依赖探针和平台渠道均未报告问题。</p></div>
            </div>
          )}
        </Card>
      </div>

      <section className="metric-grid">
        <HealthMetric label="24 小时请求" value={stats.requests_24h} detail={`${formatCompactNumber(stats.successes_24h)} 次成功`} icon={Clock} />
        <HealthMetric label="成功率" value={stats.requests_24h ? `${successRate}%` : '—'} detail={stats.errors_24h ? `${formatCompactNumber(stats.errors_24h)} 个错误 · ${errorRate}%` : '当前没有错误'} icon={CheckCircle} />
        <HealthMetric label="输入 / 输出 Token" value={formatCompactNumber(totalTokens)} detail={`入 ${formatCompactNumber(stats.input_tokens_24h)} · 出 ${formatCompactNumber(stats.output_tokens_24h)}`} icon={Pulse} />
        <HealthMetric label="24 小时费用" value={formatMicros(stats.cost_micros_24h)} detail="按平台模型定价累计" icon={Database} />
        <HealthMetric label="平均延迟" value={stats.avg_latency_ms_24h ? `${formatNumber(stats.avg_latency_ms_24h)} ms` : '—'} detail="最近 24 小时请求" icon={Pulse} />
        <HealthMetric label="用户" value={stats.users} detail={`${stats.active_users} 个正常账户`} icon={ShieldCheck} />
        <HealthMetric label="活跃渠道" value={stats.active_connections} detail={`全部 ${stats.connections} 个渠道`} icon={HardDrives} />
        <HealthMetric label="待处理反馈" value={stats.open_feedback} detail={`处理中 ${stats.in_progress_feedback} · 累计 ${stats.feedback_total}`} icon={ChatCircleDots} />
      </section>

      <Card className="table-card health-upstream-card">
        <div className="card-heading-row table-card-heading">
          <div>
            <h2>平台渠道健康</h2>
            <span>按优先级与权重分流，可重试错误会自动切换，最多尝试 3 个渠道。</span>
          </div>
          <StatusDot tone={upstreams.length === 0 ? 'neutral' : healthyUpstreams === upstreams.length ? 'success' : healthyUpstreams === 0 ? 'danger' : 'warning'}>
            {upstreams.length === 0 ? '未配置' : `${healthyUpstreams} / ${upstreams.length} 可用`}
          </StatusDot>
        </div>
        {upstreams.length === 0 ? (
          <EmptyState
            icon={HardDrives}
            title="尚未配置平台渠道"
            description="添加上游凭据后，平台模型才能向用户提供公共调用能力。"
            action={<Button variant="primary" icon={Plus} onClick={() => navigate('/admin/models')}>配置平台渠道</Button>}
          />
        ) : (
          <div className="table-wrap">
            <table className="data-table responsive-table health-upstream-table">
              <thead>
                <tr>
                  <th>渠道</th>
                  <th>路由</th>
                  <th>模型</th>
                  <th>状态</th>
                  <th>最近验证</th>
                  <th>操作</th>
                </tr>
              </thead>
              <tbody>
                {upstreams.map((upstream) => {
                  const tone = upstream.status === 'healthy' ? 'success' : upstream.status === 'action-needed' ? 'warning' : 'info'
                  return (
                    <tr key={upstream.id}>
                      <td data-label="渠道">
                        <div className="health-upstream-channel">
                          <ProviderMark provider={upstream.provider} size="md" />
                          <div>
                            <strong>{upstream.name}</strong>
                            <span>{providerLabel(upstream.provider)}</span>
                          </div>
                        </div>
                      </td>
                      <td data-label="路由">
                        <span className="health-route-pill">P{upstream.routing_priority} · W{upstream.routing_weight}</span>
                      </td>
                      <td data-label="模型"><strong>{formatNumber(upstream.model_count)}</strong> 个</td>
                      <td data-label="状态">
                        <div className="stacked-cell">
                          <StatusDot tone={tone}>{upstreamStatusLabel(upstream.status)}</StatusDot>
                          {upstream.last_error_class && <span className="text-danger">{providerErrorLabel(upstream.last_error_class)}</span>}
                        </div>
                      </td>
                      <td data-label="最近验证">
                        <div className="stacked-cell health-last-checked">
                          <span>{upstream.last_verified_at ? formatDate(upstream.last_verified_at) : '尚未验证'}</span>
                          <span>{upstream.last_verified_at ? elapsedTimeLabel(upstream.last_verified_at) : '等待首次检查'}</span>
                        </div>
                      </td>
                      <td data-label="操作">
                        <Button
                          size="sm"
                          variant="ghost"
                          loading={verifyingUpstream === upstream.id}
                          disabled={!upstream.enabled || upstream.status === 'disabled' || checkingAll || verifyingUpstream !== null}
                          onClick={() => void verifyUpstream(upstream)}
                        >
                          {upstream.enabled && upstream.status !== 'disabled' ? '立即检测' : '已停用'}
                        </Button>
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        )}
      </Card>
    </div>
  )
}

export function AdminAuditPage({ notify }: { notify: Notify }) {
  const [tab, setTab] = useState<'audit' | 'requests'>('audit')
  const [auditLogs, setAuditLogs] = useState<AdminAuditLog[]>([])
  const [requestLogs, setRequestLogs] = useState<AdminRequestLog[]>([])
  const [search, setSearch] = useState('')
  const [requestOutcomeFilter, setRequestOutcomeFilter] = useState<RequestOutcomeFilter>('all')
  const [requestRange, setRequestRange] = useState<RequestRange>('30d')
  const [liveRefresh, setLiveRefresh] = useState(false)
  const [lastRequestLoadedAt, setLastRequestLoadedAt] = useState<Date | null>(null)
  const [loading, setLoading] = useState(true)
  const [requestLoading, setRequestLoading] = useState(false)

  const filteredAudit = useMemo(() => {
    const query = search.trim().toLowerCase()
    if (!query) return auditLogs
    return auditLogs.filter((log) =>
      `${log.actor_user_id} ${log.action} ${log.target_type} ${log.target_id} ${log.request_id ?? ''} ${log.summary}`
        .toLowerCase()
        .includes(query),
    )
  }, [auditLogs, search])

  const filteredRequests = useMemo(() => {
    const query = search.trim().toLowerCase()
    if (!query) return requestLogs
    return requestLogs.filter((log) =>
      `${log.request_id} ${log.user_email} ${log.tenant_name} ${log.access_key_name} ${log.provider} ${log.public_model_id} ${log.upstream_model_id} ${log.status_code} ${log.error_class ?? ''}`
        .toLowerCase()
        .includes(query),
    )
  }, [requestLogs, search])

  async function loadRequests(silent = false) {
    if (!silent) setRequestLoading(true)
    try {
      const result = await api.adminRequestLogs({
        outcome: requestOutcomeFilter === 'all' ? undefined : requestOutcomeFilter,
        range: requestRange,
        q: search,
        limit: 500,
      })
      setRequestLogs(result.data)
      setLastRequestLoadedAt(new Date())
    } catch (err) {
      notify('请求日志加载失败', err instanceof Error ? err.message : '请稍后重试。', 'danger')
    } finally {
      if (!silent) setRequestLoading(false)
    }
  }

  async function load() {
    setLoading(true)
    try {
      const [auditResult] = await Promise.all([
        api.adminAudit(),
        loadRequests(),
      ])
      setAuditLogs(auditResult.data)
    } catch (err) {
      notify('日志加载失败', err instanceof Error ? err.message : '请稍后重试。', 'danger')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => { void load() }, [])

  useEffect(() => {
    if (tab !== 'requests') return
    const timer = window.setTimeout(() => { void loadRequests(true) }, 350)
    return () => window.clearTimeout(timer)
  }, [tab, search, requestOutcomeFilter, requestRange])

  useEffect(() => {
    if (!liveRefresh || tab !== 'requests') return
    const timer = window.setInterval(() => { void loadRequests(true) }, 15_000)
    return () => window.clearInterval(timer)
  }, [liveRefresh, tab, search, requestOutcome, requestRange])

  function exportLogs() {
    if (tab === 'audit') {
      downloadCsv(
        'syntropy-admin-audit.csv',
        ['time', 'actor_user_id', 'action', 'target_type', 'target_id', 'request_id', 'summary'],
        filteredAudit.map((log) => [
          log.created_at,
          log.actor_user_id,
          log.action,
          log.target_type,
          log.target_id,
          log.request_id ?? '',
          log.summary,
        ]),
      )
      notify('审计日志已导出', `已导出 ${filteredAudit.length} 条记录。`)
      return
    }
    downloadCsv(
      'syntropy-request-logs.csv',
      ['time', 'request_id', 'tenant', 'user', 'access_key', 'connection_id', 'provider', 'model', 'upstream_model', 'status_code', 'error_class', 'input_tokens', 'output_tokens', 'cost_micros', 'duration_ms'],
      filteredRequests.map((log) => [
        log.started_at,
        log.request_id,
        log.tenant_name,
        log.user_email,
        log.access_key_name,
        log.connection_id,
        log.provider,
        log.public_model_id,
        log.upstream_model_id,
        log.status_code,
        log.error_class ?? '',
        log.input_tokens,
        log.output_tokens,
        log.cost_micros,
        log.duration_ms ?? '',
      ]),
    )
    notify('请求日志已导出', `已导出 ${filteredRequests.length} 条记录。`)
  }

  const visibleCount = tab === 'audit' ? filteredAudit.length : filteredRequests.length
  return (
    <div className="page-stack">
      <PageHeader
        title="日志中心"
        description="查看管理员操作记录与用户模型请求结果。"
        actions={
          <Button
            variant="secondary"
            icon={DownloadSimple}
            disabled={visibleCount === 0}
            onClick={exportLogs}
          >
            导出当前日志
          </Button>
        }
      />

      <Card className="table-card">
        <div className="table-toolbar admin-log-toolbar">
          <div className="admin-log-toolbar-main">
            <div className="segmented-control" aria-label="选择日志类型">
              <button type="button" className={tab === 'audit' ? 'is-active' : undefined} onClick={() => setTab('audit')}>
                管理员操作
              </button>
              <button type="button" className={tab === 'requests' ? 'is-active' : undefined} onClick={() => setTab('requests')}>
                请求日志
              </button>
            </div>
            <SearchInput
              value={search}
              onChange={setSearch}
              placeholder={tab === 'audit' ? '搜索管理员、动作或对象' : '搜索用户、模型、请求 ID 或状态码'}
              label={tab === 'audit' ? '搜索审计日志' : '搜索请求日志'}
            />
          </div>
          <Button
            variant="ghost"
            size="sm"
            icon={ArrowClockwise}
            loading={tab === 'requests' ? requestLoading : loading}
            onClick={() => void load()}
          >
            刷新
          </Button>
        </div>

        {tab === 'requests' && (
          <div className="admin-log-filter-bar">
            <div className="admin-log-filter-selects">
              <Select
                aria-label="按请求结果筛选"
                value={requestOutcomeFilter}
                onChange={(event) => setRequestOutcomeFilter(event.target.value as RequestOutcomeFilter)}
              >
                <option value="all">全部结果</option>
                <option value="success">成功</option>
                <option value="errors">错误</option>
                <option value="rate_limited">限流</option>
                <option value="canceled">客户端取消</option>
              </Select>
              <Select
                aria-label="按时间范围筛选请求日志"
                value={requestRange}
                onChange={(event) => setRequestRange(event.target.value as RequestRange)}
              >
                <option value="24h">最近 24 小时</option>
                <option value="7d">最近 7 天</option>
                <option value="30d">最近 30 天</option>
                <option value="90d">最近 90 天</option>
              </Select>
            </div>
            <div className="admin-log-live-control">
              <Switch checked={liveRefresh} onChange={setLiveRefresh} label="实时刷新请求日志" />
              <span>每 15 秒刷新</span>
              <span className="admin-log-updated">
                {lastRequestLoadedAt
                  ? `更新于 ${lastRequestLoadedAt.toLocaleTimeString('zh-CN', { hour12: false })}`
                  : '等待首次加载'}
              </span>
            </div>
          </div>
        )}

        {tab === 'audit' ? (
          filteredAudit.length === 0 && !loading ? (
            <EmptyState icon={ShieldCheck} title="没有匹配的审计记录" description="调整搜索条件后重试。" />
          ) : (
            <div className="table-wrap">
              <table className="data-table responsive-table">
                <thead>
                  <tr><th>时间</th><th>管理员</th><th>动作</th><th>对象</th><th>摘要</th><th>请求 ID</th></tr>
                </thead>
                <tbody>
                  {filteredAudit.map((log) => (
                    <tr key={log.id}>
                      <td data-label="时间">{formatDate(log.created_at)}</td>
                      <td data-label="管理员" className="mono">{log.actor_user_id}</td>
                      <td data-label="动作"><span className="tag">{log.action}</span></td>
                      <td data-label="对象"><div className="stacked-cell"><span>{log.target_type}</span><span className="mono">{log.target_id}</span></div></td>
                      <td data-label="摘要">{log.summary}</td>
                      <td data-label="请求 ID" className="mono">{log.request_id || '—'}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )
        ) : (
          filteredRequests.length === 0 && !loading ? (
            <EmptyState icon={ListMagnifyingGlass} title="没有匹配的请求日志" description="用户发起模型请求后会显示在这里。" />
          ) : (
            <div className="table-wrap">
              <table className="data-table responsive-table admin-request-table">
                <thead>
                  <tr><th>时间</th><th>请求</th><th>用户</th><th>模型</th><th>结果</th><th>Token</th><th>费用</th><th>耗时</th></tr>
                </thead>
                <tbody>
                  {filteredRequests.map((log) => {
                    const outcome = requestOutcome(log.status_code)
                    const tokens = log.input_tokens + log.output_tokens
                    return (
                      <tr key={log.request_id}>
                        <td data-label="时间">{formatDate(log.started_at)}</td>
                        <td data-label="请求">
                          <div className="stacked-cell">
                            <span className="mono request-id-cell" title={log.request_id}>{log.request_id}</span>
                            <span>{log.access_key_name || '未命名密钥'}</span>
                          </div>
                        </td>
                        <td data-label="用户">
                          <div className="stacked-cell">
                            <span>{log.user_email}</span>
                            <span>{log.tenant_name}</span>
                          </div>
                        </td>
                        <td data-label="模型">
                          <div className="stacked-cell">
                            <span className="mono">{log.public_model_id}</span>
                            <span>{log.provider} · {log.upstream_model_id}</span>
                            {log.connection_id && (
                              <span className="mono" title={log.connection_id}>渠道 {shortIdentifier(log.connection_id)}</span>
                            )}
                          </div>
                        </td>
                        <td data-label="结果">
                          <div className="stacked-cell">
                            <span className={`request-status request-status--${outcome.tone}`}><span />{outcome.label}</span>
                            {log.error_class && <span className="text-danger">{log.error_class}</span>}
                          </div>
                        </td>
                        <td data-label="Token">
                          <div className="stacked-cell">
                            <span>{formatCompactNumber(tokens)}</span>
                            <span>入 {formatCompactNumber(log.input_tokens)} · 出 {formatCompactNumber(log.output_tokens)}</span>
                          </div>
                        </td>
                        <td data-label="费用">{formatMicros(log.cost_micros)}</td>
                        <td data-label="耗时" title={log.first_token_ms != null ? `首 Token ${formatNumber(log.first_token_ms)} ms` : undefined}>
                          {log.duration_ms != null ? `${formatNumber(log.duration_ms)} ms` : '—'}
                        </td>
                      </tr>
                    )
                  })}
                </tbody>
              </table>
            </div>
          )
        )}
      </Card>
    </div>
  )
}
function downloadCsv(filename: string, header: string[], rows: Array<Array<string | number>>) {
  const content = [header, ...rows].map(csvRow).join('\r\n')
  const blob = new Blob(['\uFEFF', content], { type: 'text/csv;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const anchor = document.createElement('a')
  anchor.href = url
  anchor.download = filename
  document.body.appendChild(anchor)
  anchor.click()
  anchor.remove()
  window.setTimeout(() => URL.revokeObjectURL(url), 0)
}

function csvRow(values: Array<string | number>) {
  return values.map(csvCell).join(',')
}

function csvCell(value: string | number) {
  let text = String(value).replace(/\r?\n/g, ' ').trim()
  if (/^[=+\-@]/.test(text)) text = `'${text}`
  return `"${text.replace(/"/g, '""')}"`
}

function shortIdentifier(value: string) {
  if (value.length <= 18) return value
  return `${value.slice(0, 8)}…${value.slice(-6)}`
}

function requestOutcome(statusCode: number): { label: string; tone: 'success' | 'warning' | 'danger' | 'info' } {
  if (statusCode >= 200 && statusCode < 300) return { label: '成功', tone: 'success' }
  if (statusCode === 429) return { label: '限流', tone: 'warning' }
  if (statusCode === 401 || statusCode === 403) return { label: '未授权', tone: 'danger' }
  if (statusCode >= 500) return { label: '服务错误', tone: 'danger' }
  return { label: `HTTP ${statusCode}`, tone: 'info' }
}

function formatCompactNumber(value: number) {
  if (!Number.isFinite(value)) return '—'
  return new Intl.NumberFormat('zh-CN', { notation: 'compact', maximumFractionDigits: 1 }).format(value)
}

function formatNumber(value: number) {
  return value.toLocaleString('zh-CN')
}

function formatMicros(value: number) {
  const dollars = value / 1_000_000
  if (dollars === 0) return '$0.00'
  if (dollars < 0.01) return `$${dollars.toFixed(4)}`
  return `$${dollars.toLocaleString('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 4 })}`
}

function UserStatus({ status }: { status: string }) {
  const labels: Record<string, string> = { active: '正常', pending: '待验证', suspended: '已停用', deleted: '已删除' }
  const tone = status === 'active' ? 'success' : status === 'suspended' || status === 'deleted' ? 'danger' : 'warning'
  return <span className={`request-status request-status--${tone}`}><span />{labels[status] ?? status}</span>
}

function healthStatusCopy(status: string) {
  if (status === 'ok') {
    return { title: '核心服务与平台渠道运行正常', description: '依赖探针全部通过，最近 24 小时没有出现需要立即处理的运行异常。' }
  }
  if (status === 'degraded') {
    return { title: '部分能力需要处理', description: '控制面仍然可访问，但至少一个依赖、平台渠道或调用质量指标存在异常。' }
  }
  if (status === 'unavailable') {
    return { title: '控制面状态暂时不可用', description: '健康接口没有返回有效快照，请检查 Console API 与反向代理日志。' }
  }
  return { title: '正在读取运行状态', description: '等待首次健康检查返回，页面会自动展示最新探针结果。' }
}

function upstreamStatusLabel(status: AdminUpstreamHealth['status']) {
  if (status === 'healthy') return '可用'
  if (status === 'validating') return '验证中'
  if (status === 'action-needed') return '需处理'
  return '已停用'
}

function providerErrorLabel(code: string) {
  const labels: Record<string, string> = {
    provider_auth_failed: '上游凭据被拒绝',
    provider_unavailable: '上游服务不可用',
    provider_validation_failed: '上游验证失败',
    gateway_timeout: '连接上游超时',
    provider_rate_limited: '上游触发限流',
    invalid_api_key: 'API Key 无效',
  }
  return labels[code] ?? code
}

function elapsedTimeLabel(value: string) {
  const timestamp = new Date(value).getTime()
  if (!Number.isFinite(timestamp)) return value || '—'
  const elapsed = Math.max(0, Date.now() - timestamp)
  if (elapsed < 60_000) return '刚刚'
  if (elapsed < 3_600_000) return `${Math.floor(elapsed / 60_000)} 分钟前`
  if (elapsed < 86_400_000) return `${Math.floor(elapsed / 3_600_000)} 小时前`
  return `${Math.floor(elapsed / 86_400_000)} 天前`
}

function HealthMetric({ label, value, detail, icon: Icon }: { label: string; value: number | string; detail: string; icon: typeof Pulse }) {
  return (
    <Card className="metric-card">
      <div className="metric-card-head"><span>{label}</span><span className="metric-icon metric-icon--blue"><Icon size={17} weight="duotone" /></span></div>
      <div className="metric-card-body"><strong>{typeof value === 'number' ? value.toLocaleString('zh-CN') : value}</strong></div>
      <span className="metric-detail">{detail}</span>
    </Card>
  )
}

function formatDate(value: string) {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value || '—'
  return date.toLocaleString('zh-CN', { hour12: false })
}

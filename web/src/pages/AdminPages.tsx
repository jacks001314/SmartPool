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

export function AdminUsersPage({ notify }: { notify: Notify }) {
  const [search, setSearch] = useState('')
  const [users, setUsers] = useState<AdminUser[]>([])
  const [stats, setStats] = useState<AdminStats>(emptyStats)
  const [loading, setLoading] = useState(true)
  const [busyUser, setBusyUser] = useState<string | null>(null)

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
                          <Switch
                            checked={user.externalAccessKeysEnabled}
                            disabled={busyUser === user.id || user.status === 'deleted'}
                            label="允许外部访问密钥"
                            onChange={() => void toggleExternalAccessKeys(user)}
                          />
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
            <Button variant="primary" loading={creatingChannel} onClick={() => void createPlatformChannel()}>
              验证并添加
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
                setChannelForm((current) => ({
                  ...current,
                  provider,
                  label: provider === 'deepseek' ? '平台 DeepSeek' : '平台 OpenAI',
                  base_url: provider === 'deepseek'
                    ? 'https://api.deepseek.com/v1'
                    : 'https://api.openai.com/v1',
                }))
              }}
            >
              <option value="deepseek">DeepSeek</option>
              <option value="openai">OpenAI</option>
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

export function AdminHealthPage({ notify }: { notify: Notify }) {
  const [services, setServices] = useState<AdminServiceHealth[]>([])
  const [stats, setStats] = useState<AdminStats>(emptyStats)
  const [status, setStatus] = useState('unknown')
  const [loading, setLoading] = useState(true)
  const [updatedAt, setUpdatedAt] = useState<Date | null>(null)

  async function load() {
    setLoading(true)
    try {
      const result = await api.adminHealth()
      setServices(result.services)
      setStats(result.stats ?? emptyStats)
      setStatus(result.status)
      setUpdatedAt(new Date())
    } catch (err) {
      setStatus('unavailable')
      notify('系统状态读取失败', err instanceof Error ? err.message : '控制面 API 无法访问。', 'danger')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => { void load() }, [])

  const serviceCards = [{ name: 'Console API', status: status === 'unavailable' ? 'unavailable' : 'operational' }, ...services]
  const successRate = stats.requests_24h ? Math.round((stats.successes_24h / stats.requests_24h) * 100) : 0
  const errorRate = stats.requests_24h ? Math.round((stats.errors_24h / stats.requests_24h) * 100) : 0
  const totalTokens = stats.input_tokens_24h + stats.output_tokens_24h
  return (
    <div className="page-stack">
      <PageHeader title="系统状态" description="查看服务可用性与最近 24 小时的模型调用概况。" actions={<Button variant="secondary" icon={ArrowClockwise} loading={loading} onClick={() => void load()}>刷新</Button>} />
      <div className={`system-banner system-banner--${status}`}>
        <div>
          <StatusDot tone={status === 'ok' ? 'success' : status === 'degraded' ? 'warning' : 'danger'}>
            {status === 'ok' ? '核心服务运行正常' : status === 'degraded' ? '部分依赖不可用' : '状态不可用'}
          </StatusDot>
        </div>
        <span>{updatedAt ? `最后更新 ${updatedAt.toLocaleTimeString('zh-CN', { hour12: false })}` : '尚未读取'}</span>
      </div>
      <section className="service-grid">
        {serviceCards.map((service) => {
          const operational = service.status === 'operational'
          const icon = service.name.includes('PostgreSQL') ? Database : service.name.includes('Redis') ? HardDrives : service.name.includes('Bifrost') ? ShieldCheck : Pulse
          const Icon = icon
          return (
            <Card className="service-card" key={service.name}>
              <span className={`service-icon service-icon--${operational ? 'success' : 'warning'}`}><Icon size={21} weight="duotone" /></span>
              <div><span>{service.name}</span><strong>{operational ? '运行正常' : service.status === 'not_configured' ? '未配置' : '不可用'}</strong><small>{service.status}</small></div>
              {operational ? <CheckCircle size={18} weight="fill" className="text-success" /> : <Warning size={18} weight="fill" className="text-warning" />}
            </Card>
          )
        })}
      </section>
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
    </div>
  )
}

export function AdminAuditPage({ notify }: { notify: Notify }) {
  const [tab, setTab] = useState<'audit' | 'requests'>('audit')
  const [auditLogs, setAuditLogs] = useState<AdminAuditLog[]>([])
  const [requestLogs, setRequestLogs] = useState<AdminRequestLog[]>([])
  const [search, setSearch] = useState('')
  const [loading, setLoading] = useState(true)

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

  async function load() {
    setLoading(true)
    try {
      const [auditResult, requestResult] = await Promise.all([
        api.adminAudit(),
        api.adminRequestLogs(),
      ])
      setAuditLogs(auditResult.data)
      setRequestLogs(requestResult.data)
    } catch (err) {
      notify('日志加载失败', err instanceof Error ? err.message : '请稍后重试。', 'danger')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => { void load() }, [])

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
      ['time', 'request_id', 'tenant', 'user', 'access_key', 'provider', 'model', 'upstream_model', 'status_code', 'error_class', 'input_tokens', 'output_tokens', 'cost_micros', 'duration_ms'],
      filteredRequests.map((log) => [
        log.started_at,
        log.request_id,
        log.tenant_name,
        log.user_email,
        log.access_key_name,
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
          <Button variant="ghost" size="sm" icon={ArrowClockwise} loading={loading} onClick={() => void load()}>
            刷新
          </Button>
        </div>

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

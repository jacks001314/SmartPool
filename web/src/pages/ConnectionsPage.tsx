import {
  ArrowLeft,
  Key,
  ArrowsClockwise,
  CopySimple,
  ShieldCheck,
  CheckCircle,
  Clock,
  DotsThree,
  PencilSimple,
  Plus,
  Trash,
  Warning,
  XCircle,
} from '@phosphor-icons/react'
import {
  useEffect,
  useMemo,
  useState,
  type Dispatch,
  type FormEvent,
  type SetStateAction,
} from 'react'
import {
  Button,
  Card,
  ConnectionStatusBadge,
  EmptyState,
  Field,
  Modal,
  PageHeader,
  ProviderMark,
  SearchInput,
  Select,
  Switch,
  TextInput,
} from '../components/ui'
import { api } from '../api'
import { BASE_URL, providerLabel } from '../data'
import type { ConnectionStatus, ModelConnection, ModelOption, Provider, ProviderTemplate } from '../types'

const builtInProviders = new Set(['openai', 'deepseek', 'chatgpt'])
const providerIDPattern = /^[a-z][a-z0-9._-]{0,47}$/

export function ConnectionsPage({
  connections,
  providers,
  setConnections,
  setModels,
  navigate,
  notify,
}: {
  connections: ModelConnection[]
  providers: ProviderTemplate[]
  setConnections: Dispatch<SetStateAction<ModelConnection[]>>
  setModels: Dispatch<SetStateAction<ModelOption[]>>
  navigate: (path: string) => void
  notify: (title: string, description?: string, tone?: 'success' | 'danger' | 'info') => void
}) {
  const [search, setSearch] = useState('')
  const [statusFilter, setStatusFilter] = useState<'all' | ConnectionStatus>('all')
  const [editing, setEditing] = useState<ModelConnection | null>(null)
  const [formOpen, setFormOpen] = useState(false)
  const [deleting, setDeleting] = useState<ModelConnection | null>(null)
  const [verifyingId, setVerifyingId] = useState<string | null>(null)
  const [verifyingAll, setVerifyingAll] = useState(false)
  const [deletingBusy, setDeletingBusy] = useState(false)
  const providerBaseURLs = Object.fromEntries(providers.map((item) => [item.id, item.base_url])) as Partial<Record<Provider, string>>

  async function refreshModelCatalog() {
    try {
      const result = await api.listModels()
      setModels(result.data)
    } catch {
      // The connection operation already succeeded; the next full refresh will retry the catalog.
    }
  }

  const filtered = useMemo(() => {
    const query = search.trim().toLowerCase()
    return connections.filter((connection) => {
      const matchesSearch =
        !query ||
        connection.name.toLowerCase().includes(query) ||
        providerLabel(connection.provider).toLowerCase().includes(query)
      const matchesStatus = statusFilter === 'all' || connection.status === statusFilter
      return matchesSearch && matchesStatus
    })
  }, [connections, search, statusFilter])

  async function verifyAll() {
    const candidates = connections.filter((item) => item.status !== 'disabled')
    if (candidates.length === 0) {
      notify('没有可验证的连接', '请先启用至少一个模型连接。', 'info')
      return
    }
    setVerifyingAll(true)
    setConnections((items) => items.map((item) => item.status === 'disabled' ? item : { ...item, status: 'validating' }))
    const results = await Promise.allSettled(candidates.map((item) => api.verifyConnection(item.id)))
    const verified = new Map<string, ModelConnection>()
    let failures = 0
    results.forEach((result, index) => {
      const id = candidates[index].id
      if (result.status === 'fulfilled') verified.set(id, result.value.connection)
      else failures += 1
    })
    setConnections((items) => items.map((item) => verified.get(item.id) ?? (item.status === 'validating' ? { ...item, status: 'action-needed' } : item)))
    setVerifyingAll(false)
    await refreshModelCatalog()
    if (failures === 0) notify('全部连接验证完成', `已确认 ${candidates.length} 个连接的上游认证与模型目录。`)
    else notify('部分连接验证失败', `${candidates.length - failures} 个正常，${failures} 个需要处理。`, 'danger')
  }

  function openAdd() {
    setEditing(null)
    setFormOpen(true)
  }

  function openEdit(connection: ModelConnection) {
    setEditing(connection)
    setFormOpen(true)
  }

  function saveConnection(saved: ModelConnection) {
    setConnections((items) => {
      const exists = items.some((item) => item.id === saved.id)
      return exists ? items.map((item) => (item.id === saved.id ? saved : item)) : [saved, ...items]
    })
    setFormOpen(false)
    void refreshModelCatalog()
    notify(editing ? '连接已更新' : '连接已验证并保存', `${saved.name} 当前可正常使用。`)
  }

  async function verify(connection: ModelConnection) {
    setVerifyingId(connection.id)
    setConnections((items) => items.map((item) => item.id === connection.id ? { ...item, status: 'validating' } : item))
    try {
      const result = await api.verifyConnection(connection.id)
      setConnections((items) => items.map((item) => item.id === connection.id ? result.connection : item))
      void refreshModelCatalog()
      notify('连接验证成功', `${connection.name} 的模型目录与认证状态正常。`)
    } catch (err) {
      setConnections((items) => items.map((item) => item.id === connection.id ? { ...item, status: 'action-needed' } : item))
      notify('连接验证失败', err instanceof Error ? err.message : '请检查上游凭据和网络。', 'danger')
    } finally {
      setVerifyingId(null)
    }
  }

  async function toggleConnection(connection: ModelConnection) {
    if (connection.status === 'disabled') {
      try {
        const result = await api.enableConnection(connection.id)
        setConnections((items) => items.map((item) => item.id === connection.id ? result.connection : item))
        void refreshModelCatalog()
        notify('连接已重新启用', '连接凭据与模型目录验证通过，可以重新发送请求。')
      } catch (err) {
        notify('无法启用连接', err instanceof Error ? err.message : '请重新验证上游凭据。', 'danger')
      }
      return
    }
    try {
      await api.disableConnection(connection.id)
      setConnections((items) => items.map((item) => item.id === connection.id ? { ...item, status: 'disabled', enabled: false } : item))
      void refreshModelCatalog()
      notify('连接已停用', '使用该连接的请求会立即返回连接不可用。', 'info')
    } catch (err) {
      notify('停用连接失败', err instanceof Error ? err.message : '请稍后重试。', 'danger')
    }
  }

  async function deleteConnection() {
    if (!deleting) return
    const target = deleting
    setDeletingBusy(true)
    try {
      await api.deleteConnection(target.id)
      setConnections((items) => items.filter((item) => item.id !== target.id))
      void refreshModelCatalog()
      notify('连接已删除', `${target.name} 的加密凭据已移除。`, 'info')
      setDeleting(null)
    } catch (err) {
      notify('删除连接失败', err instanceof Error ? err.message : '请稍后重试。', 'danger')
    } finally {
      setDeletingBusy(false)
    }
  }

  return (
    <div className="page-stack">
      <PageHeader
        title="自由上游"
        actions={<Button variant="primary" icon={Plus} onClick={openAdd}>添加连接</Button>}
      />

      <div className="summary-strip" aria-label="连接概览">
        <div><span>连接总数</span><strong>{connections.length}</strong></div>
        <div><span>正常连接</span><strong className="text-success">{connections.filter((item) => item.status === 'healthy').length}</strong></div>
        <div><span>上游模型</span><strong>{new Set(connections.flatMap((item) => item.discoveredModels)).size}</strong></div>
        <div><span>需要处理</span><strong className={connections.some((item) => item.status === 'action-needed') ? 'text-warning' : undefined}>{connections.filter((item) => item.status === 'action-needed').length}</strong></div>
      </div>

      {connections.some((item) => item.status === 'action-needed') && (
        <div className="inline-alert inline-alert--warning" role="status">
          <Warning size={18} weight="fill" aria-hidden="true" />
          <strong>部分连接需要检查</strong>
        </div>
      )}

      <Card className="table-card">
        <div className="table-toolbar">
          <SearchInput
            value={search}
            onChange={setSearch}
            placeholder="搜索连接名称或 Provider"
            label="搜索自由上游"
          />
          <div className="toolbar-actions">
            <Select
              aria-label="按连接状态筛选"
              value={statusFilter}
              onChange={(event) => setStatusFilter(event.target.value as typeof statusFilter)}
            >
              <option value="all">全部状态</option>
              <option value="healthy">正常</option>
              <option value="action-needed">需处理</option>
              <option value="disabled">已停用</option>
            </Select>
            <Button variant="secondary" icon={ArrowsClockwise} loading={verifyingAll} onClick={verifyAll}>全部验证</Button>
          </div>
        </div>

        {filtered.length === 0 ? (
          <EmptyState
            icon={connections.length === 0 ? Plus : Warning}
            title={connections.length === 0 ? '还没有自由上游' : '没有匹配的连接'}
            description={
              connections.length === 0
                ? '适用于个人配额、企业 Key 或自建中转。'
                : '调整筛选条件。'
            }
            action={
              connections.length === 0 ? (
                <Button variant="primary" icon={Plus} onClick={openAdd}>添加自由上游</Button>
              ) : (
                <Button onClick={() => { setSearch(''); setStatusFilter('all') }}>清除筛选</Button>
              )
            }
          />
        ) : (
          <div className="table-wrap">
            <table className="data-table responsive-table connections-table">
              <thead>
                <tr>
                  <th>连接</th>
                  <th>凭据</th>
                  <th>状态</th>
                  <th>模型</th>
                  <th>最近请求</th>
                  <th>操作</th>
                </tr>
              </thead>
              <tbody>
                {filtered.map((connection) => (
                  <tr key={connection.id}>
                    <td data-label="连接">
                      <div className="identity-cell">
                        <ProviderMark provider={connection.provider} />
                        <div>
                          <button
                            type="button"
                            className="table-primary-link"
                            onClick={() => navigate(`/app/connections/${connection.id}`)}
                          >
                            {connection.name}
                          </button>
                          <span>{providerLabel(connection.provider)}</span>
                        </div>
                      </div>
                    </td>
                    <td data-label="凭据">
                      <div className="stacked-cell">
                        <span className="mono">{connection.maskedKey}</span>
                        <span>只读 · 已加密</span>
                      </div>
                    </td>
                    <td data-label="状态">
                      <div className="stacked-cell">
                        <ConnectionStatusBadge status={connection.status} />
                        <span>验证于 {connection.lastVerified}</span>
                      </div>
                    </td>
                    <td data-label="模型">
                      <div className="stacked-cell">
                        <span>{connection.discoveredModels.length} 个上游模型</span>
                        <span className="mono model-preview">
                          {connection.discoveredModels.slice(0, 2).join(' · ')}
                          {connection.discoveredModels.length > 2 ? ' …' : ''}
                        </span>
                      </div>
                    </td>
                    <td data-label="最近请求">
                      <div className="stacked-cell">
                        <span>{connection.lastRequested}</span>
                        <span>{connection.requestCount24h} 次 / 24h</span>
                      </div>
                    </td>
                    <td data-label="操作">
                      <div className="row-actions">
                        <Button
                          variant="ghost"
                          size="sm"
                          icon={ArrowsClockwise}
                          loading={verifyingId === connection.id}
                          disabled={connection.status === 'disabled'}
                          onClick={() => verify(connection)}
                        >
                          验证
                        </Button>
                        <details className="action-menu">
                          <summary aria-label={`${connection.name} 更多操作`}>
                            <DotsThree size={20} weight="bold" />
                          </summary>
                          <div className="action-menu-panel">
                            <button type="button" onClick={() => openEdit(connection)}>
                              <PencilSimple size={16} /> 编辑连接
                            </button>
                            <button type="button" onClick={() => { openEdit(connection); notify('输入新的 API Key 即可轮换凭据', undefined, 'info') }}>
                              <ArrowsClockwise size={16} /> 轮换 Key
                            </button>
                            <button type="button" onClick={() => toggleConnection(connection)}>
                              {connection.status === 'disabled' ? <CheckCircle size={16} /> : <XCircle size={16} />}
                              {connection.status === 'disabled' ? '重新启用' : '停用连接'}
                            </button>
                            <button
                              type="button"
                              className="danger-action"
                              onClick={() => setDeleting(connection)}
                            >
                              <Trash size={16} /> 删除连接
                            </button>
                          </div>
                        </details>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>

      <ConnectionFormDrawer
        open={formOpen}
        connection={editing}
        providerBaseURLs={providerBaseURLs}
        onClose={() => setFormOpen(false)}
        onSave={saveConnection}
      />

      <DeleteConnectionModal
        connection={deleting}
        onClose={() => setDeleting(null)}
        onConfirm={deleteConnection}
        loading={deletingBusy}
      />
    </div>
  )
}

function ConnectionFormDrawer({
  open,
  connection,
  providerBaseURLs,
  onClose,
  onSave,
}: {
  open: boolean
  connection: ModelConnection | null
  providerBaseURLs?: Partial<Record<Provider, string>>
  onClose: () => void
  onSave: (connection: ModelConnection) => void
}) {
  const [provider, setProvider] = useState<Provider>(connection?.provider ?? 'openai')
  const [customProvider, setCustomProvider] = useState(false)
  const [customProviderID, setCustomProviderID] = useState('')
  const [name, setName] = useState(connection?.name ?? '我的 OpenAI')
  const [apiKey, setApiKey] = useState('')
  const [baseUrl, setBaseUrl] = useState(connection?.baseUrl ?? providerBaseURLs?.openai ?? 'https://api.openai.com/v1')
  const [enabled, setEnabled] = useState(connection?.status !== 'disabled')
  const [loading, setLoading] = useState(false)
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [formError, setFormError] = useState('')
  const [chatgptLogin, setChatgptLogin] = useState<{ id: string; userCode: string; verificationUri: string; interval: number } | null>(null)
  const [chatgptBusy, setChatgptBusy] = useState(false)
  const [chatgptError, setChatgptError] = useState('')

  useEffect(() => {
    if (!open) return
    const nextProvider = connection?.provider ?? 'openai'
    const nextIsCustom = !builtInProviders.has(nextProvider)
    setProvider(nextIsCustom ? 'openai' : nextProvider)
    setCustomProvider(nextIsCustom)
    setCustomProviderID(nextIsCustom ? nextProvider : '')
    setName(connection?.name ?? `我的 ${providerLabel(nextProvider)}`)
    setApiKey('')
    const defaultBaseURL = nextIsCustom
      ? ''
      : providerBaseURLs?.[nextProvider] ?? (nextProvider === 'openai' ? 'https://api.openai.com/v1' : 'https://api.deepseek.com/v1')
    setBaseUrl(connection?.baseUrl ?? defaultBaseURL)
    setEnabled(connection?.status !== 'disabled')
    setErrors({})
    setFormError('')
  }, [open, connection])

  async function startChatGPTLogin() {
    setChatgptBusy(true)
    setChatgptError('')
    try {
      const result = await api.startChatGPTLogin(connection?.authKind === 'chatgpt' ? connection.id : undefined)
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

  useEffect(() => {
    if (!chatgptLogin || !open || provider !== 'chatgpt' || customProvider) return
    let cancelled = false
    let timer: number | undefined
    const poll = async () => {
      try {
        const result = await api.chatGPTLoginStatus(chatgptLogin.id)
        if (cancelled) return
        if (result.status === 'complete' && result.connection) {
          setChatgptLogin(null)
          onSave(result.connection)
          return
        }
        if (result.status === 'expired') {
          setChatgptError('授权码已过期，请重新发起授权。')
          setChatgptLogin(null)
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
  }, [chatgptLogin, open, provider, customProvider])

  function resetForProvider(nextProvider: Provider | 'custom') {
    if (nextProvider === 'custom') {
      setProvider('openai')
      setCustomProvider(true)
      setCustomProviderID('')
      setName('我的自定义上游')
      setBaseUrl('')
      setChatgptLogin(null)
      setChatgptError('')
      return
    }
    setChatgptLogin(null)
    setChatgptError('')
    setProvider(nextProvider)
    setCustomProvider(false)
    setCustomProviderID('')
    setName(nextProvider === 'chatgpt' ? '我的 ChatGPT Pro' : `我的 ${providerLabel(nextProvider)}`)
    setBaseUrl(nextProvider === 'chatgpt'
      ? 'https://chatgpt.com/backend-api'
      : providerBaseURLs?.[nextProvider] ?? (nextProvider === 'openai' ? 'https://api.openai.com/v1' : 'https://api.deepseek.com/v1'))
  }

  async function submit(event: FormEvent) {
    event.preventDefault()
    if (provider === 'chatgpt' && !customProvider && !connection) {
      setFormError('请先完成 ChatGPT 账号授权，授权成功后会自动创建连接。')
      return
    }
    const nextErrors: Record<string, string> = {}
    if (!name.trim()) nextErrors.name = '请输入便于识别的连接名称。'
    if (customProvider && !providerIDPattern.test(customProviderID.trim().toLowerCase())) {
      nextErrors.provider = 'Provider ID 必须以小写字母开头，仅使用小写字母、数字、点、下划线和短横线。'
    }
    if (!connection && provider !== 'chatgpt' && apiKey.trim().length < 12) nextErrors.apiKey = '请输入有效的 Provider API Key。'
    if (connection && apiKey && apiKey.trim().length < 12) nextErrors.apiKey = '新的 API Key 格式不正确。'
    if (!/^https?:\/\//.test(baseUrl)) nextErrors.baseUrl = 'Base URL 必须使用 HTTP 或 HTTPS。'
    setErrors(nextErrors)
    if (Object.keys(nextErrors).length > 0) return

    setLoading(true)
    setFormError('')
    try {
      let saved: ModelConnection
      if (!connection) {
        saved = (await api.createConnection({
          provider: customProvider ? customProviderID.trim().toLowerCase() : provider,
          label: name.trim(),
          api_key: apiKey.trim(),
          base_url: baseUrl,
        })).connection
        if (!enabled) {
          await api.disableConnection(saved.id)
          saved = { ...saved, status: 'disabled', enabled: false }
        }
      } else {
        if (apiKey.trim()) {
          saved = (await api.rotateConnection(connection.id, apiKey.trim())).connection
        } else {
          saved = connection
        }
        saved = (await api.updateConnection(connection.id, {
          label: name.trim(),
          base_url: baseUrl,
          enabled,
        })).connection
      }
      onSave(saved)
    } catch (err) {
      setFormError(err instanceof Error ? err.message : '连接保存失败，请稍后重试。')
    } finally {
      setLoading(false)
    }
  }

  return (
    <Modal
      open={open}
      onClose={onClose}
      title={connection ? '编辑自由上游' : '添加自由上游'}
      description={connection ? '更新连接名称、启用状态或轮换上游凭据。' : '凭据通过验证后才会保存，完整 Key 保存后不可读回。'}
      variant="drawer"
      width={580}
      dismissible={!loading}
      footer={
        <>
          <Button onClick={onClose} disabled={loading}>取消</Button>
          <Button
            variant="primary"
            type="submit"
            form="connection-form"
            loading={loading}
            disabled={provider === 'chatgpt' && !customProvider && !connection}
          >
            {provider === 'chatgpt' && !customProvider && !connection ? '等待账号授权' : loading ? '正在验证' : '验证并保存'}
          </Button>
        </>
      }
    >
      <form id="connection-form" className="drawer-form" onSubmit={submit} noValidate>
        {formError && <div className="inline-alert inline-alert--danger" role="alert">{formError}</div>}
        <fieldset className="fieldset-reset">
          <legend className="field-label-row">Provider</legend>
          <div className="provider-selector">
            {(['openai', 'deepseek'] as Provider[]).map((item) => (
              <button
                type="button"
                key={item}
                className={!customProvider && provider === item ? 'is-selected' : undefined}
                disabled={Boolean(connection)}
                onClick={() => resetForProvider(item)}
              >
                <ProviderMark provider={item} size="lg" />
                <span><strong>{providerLabel(item)}</strong><small>{item === 'openai' ? 'OpenAI 兼容协议' : 'DeepSeek 协议'}</small></span>
                {!customProvider && provider === item && <CheckCircle size={18} weight="fill" />}
              </button>
            ))}
            <button
              type="button"
              className={!customProvider && provider === 'chatgpt' ? 'is-selected' : undefined}
              disabled={Boolean(connection)}
              onClick={() => { resetForProvider('chatgpt'); setChatgptLogin(null); setChatgptError(''); window.setTimeout(() => void startChatGPTLogin(), 0) }}
            >
              <ProviderMark provider="chatgpt" size="lg" />
              <span><strong>ChatGPT 账号</strong><small>Pro 订阅 OAuth</small></span>
              {!customProvider && provider === 'chatgpt' && <CheckCircle size={18} weight="fill" />}
            </button>
            <button
              type="button"
              className={customProvider ? 'is-selected' : undefined}
              disabled={Boolean(connection)}
              onClick={() => resetForProvider('custom')}
            >
              <ProviderMark provider="custom" size="lg" />
              <span><strong>自定义</strong><small>OpenAI 兼容协议</small></span>
              {customProvider && <CheckCircle size={18} weight="fill" />}
            </button>
          </div>
        </fieldset>

        {provider === 'chatgpt' && !customProvider && (
          <div className="inline-alert inline-alert--info" role="status">
            <Key size={17} weight="duotone" aria-hidden="true" />
            <div>
              <strong>ChatGPT 账号登录</strong>
              <p>
                {connection
                  ? '现有账号凭据需要更新时，可在这里重新完成 ChatGPT 授权，模型路由和连接设置会保留。'
                  : '浏览器会打开 ChatGPT 授权页。登录后，本窗口会自动创建连接。'}
              </p>
              {chatgptLogin && (
                <p className="mono">
                  验证码：{chatgptLogin.userCode} ·{' '}
                  <a href={chatgptLogin.verificationUri} target="_blank" rel="noreferrer">打开授权页面</a>
                </p>
              )}
              {chatgptError && <p>{chatgptError}</p>}
              <Button size="sm" onClick={() => void startChatGPTLogin()} loading={chatgptBusy}>
                {connection ? '重新授权 ChatGPT' : '重新发起授权'}
              </Button>
            </div>
          </div>
        )}

        {customProvider && (
          <Field
            label="Provider ID"
            htmlFor="connection-provider-id"
            error={errors.provider}
            hint="作为公开模型 ID 前缀，例如 moonshot 或 my-relay。仅支持小写字母、数字、点、下划线和短横线。"
          >
            <TextInput
              id="connection-provider-id"
              className="mono"
              autoComplete="off"
              spellCheck={false}
              placeholder="my-provider"
              value={customProviderID}
              disabled={Boolean(connection)}
              onChange={(event) => setCustomProviderID(event.target.value)}
            />
          </Field>
        )}

        <Field label="连接名称" htmlFor="connection-name" error={errors.name}>
          <TextInput
            id="connection-name"
            placeholder="例如：主工作区"
            value={name}
            onChange={(event) => setName(event.target.value)}
          />
        </Field>

        {provider !== 'chatgpt' && !customProvider && (
          <Field
            label="API Key"
            htmlFor="connection-key"
            error={errors.apiKey}
            hint={connection ? '留空表示保留当前密钥。输入新值将立即轮换。' : '仅允许粘贴。保存后不会再次展示完整值。'}
          >
            <div className="input-with-action">
              <TextInput
                id="connection-key"
                type="password"
                autoComplete="off"
                placeholder={connection ? '输入新 Key 以轮换' : 'sk-...'}
                value={apiKey}
                onChange={(event) => setApiKey(event.target.value)}
              />
              <span className="input-trailing-label">加密</span>
            </div>
          </Field>
        )}

        <Field
          label="Base URL"
          htmlFor="connection-base-url"
          error={errors.baseUrl}
          hint="支持官方地址或兼容中转地址。公网部署要求 HTTPS；开发环境可开启 ALLOW_PRIVATE_PROVIDER_URLS 使用 HTTP 或本地上游。"
        >
          <TextInput
            id="connection-base-url"
            className="mono"
            type="url"
            inputMode="url"
            autoComplete="url"
            spellCheck={false}
            value={baseUrl}
            onChange={(event) => setBaseUrl(event.target.value)}
            disabled={provider === 'chatgpt' && !customProvider}
          />
        </Field>

        <div className="switch-row">
          <div>
            <strong>启用连接</strong>
            <p>停用后，使用此连接的访问密钥将无法转发请求。</p>
          </div>
          <Switch checked={enabled} onChange={setEnabled} label="启用连接" />
        </div>

        {loading && (
          <div className="validation-progress" role="status">
            <span className="spinner-orb" aria-hidden="true" />
            <div>
              <strong>正在验证凭据与模型目录</strong>
              <p>通常需要几秒钟，请保持页面打开。</p>
            </div>
          </div>
        )}
      </form>
    </Modal>
  )
}

function DeleteConnectionModal({
  connection,
  onClose,
  onConfirm,
  loading,
}: {
  connection: ModelConnection | null
  onClose: () => void
  onConfirm: () => void
  loading: boolean
}) {
  const [confirmation, setConfirmation] = useState('')

  useEffect(() => {
    if (!connection) setConfirmation('')
  }, [connection])

  return (
    <Modal
      open={Boolean(connection)}
      onClose={() => { setConfirmation(''); onClose() }}
      title="删除自由上游"
      description="这是不可撤销的凭据删除操作。"
      width={500}
      footer={
        <>
          <Button onClick={onClose}>取消</Button>
          <Button
            variant="danger"
            disabled={confirmation !== connection?.name}
            loading={loading}
            onClick={onConfirm}
          >
            删除连接
          </Button>
        </>
      }
    >
      {connection && (
        <div className="danger-dialog">
          <div className="inline-alert inline-alert--danger">
            <Warning size={18} weight="fill" aria-hidden="true" />
            <div>
              <strong>删除后无法恢复</strong>
              <p>连接凭据和模型配置会被移除。使用该连接的活动访问密钥将进入需处理状态。</p>
            </div>
          </div>
          <Field
            label={`输入“${connection.name}”以确认`}
            htmlFor="delete-connection-confirm"
          >
            <TextInput
              id="delete-connection-confirm"
              value={confirmation}
              onChange={(event) => setConfirmation(event.target.value)}
              autoComplete="off"
            />
          </Field>
        </div>
      )}
    </Modal>
  )
}

export function ConnectionDetailPage({
  connectionId,
  connections,
  setConnections,
  navigate,
  notify,
}: {
  connectionId: string
  connections: ModelConnection[]
  setConnections: Dispatch<SetStateAction<ModelConnection[]>>
  navigate: (path: string) => void
  notify: (title: string, description?: string, tone?: 'success' | 'danger' | 'info') => void
}) {
  const connection = connections.find((item) => item.id === connectionId)
  const [formOpen, setFormOpen] = useState(false)
  const [deleteOpen, setDeleteOpen] = useState(false)
  const [verifying, setVerifying] = useState(false)
  const [deletingBusy, setDeletingBusy] = useState(false)

  if (!connection) {
    return (
      <div className="page-stack">
        <EmptyState
          icon={Warning}
          title="自由上游不存在"
          description="它可能已被删除，或链接中的连接 ID 不正确。"
          action={<Button variant="primary" onClick={() => navigate('/app/connections')}>返回自由上游</Button>}
        />
      </div>
    )
  }

  const current = connection
  const modelList = current.enabledModels

  async function verify() {
    setVerifying(true)
    setConnections((items) => items.map((item) => item.id === current.id ? { ...item, status: 'validating' } : item))
    try {
      const result = await api.verifyConnection(current.id)
      setConnections((items) => items.map((item) => item.id === current.id ? result.connection : item))
      notify('连接验证成功', '凭据、模型目录和上游连通性均正常。')
    } catch (err) {
      setConnections((items) => items.map((item) => item.id === current.id ? { ...item, status: 'action-needed' } : item))
      notify('连接验证失败', err instanceof Error ? err.message : '请检查上游凭据和网络。', 'danger')
    } finally {
      setVerifying(false)
    }
  }

  function save(updated: ModelConnection) {
    setConnections((items) => items.map((item) => (item.id === updated.id ? updated : item)))
    setFormOpen(false)
    notify('连接已更新')
  }

  async function remove() {
    setDeletingBusy(true)
    try {
      await api.deleteConnection(current.id)
      setConnections((items) => items.filter((item) => item.id !== current.id))
      setDeleteOpen(false)
      notify('连接已删除', `${current.name} 的加密凭据已移除。`, 'info')
      navigate('/app/connections')
    } catch (err) {
      notify('删除连接失败', err instanceof Error ? err.message : '请稍后重试。', 'danger')
    } finally {
      setDeletingBusy(false)
    }
  }

  return (
    <div className="page-stack">
      <button type="button" className="back-link" onClick={() => navigate('/app/connections')}>
        <ArrowLeft size={16} /> 返回自由上游
      </button>
      <PageHeader
        eyebrow={providerLabel(connection.provider)}
        title={connection.name}
                actions={
          <>
            <Button variant="secondary" icon={ArrowsClockwise} loading={verifying} onClick={verify}>验证连接</Button>
            <Button variant="primary" icon={PencilSimple} onClick={() => setFormOpen(true)}>编辑连接</Button>
          </>
        }
      />

      <div className="connection-detail-grid">
        <Card className="connection-info-card">
          <div className="connection-detail-identity">
            <ProviderMark provider={connection.provider} size="lg" />
            <div>
              <ConnectionStatusBadge status={connection.status} />
              <span>最近验证 {connection.lastVerified}</span>
            </div>
          </div>
          <dl className="detail-list detail-list--roomy">
            <div><dt>Provider</dt><dd>{providerLabel(connection.provider)}</dd></div>
            <div><dt>API Key</dt><dd className="mono">{connection.maskedKey}</dd></div>
            <div><dt>Base URL</dt><dd className="mono">{connection.baseUrl}</dd></div>
            <div><dt>凭据状态</dt><dd><span className="inline-check"><ShieldCheck size={15} /> 已加密</span></dd></div>
          </dl>
        </Card>

        <Card className="connection-usage-card">
          <div className="card-heading-row"><div><h2>最近 24 小时</h2><p>连接级用量摘要</p></div></div>
          <div className="connection-usage-metrics">
            <div><span>请求</span><strong>{connection.requestCount24h.toLocaleString('zh-CN')}</strong></div>
            <div><span>错误</span><strong className={connection.errorCount24h > 0 ? 'text-warning' : undefined}>{connection.errorCount24h}</strong></div>
            <div><span>可用模型</span><strong>{connection.enabledModels.length}</strong></div>
            <div><span>P95 延迟</span><strong>{connection.latencyP95 ? `${connection.latencyP95.toLocaleString('zh-CN')}ms` : '—'}</strong></div>
          </div>
          <div className="data-note">
            <Clock size={18} weight="duotone" />
            <span>{connection.lastErrorClass ? `最近错误：${connection.lastErrorClass}` : '最近没有记录到连接级错误。'}</span>
          </div>
        </Card>
      </div>

      <Card className="table-card">
        <div className="card-heading-row table-card-heading">
          <div><h2>可用模型</h2><p>平台为这个 Provider 启用的公共模型。访问密钥还可进一步缩小模型范围。</p></div>
          <span>{connection.enabledModels.length} 个已启用</span>
        </div>
        <div className="table-wrap">
          <table className="data-table responsive-table">
            <thead><tr><th>模型</th><th>Provider</th><th>协议</th><th>状态</th></tr></thead>
            <tbody>
              {modelList.map((model) => (
                <tr key={model}>
                  <td data-label="模型"><span className="mono">{model}</span></td>
                  <td data-label="Provider">{providerLabel(connection.provider)}</td>
                  <td data-label="协议">Responses</td>
                  <td data-label="状态"><span className={connection.enabled ? 'request-status request-status--success' : 'request-status request-status--warning'}><span />{connection.enabled ? '可用' : '连接已停用'}</span></td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </Card>

      <Card className="connection-api-card">
        <div className="card-heading-row">
          <div><h2>调用示例</h2><p>客户端应使用网关统一入口和单独签发的访问密钥。</p></div>
          <Button variant="ghost" size="sm" icon={CopySimple} onClick={() => void navigator.clipboard.writeText(connection.enabledModels[0] ?? '')}>复制模型 ID</Button>
        </div>
        <pre className="connection-code"><code>{`curl ${BASE_URL}/responses \\\n  -H "Authorization: Bearer sk_syn_live_..." \\\n  -H "Content-Type: application/json" \\\n  -d '{"model":"${connection.enabledModels[0] ?? 'openai/gpt-5.1'}","input":"Hello"}'`}</code></pre>
      </Card>

      <Card className="danger-zone">
        <div>
          <h2>删除连接</h2>
          <p>移除加密凭据和模型配置。依赖该连接的访问密钥会立即失去可用模型。</p>
        </div>
        <Button variant="danger-soft" icon={Trash} onClick={() => setDeleteOpen(true)}>删除连接</Button>
      </Card>

      <ConnectionFormDrawer
        open={formOpen}
        connection={connection}
        onClose={() => setFormOpen(false)}
        onSave={save}
      />
      <DeleteConnectionModal
        connection={deleteOpen ? connection : null}
        onClose={() => setDeleteOpen(false)}
        onConfirm={remove}
        loading={deletingBusy}
      />
    </div>
  )
}








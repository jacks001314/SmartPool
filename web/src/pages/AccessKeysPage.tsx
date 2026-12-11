import {
  CheckCircle,
  Clock,
  Copy,
  DotsThree,
  Eye,
  Key,
  Lightning,
  Plus,
  ShieldCheck,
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
import { api, type UsageSummary } from '../api'
import {
  AccessKeyStatusBadge,
  Button,
  Card,
  CodeBlock,
  EmptyState,
  Field,
  Modal,
  PageHeader,
  SearchInput,
  Select,
  Switch,
  TextInput,
} from '../components/ui'
import { BASE_URL } from '../data'
import type { AccessKey, AccessKeyStatus, ModelOption } from '../types'

export function AccessKeysPage({
  accessKeys,
  setAccessKeys,
  models,
  summary,
  notify,
  initialKeyId,
}: {
  accessKeys: AccessKey[]
  setAccessKeys: Dispatch<SetStateAction<AccessKey[]>>
  models: ModelOption[]
  summary: UsageSummary | null
  notify: (title: string, description?: string, tone?: 'success' | 'danger' | 'info') => void
  initialKeyId?: string
}) {
  const [search, setSearch] = useState('')
  const [statusFilter, setStatusFilter] = useState<'all' | AccessKeyStatus>('all')
  const [createOpen, setCreateOpen] = useState(false)
  const [pendingKey, setPendingKey] = useState<AccessKey | null>(null)
  const [revealedSecret, setRevealedSecret] = useState<string | null>(null)
  const [detailKey, setDetailKey] = useState<AccessKey | null>(
    () => accessKeys.find((key) => key.id === initialKeyId) ?? null,
  )
  const [revokeKey, setRevokeKey] = useState<AccessKey | null>(null)
  const [revoking, setRevoking] = useState(false)

  useEffect(() => {
    if (initialKeyId) {
      setDetailKey(accessKeys.find((key) => key.id === initialKeyId) ?? null)
    }
  }, [accessKeys, initialKeyId])

  const filtered = useMemo(() => {
    const query = search.trim().toLowerCase()
    return accessKeys.filter((key) => {
      const matchesSearch =
        !query ||
        key.name.toLowerCase().includes(query) ||
        key.prefix.toLowerCase().includes(query)
      const matchesStatus = statusFilter === 'all' || key.status === statusFilter
      return matchesSearch && matchesStatus
    })
  }, [accessKeys, search, statusFilter])

  function prepareKey(key: AccessKey, secret: string) {
    setPendingKey(key)
    setRevealedSecret(secret)
    setCreateOpen(false)
  }

  function finishSecretModal() {
    if (!pendingKey) return
    setAccessKeys((items) => [pendingKey, ...items])
    notify('访问密钥已创建', `${pendingKey.name} 现在可以调用已授权的模型。`)
    setPendingKey(null)
    setRevealedSecret(null)
  }

  async function revoke() {
    if (!revokeKey) return
    const target = revokeKey
    setRevoking(true)
    try {
      await api.revokeAccessKey(target.id)
      setAccessKeys((items) => items.map((key) => key.id === target.id ? { ...key, status: 'revoked' } : key))
      setDetailKey(null)
      setRevokeKey(null)
      notify('访问密钥已撤销', '下一次使用该密钥的请求会立即失败。', 'info')
    } catch (err) {
      notify('撤销失败', err instanceof Error ? err.message : '请稍后重试。', 'danger')
    } finally {
      setRevoking(false)
    }
  }

  return (
    <div className="page-stack">
      <PageHeader
        title="访问密钥"
        actions={<Button variant="primary" icon={Plus} onClick={() => setCreateOpen(true)}>创建访问密钥</Button>}
      />

      <div className="summary-strip" aria-label="访问密钥概览">
        <div><span>可用密钥</span><strong>{accessKeys.filter((key) => key.status === 'active' || key.status === 'expiring').length}</strong></div>
        <div><span>近 30 天请求</span><strong>{(summary?.requests ?? 0).toLocaleString('zh-CN')}</strong></div>
        <div><span>估算费用</span><strong>${(summary?.cost ?? 0).toFixed(2)}</strong></div>
        <div><span>需要轮换</span><strong className="text-warning">{accessKeys.filter((key) => key.status === 'expiring').length}</strong></div>
      </div>

      <Card className="table-card">
        <div className="table-toolbar">
          <SearchInput
            value={search}
            onChange={setSearch}
            placeholder="搜索名称或密钥前缀"
            label="搜索访问密钥"
          />
          <div className="toolbar-actions">
            <Select
              aria-label="按访问密钥状态筛选"
              value={statusFilter}
              onChange={(event) => setStatusFilter(event.target.value as typeof statusFilter)}
            >
              <option value="all">全部状态</option>
              <option value="active">可用</option>
              <option value="expiring">即将到期</option>
              <option value="expired">已过期</option>
              <option value="revoked">已撤销</option>
            </Select>
          </div>
        </div>

        {filtered.length === 0 ? (
          <EmptyState
            icon={Key}
            title={accessKeys.length === 0 ? '还没有访问密钥' : '没有匹配的访问密钥'}
            description={
              accessKeys.length === 0
                ? '创建第一把 Agent 密钥。'
                : '调整筛选条件。'
            }
            action={
              accessKeys.length === 0 ? (
                <Button variant="primary" icon={Plus} onClick={() => setCreateOpen(true)}>创建访问密钥</Button>
              ) : (
                <Button onClick={() => { setSearch(''); setStatusFilter('all') }}>清除筛选</Button>
              )
            }
          />
        ) : (
          <div className="table-wrap">
            <table className="data-table responsive-table keys-table">
              <thead>
                <tr>
                  <th>名称</th>
                  <th>密钥前缀</th>
                  <th>模型范围</th>
                  <th>本月预算</th>
                  <th>限制</th>
                  <th>状态</th>
                  <th>操作</th>
                </tr>
              </thead>
              <tbody>
                {filtered.map((key) => (
                  <tr key={key.id}>
                    <td data-label="名称">
                      <div className="key-name-cell">
                        <span className="key-icon"><Key size={17} weight="duotone" /></span>
                        <div>
                          <button type="button" className="table-primary-link" onClick={() => setDetailKey(key)}>
                            {key.name}
                          </button>
                          <span>{key.lastUsed === '刚刚' ? '刚刚使用' : `最近使用 ${key.lastUsed}`}</span>
                        </div>
                      </div>
                    </td>
                    <td data-label="密钥前缀"><span className="mono key-prefix">{key.prefix}••••</span></td>
                    <td data-label="模型范围">
                      <span className="truncate-cell">
                        {key.models.length === 1 && key.models[0] === '全部可用模型'
                          ? '全部可用模型'
                          : key.models.join(' · ')}
                      </span>
                    </td>
                    <td data-label="本月预算">
                      {key.budget === null ? (
                        <span className="muted-cell">不限额</span>
                      ) : (
                        <div className="budget-cell">
                          <span>${key.used.toFixed(2)} / ${key.budget.toFixed(2)}</span>
                          <div className="budget-track" aria-hidden="true"><span style={{ width: `${Math.min((key.used / key.budget) * 100, 100)}%` }} /></div>
                        </div>
                      )}
                    </td>
                    <td data-label="限制">
                      <div className="stacked-cell">
                        <span>{key.rpm} RPM</span>
                        <span>并发 {key.concurrency}</span>
                      </div>
                    </td>
                    <td data-label="状态">
                      <div className="stacked-cell">
                        <AccessKeyStatusBadge status={key.status} />
                        <span>{key.expiresAt ? `到期 ${key.expiresAt.replace('T', ' ').slice(0, 16)}` : '永不过期'}</span>
                      </div>
                    </td>
                    <td data-label="操作">
                      <div className="row-actions">
                        <Button variant="ghost" size="sm" onClick={() => setDetailKey(key)}>详情</Button>
                        <details className="action-menu">
                          <summary aria-label={`${key.name} 更多操作`}><DotsThree size={20} weight="bold" /></summary>
                          <div className="action-menu-panel">
                            <button type="button" onClick={() => setDetailKey(key)}><Eye size={16} /> 查看密钥详情</button>
                            <button type="button" onClick={() => { setCreateOpen(true); notify('填写新的密钥配置', '创建后先切换客户端，再撤销旧密钥。', 'info') }}><ShieldCheck size={16} /> 创建替代密钥</button>
                            {(key.status === 'active' || key.status === 'expiring') && (
                              <button type="button" className="danger-action" onClick={() => setRevokeKey(key)}><Trash size={16} /> 撤销密钥</button>
                            )}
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

      <CreateKeyModal
        open={createOpen}
        onClose={() => setCreateOpen(false)}
        onCreated={prepareKey}
        models={models}
        notify={notify}
      />

      <SecretModal
        accessKey={pendingKey}
        secret={revealedSecret}
        onClose={finishSecretModal}
        notify={notify}
        models={models}
      />

      <KeyDetailDrawer
        accessKey={detailKey}
        onClose={() => setDetailKey(null)}
        onRevoke={(key) => {
          setDetailKey(null)
          setRevokeKey(key)
        }}
      />

      <RevokeKeyModal
        accessKey={revokeKey}
        onClose={() => setRevokeKey(null)}
        onConfirm={revoke}
        loading={revoking}
      />
    </div>
  )
}

function CreateKeyModal({
  open,
  onClose,
  onCreated,
  models,
  notify,
}: {
  open: boolean
  onClose: () => void
  onCreated: (key: AccessKey, secret: string) => void
  models: ModelOption[]
  notify: (title: string, description?: string, tone?: 'success' | 'danger' | 'info') => void
}) {
  const [name, setName] = useState('')
  const [allModels, setAllModels] = useState(true)
  const [allowedModels, setAllowedModels] = useState<string[]>(models.slice(0, 1).map((model) => model.id))
  const [budget, setBudget] = useState('')
  const [rpm, setRpm] = useState('60')
  const [concurrency, setConcurrency] = useState('2')
  const [expiresAt, setExpiresAt] = useState('')
  const [loading, setLoading] = useState(false)
  const [errors, setErrors] = useState<Record<string, string>>({})

  function toggleModel(modelId: string) {
    setAllowedModels((items) => items.includes(modelId) ? items.filter((id) => id !== modelId) : [...items, modelId])
  }

  function resetAndClose() {
    setName('')
    setAllModels(true)
    setAllowedModels(models.slice(0, 1).map((model) => model.id))
    setBudget('')
    setRpm('60')
    setConcurrency('2')
    setExpiresAt('')
    setErrors({})
    onClose()
  }

  async function submit(event: FormEvent) {
    event.preventDefault()
    const nextErrors: Record<string, string> = {}
    if (!name.trim()) nextErrors.name = '请输入便于识别的密钥名称。'
    if (!allModels && allowedModels.length === 0) nextErrors.models = '至少选择一个允许的模型。'
    if (Number(rpm) < 1 || Number(rpm) > 600) nextErrors.rpm = 'RPM 需要在 1 到 600 之间。'
    if (Number(concurrency) < 1 || Number(concurrency) > 20) nextErrors.concurrency = '并发需要在 1 到 20 之间。'
    setErrors(nextErrors)
    if (Object.keys(nextErrors).length > 0) return
    setLoading(true)
    try {
      const result = await api.createAccessKey({
        name: name.trim(),
        allowed_models: allModels ? [] : allowedModels,
        monthly_budget_micros: budget.trim() === '' ? null : Math.round(Number(budget) * 1_000_000),
        rpm_limit: Number(rpm),
        concurrency_limit: Number(concurrency),
        expires_at: expiresAt ? new Date(expiresAt).toISOString() : null,
      })
      resetAndClose()
      onCreated(result.access_key, result.secret)
    } catch (err) {
      const message = err instanceof Error ? err.message : '访问密钥创建失败，请稍后重试。'
      setErrors({ form: message })
      notify('创建访问密钥失败', message, 'danger')
    } finally {
      setLoading(false)
    }
  }

  return (
    <Modal
      open={open}
      onClose={resetAndClose}
      title="创建访问密钥"
      description="为单独的客户端或环境签发密钥，并按需要限制模型与速率。"
      width={600}
      dismissible={!loading}
      footer={
        <>
          <Button onClick={resetAndClose} disabled={loading}>取消</Button>
          <Button
            variant="primary"
            type="submit"
            form="create-key-form"
            loading={loading}
          >
            {loading ? '正在创建' : '创建密钥'}
          </Button>
        </>
      }
    >
      <form id="create-key-form" className="modal-form" onSubmit={submit} noValidate>
        {errors.form && <div className="inline-alert inline-alert--danger" role="alert">{errors.form}</div>}
        <Field label="名称" htmlFor="key-name" error={errors.name} hint="例如：Syntropy Desktop、CI、CLI。">
          <TextInput
            id="key-name"
            value={name}
            onChange={(event) => setName(event.target.value)}
            placeholder="输入密钥名称"
          />
        </Field>

        <div className="switch-row switch-row--bordered">
          <div>
            <strong>允许全部可用模型</strong>
            <p>后续新增的模型也会自动包含在此密钥范围内。</p>
          </div>
          <Switch checked={allModels} onChange={setAllModels} label="允许全部可用模型" />
        </div>

        {!allModels && (
          <fieldset className="fieldset-reset">
            <legend className="field-label-row">允许的模型 <span>{allowedModels.length} 个已选择</span></legend>
            {errors.models && <p className="field-error">{errors.models}</p>}
            <div className="model-selector model-selector--compact">
              {models.map((model) => (
                <label key={model.id} className={allowedModels.includes(model.id) ? 'is-selected' : undefined}>
                  <input type="checkbox" checked={allowedModels.includes(model.id)} onChange={() => toggleModel(model.id)} />
                  <span><strong>{model.label}</strong><small className="mono">{model.id}</small></span>
                  <span className="check-box">{allowedModels.includes(model.id) && <CheckCircle size={16} weight="fill" />}</span>
                </label>
              ))}
            </div>
          </fieldset>
        )}

        <div className="form-grid form-grid--two">
          <Field label="月预算" htmlFor="key-budget" optional hint="到达估算上限时停止新请求，上游费用仍由 Provider 账户结算。">
            <div className="input-prefix-wrap">
              <span>$</span>
              <TextInput
                id="key-budget"
                type="number"
                min="0"
                step="0.01"
                value={budget}
                onChange={(event) => setBudget(event.target.value)}
                placeholder="不限额"
              />
            </div>
          </Field>
          <Field label="到期时间" htmlFor="key-expiry" optional>
            <TextInput
              id="key-expiry"
              type="datetime-local"
              value={expiresAt}
              onChange={(event) => setExpiresAt(event.target.value)}
            />
          </Field>
          <Field label="每分钟请求" htmlFor="key-rpm" error={errors.rpm}>
            <div className="input-suffix-wrap">
              <TextInput
                id="key-rpm"
                type="number"
                min="1"
                max="600"
                value={rpm}
                onChange={(event) => setRpm(event.target.value)}
              />
              <span>RPM</span>
            </div>
          </Field>
          <Field label="并发请求" htmlFor="key-concurrency" error={errors.concurrency}>
            <div className="input-suffix-wrap">
              <TextInput
                id="key-concurrency"
                type="number"
                min="1"
                max="20"
                value={concurrency}
                onChange={(event) => setConcurrency(event.target.value)}
              />
              <span>个</span>
            </div>
          </Field>
        </div>

        <div className="readonly-setting">
          <span><ShieldCheck size={17} weight="duotone" /> 允许协议</span>
          <strong>Responses</strong>
          <small>首版固定</small>
        </div>
      </form>
    </Modal>
  )
}

function SecretModal({
  accessKey,
  secret,
  onClose,
  notify,
  models,
}: {
  accessKey: AccessKey | null
  secret: string | null
  onClose: () => void
  notify: (title: string, description?: string, tone?: 'success' | 'danger' | 'info') => void
  models: ModelOption[]
}) {
  const [acknowledged, setAcknowledged] = useState(false)
  const [tab, setTab] = useState<'syntropy' | 'curl'>('syntropy')
  const defaultModel = accessKey?.allowedModels?.[0] ?? models[0]?.id ?? 'openai/gpt-5.1'

  const syntropyConfig = `[model_providers.syntropy]\nname = "Syntropy Model Gateway"\nbase_url = "${BASE_URL}"\nenv_key = "SYNTROPY_API_KEY"\nwire_api = "responses"\n\nmodel = "${defaultModel}"\nmodel_provider = "syntropy"`
  const curl = `export SYNTROPY_API_KEY="${secret ?? ''}"\n\ncurl ${BASE_URL}/responses \\\n  -H "Authorization: Bearer ${secret ?? ''}" \\\n  -H "Content-Type: application/json" \\\n  -d '{"model":"${defaultModel}","input":"Hello from Syntropy"}'`

  function close() {
    setAcknowledged(false)
    setTab('syntropy')
    onClose()
  }

  return (
    <Modal
      open={Boolean(accessKey && secret)}
      onClose={close}
      title="访问密钥已创建"
      description="完整密钥只显示这一次。离开此对话框后将无法恢复。"
      width={680}
      dismissible={acknowledged}
      footer={
        <>
          <label className="checkbox-label">
            <input
              type="checkbox"
              checked={acknowledged}
              onChange={(event) => setAcknowledged(event.target.checked)}
            />
            <span>我已将密钥保存到安全位置</span>
          </label>
          <Button variant="primary" onClick={close} disabled={!acknowledged}>完成</Button>
        </>
      }
    >
      <div className="secret-dialog">
        <div className="inline-alert inline-alert--warning" role="alert">
          <Warning size={18} weight="fill" aria-hidden="true" />
          <div>
            <strong>现在复制你的密钥</strong>
            <p>为了安全，关闭对话框后，控制台只能显示密钥前缀。</p>
          </div>
        </div>

        <Field label="完整访问密钥" htmlFor="revealed-secret">
          <div className="secret-value">
            <input id="revealed-secret" className="mono" readOnly value={secret ?? ''} />
            <Button
              variant="secondary"
              icon={Copy}
              onClick={async () => {
                await navigator.clipboard.writeText(secret ?? '')
                notify('完整密钥已复制', '下一条请求即可使用这把密钥。')
              }}
            >
              复制
            </Button>
          </div>
        </Field>

        <div className="secret-endpoint">
          <span>Base URL</span>
          <div>
            <code className="mono">{BASE_URL}</code>
            <Button
              variant="ghost"
              size="sm"
              icon={Copy}
              onClick={async () => {
                await navigator.clipboard.writeText(BASE_URL)
                notify('Base URL 已复制')
              }}
            >
              复制
            </Button>
          </div>
        </div>

        <div className="code-tabs">
          <button type="button" className={tab === 'syntropy' ? 'is-active' : undefined} onClick={() => setTab('syntropy')}>
            Syntropy / CLI 配置
          </button>
          <button type="button" className={tab === 'curl' ? 'is-active' : undefined} onClick={() => setTab('curl')}>
            curl 示例
          </button>
        </div>
        <CodeBlock
          code={tab === 'syntropy' ? syntropyConfig : curl}
          language={tab === 'syntropy' ? 'toml' : 'shell'}
          onCopied={notify}
        />
        <div className="secret-meta">
          <span><Key size={15} /> {accessKey?.name}</span>
          <span><Lightning size={15} /> {accessKey?.rpm} RPM · 并发 {accessKey?.concurrency}</span>
        </div>
      </div>
    </Modal>
  )
}

function KeyDetailDrawer({
  accessKey,
  onClose,
  onRevoke,
}: {
  accessKey: AccessKey | null
  onClose: () => void
  onRevoke: (key: AccessKey) => void
}) {
  return (
    <Modal
      open={Boolean(accessKey)}
      onClose={onClose}
      title={accessKey?.name ?? '访问密钥详情'}
      description="查看权限、预算占用与限流配置。密钥值不会再次显示。"
      variant="drawer"
      width={560}
      footer={
        <>
          <Button onClick={onClose}>关闭</Button>
          {accessKey && accessKey.status !== 'revoked' && (
            <Button variant="danger-soft" icon={Trash} onClick={() => onRevoke(accessKey)}>
              撤销密钥
            </Button>
          )}
        </>
      }
    >
      {accessKey && (
        <div className="detail-drawer-content">
          <div className="detail-status-line">
            <AccessKeyStatusBadge status={accessKey.status} />
            <span className="mono">{accessKey.prefix}••••</span>
          </div>

          <div className="detail-metric-grid">
            <div><span>本月请求</span><strong>{accessKey.requestsThisMonth}</strong></div>
            <div><span>估算费用</span><strong>${accessKey.used.toFixed(2)}</strong></div>
            <div><span>RPM</span><strong>{accessKey.rpm}</strong></div>
            <div><span>并发</span><strong>{accessKey.concurrency}</strong></div>
          </div>

          <section className="detail-section">
            <h3>预算占用</h3>
            {accessKey.budget === null ? (
              <div className="budget-unlimited"><ShieldCheck size={18} /> 未设置月预算上限</div>
            ) : (
              <div className="detail-budget">
                <div><span>${accessKey.used.toFixed(2)}</span><span>上限 ${accessKey.budget.toFixed(2)}</span></div>
                <div className="budget-track budget-track--large"><span style={{ width: `${Math.min((accessKey.used / accessKey.budget) * 100, 100)}%` }} /></div>
                <p>${Math.max(accessKey.budget - accessKey.used, 0).toFixed(2)} USD 可用额度</p>
              </div>
            )}
          </section>

          <section className="detail-section">
            <h3>权限</h3>
            <dl className="detail-list">
              <div><dt>允许模型</dt><dd>{accessKey.models.join('、')}</dd></div>
              <div><dt>允许协议</dt><dd>Responses</dd></div>
              <div><dt>到期时间</dt><dd>{accessKey.expiresAt ?? '永不过期'}</dd></div>
              <div><dt>最近使用</dt><dd>{accessKey.lastUsed}</dd></div>
            </dl>
          </section>

          <div className="inline-alert inline-alert--info">
            <Clock size={18} weight="duotone" aria-hidden="true" />
            <div>
              <strong>撤销后立即生效</strong>
              <p>客户端下一次请求会返回 401。已开始但未结束的流式请求会被终止。</p>
            </div>
          </div>
        </div>
      )}
    </Modal>
  )
}

function RevokeKeyModal({
  accessKey,
  onClose,
  onConfirm,
  loading,
}: {
  accessKey: AccessKey | null
  onClose: () => void
  onConfirm: () => void
  loading: boolean
}) {
  return (
    <Modal
      open={Boolean(accessKey)}
      onClose={onClose}
      title="撤销访问密钥"
      width={480}
      footer={
        <>
          <Button onClick={onClose}>取消</Button>
          <Button variant="danger" loading={loading} onClick={onConfirm}>确认撤销</Button>
        </>
      }
    >
      <div className="danger-dialog">
        <div className="inline-alert inline-alert--danger">
          <XCircle size={18} weight="fill" aria-hidden="true" />
          <div>
            <strong>“{accessKey?.name}”将立即失效</strong>
            <p>依赖这把密钥的 Agent 或自动化任务会收到未授权错误。该操作不可撤销。</p>
          </div>
        </div>
        <p className="confirm-copy">建议先在客户端替换为一把新密钥，再撤销当前密钥。</p>
      </div>
    </Modal>
  )
}





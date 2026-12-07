import {
  ArrowLeft,
  ArrowRight,
  Check,
  CheckCircle,
  Code,
  Key,
  Lightning,
  Plugs,
  ShieldCheck,
  Sparkle,
  Warning,
} from '@phosphor-icons/react'
import { useState, type Dispatch, type FormEvent, type SetStateAction } from 'react'
import { api } from '../api'
import {
  Button,
  Card,
  CodeBlock,
  CopyButton,
  Field,
  PageHeader,
  ProviderMark,
  StatusDot,
  TextInput,
} from '../components/ui'
import { BASE_URL, providerLabels } from '../data'
import type { AccessKey, ModelConnection, ModelOption, Provider, ProviderTemplate } from '../types'

const steps = [
  { number: 1, label: '连接 Provider', icon: Plugs },
  { number: 2, label: '选择默认模型', icon: Sparkle },
  { number: 3, label: '创建访问密钥', icon: Key },
]

export function OnboardingPage({
  connections,
  models,
  providers,
  setConnections,
  setAccessKeys,
  setModels,
  navigate,
  notify,
}: {
  connections: ModelConnection[]
  models: ModelOption[]
  providers: ProviderTemplate[]
  setConnections: Dispatch<SetStateAction<ModelConnection[]>>
  setAccessKeys: Dispatch<SetStateAction<AccessKey[]>>
  setModels: Dispatch<SetStateAction<ModelOption[]>>
  navigate: (path: string) => void
  notify: (title: string, description?: string, tone?: 'success' | 'danger' | 'info') => void
}) {
  const providerBaseURLs = Object.fromEntries(providers.map((item) => [item.id, item.base_url])) as Partial<Record<Provider, string>>
  const [step, setStep] = useState(connections.length > 0 ? 2 : 1)
  const [provider, setProvider] = useState<Provider>('openai')
  const [connectionName, setConnectionName] = useState('我的 OpenAI')
  const [apiKey, setApiKey] = useState('')
  const [baseUrl, setBaseUrl] = useState(providerBaseURLs.openai ?? 'https://api.openai.com/v1')
  const [availableModels, setAvailableModels] = useState<ModelOption[]>(models)
  const [model, setModel] = useState(models.find((item) => item.provider === 'openai')?.id ?? '')
  const [loadingConnection, setLoadingConnection] = useState(false)
  const [loadingKey, setLoadingKey] = useState(false)
  const [error, setError] = useState('')
  const [secret, setSecret] = useState<string | null>(null)
  const [savedSecret, setSavedSecret] = useState(false)

  const existingConnection = connections.find((item) => item.provider === provider)
  const providerConnectionCount = (providerID: Provider) => connections.filter((item) => item.provider === providerID).length
  const providerModels = availableModels.filter((item) => item.provider === provider)

  function changeProvider(nextProvider: Provider) {
    setProvider(nextProvider)
    setConnectionName(`我的 ${providerLabels[nextProvider]}`)
    setBaseUrl(providerBaseURLs[nextProvider] ?? (nextProvider === 'openai' ? 'https://api.openai.com/v1' : 'https://api.deepseek.com/v1'))
    const nextModel = availableModels.find((item) => item.provider === nextProvider)?.id ?? ''
    setModel(nextModel)
    setError('')
  }

  async function refreshModels() {
    try {
      const result = await api.listModels()
      setAvailableModels(result.data)
      setModels(result.data)
      if (!model) {
        const first = result.data.find((item) => item.provider === provider)
        if (first) setModel(first.id)
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : '无法读取模型目录。')
    }
  }

  async function validateConnection(event: FormEvent) {
    event.preventDefault()
    setError('')
    if (existingConnection) {
      await refreshModels()
      setStep(2)
      return
    }
    if (apiKey.trim().length < 12) {
      setError('请输入有效的 Provider API Key。')
      return
    }
    const normalizedBaseUrl = baseUrl.trim()
    try {
      const parsed = new URL(normalizedBaseUrl)
      if (parsed.protocol !== 'https:' && parsed.protocol !== 'http:') {
        throw new Error('unsupported protocol')
      }
    } catch {
      setError('请输入有效的 Base URL，例如 https://relay.example.com/v1。')
      return
    }
    setLoadingConnection(true)
    try {
      const result = await api.createConnection({
        provider,
        label: connectionName.trim(),
        api_key: apiKey.trim(),
        base_url: normalizedBaseUrl,
      })
      setConnections((items) => [result.connection, ...items])
      setApiKey('')
      await refreshModels()
      setStep(2)
      notify('连接验证成功', '凭据已加密保存，模型目录已载入。')
    } catch (err) {
      setError(err instanceof Error ? err.message : '连接验证失败，请检查凭据和上游网络。')
    } finally {
      setLoadingConnection(false)
    }
  }

  async function createKey() {
    if (!model) {
      setError('请先选择一个默认模型。')
      return
    }
    setError('')
    setLoadingKey(true)
    try {
      const result = await api.createAccessKey({
        name: 'Codex Desktop',
        allowed_models: [model],
        monthly_budget_micros: null,
        rpm_limit: 60,
        concurrency_limit: 2,
        expires_at: null,
      })
      setAccessKeys((items) => [result.access_key, ...items])
      setSecret(result.secret)
    } catch (err) {
      setError(err instanceof Error ? err.message : '访问密钥创建失败，请稍后重试。')
    } finally {
      setLoadingKey(false)
    }
  }

  function finish() {
    notify('接入完成', '可以从概览复制配置并发送第一个请求。')
    navigate('/app/overview')
  }

  const codexConfig = `[model_providers.syntropy]\nname = "Syntropy Model Gateway"\nbase_url = "${BASE_URL}"\nenv_key = "SYNTROPY_API_KEY"\nwire_api = "responses"\n\nmodel = "${model}"\nmodel_provider = "syntropy"`

  return (
    <div className="onboarding-page">
      <PageHeader
        eyebrow="首次接入"
        title="让你的模型准备就绪"
        description="连接 Provider、选择默认模型，再签发一把只属于当前客户端的访问密钥。"
        actions={<Button variant="ghost" onClick={() => navigate('/app/overview')}>暂时跳过</Button>}
      />

      <div className="onboarding-shell">
        <aside className="onboarding-steps" aria-label="接入步骤">
          <div className="onboarding-progress-head"><span>接入进度</span><strong>{Math.min(step, 3)} / 3</strong></div>
          <div className="onboarding-progress-track" aria-hidden="true"><span style={{ width: `${(step / 3) * 100}%` }} /></div>
          <ol>
            {steps.map(({ number, label, icon: Icon }) => (
              <li key={number} className={number === step ? 'is-current' : number < step ? 'is-complete' : undefined}>
                <span className="step-marker">{number < step ? <Check size={16} weight="bold" /> : <Icon size={17} weight="duotone" />}</span>
                <div><strong>{label}</strong><span>{number === step ? '当前步骤' : number < step ? '已完成' : '等待中'}</span></div>
              </li>
            ))}
          </ol>
          <div className="onboarding-assurance">
            <ShieldCheck size={20} weight="duotone" />
            <div><strong>凭据归你所有</strong><p>上游 Key 加密保存，控制台和日志都不会展示完整值。</p></div>
          </div>
        </aside>

        <Card className="onboarding-content">
          {error && <div className="inline-alert inline-alert--danger" role="alert"><Warning size={18} weight="fill" /><div><strong>操作未完成</strong><p>{error}</p></div></div>}

          {step === 1 && (
            <form onSubmit={validateConnection}>
              <div className="onboarding-step-head">
                <span>步骤 1</span>
                <h2>连接你的模型 Provider</h2>
                <p>连接 OpenAI 或 DeepSeek 官方 API，也可以填写公开的兼容中转地址。需要同时接入多个模型或多个上游时，可在“设置 → 高级”中继续管理自有上游。</p>
              </div>
              <div className="provider-selector provider-selector--large">
                {(['openai', 'deepseek'] as Provider[]).map((item) => (
                  <button type="button" key={item} className={provider === item ? 'is-selected' : undefined} onClick={() => changeProvider(item)}>
                    <ProviderMark provider={item} size="lg" />
                    <span><strong>{providerLabels[item]}</strong><small>{providerConnectionCount(item) > 0 ? `已连接 ${providerConnectionCount(item)} 条，可继续` : '官方 / 兼容 API'}</small></span>
                    {provider === item && <CheckCircle size={19} weight="fill" />}
                  </button>
                ))}
              </div>
              {existingConnection ? (
                <div className="inline-alert inline-alert--info">
                  <ShieldCheck size={18} weight="duotone" />
                  <div><strong>{providerLabels[provider]} 已连接</strong><p>{existingConnection.name} 当前状态为 {existingConnection.status}，上游地址为 <span className="mono">{existingConnection.baseUrl}</span>。</p></div>
                </div>
              ) : (
                <div className="form-grid form-grid--two onboarding-fields">
                  <Field label="连接名称" htmlFor="onboarding-name">
                    <TextInput id="onboarding-name" value={connectionName} onChange={(event) => setConnectionName(event.target.value)} maxLength={100} />
                  </Field>
                  <Field label="API Key" htmlFor="onboarding-key" hint="保存后不可读回。">
                    <TextInput id="onboarding-key" type="password" autoComplete="off" placeholder="sk-..." value={apiKey} onChange={(event) => setApiKey(event.target.value)} />
                  </Field>
                  <div className="onboarding-base-field">
                    <Field label="Base URL" htmlFor="onboarding-base-url" hint="支持官方地址或兼容中转地址。公网部署要求 HTTPS，路径通常以 /v1 结尾。">
                      <TextInput
                        id="onboarding-base-url"
                        className="mono"
                        type="url"
                        inputMode="url"
                        autoComplete="url"
                        spellCheck={false}
                        value={baseUrl}
                        onChange={(event) => setBaseUrl(event.target.value)}
                      />
                    </Field>
                  </div>
                </div>
              )}
              <div className="onboarding-actions">
                <span className="muted-copy">验证会调用 Provider 的模型目录，不会发起模型推理请求。</span>
                <Button type="submit" variant="primary" loading={loadingConnection} iconRight={ArrowRight}>
                  {existingConnection ? '继续选择模型' : loadingConnection ? '正在验证' : '验证并继续'}
                </Button>
              </div>
            </form>
          )}

          {step === 2 && (
            <div>
              <div className="onboarding-step-head">
                <span>步骤 2</span>
                <h2>选择一个默认模型</h2>
                <p>默认模型会写入示例配置。后续每把访问密钥都可以单独限制模型范围。</p>
              </div>
              {providerModels.length === 0 ? (
                <div className="inline-alert inline-alert--warning"><Warning size={18} weight="fill" /><div><strong>没有可用模型</strong><p>请确认连接状态正常，或管理员已在模型目录中启用公共模型。</p></div></div>
              ) : (
                <div className="onboarding-model-list">
                  {providerModels.map((item) => (
                    <button type="button" key={item.id} className={model === item.id ? 'is-selected' : undefined} onClick={() => setModel(item.id)}>
                      <span className="radio-marker">{model === item.id && <span />}</span>
                      <div><strong>{item.label}</strong><span className="mono">{item.id} · {item.context} 上下文</span></div>
                      <div className="tag-row">{item.abilities.map((ability) => <span className="tag" key={ability}>{ability}</span>)}</div>
                    </button>
                  ))}
                </div>
              )}
              <div className="onboarding-actions">
                <Button onClick={() => setStep(1)} icon={ArrowLeft}>上一步</Button>
                <Button variant="primary" disabled={!model} onClick={() => setStep(3)} iconRight={ArrowRight}>继续创建密钥</Button>
              </div>
            </div>
          )}

          {step === 3 && (
            <div>
              <div className="onboarding-step-head">
                <span>步骤 3</span>
                <h2>签发第一把访问密钥</h2>
                <p>Codex Desktop、SDK 或其他 Agent 都使用这把密钥访问统一网关。</p>
              </div>

              {!secret ? (
                <div className="generate-key-panel">
                  <span className="generate-key-icon"><Key size={30} weight="duotone" /></span>
                  <h3>为 Codex Desktop 创建密钥</h3>
                  <p>模型范围：<span className="mono">{model}</span>。默认限制 60 RPM、并发 2，不设置月预算与到期时间。</p>
                  <Button variant="primary" icon={Key} loading={loadingKey} onClick={createKey}>{loadingKey ? '正在创建' : '生成访问密钥'}</Button>
                </div>
              ) : (
                <div className="onboarding-secret">
                  <div className="inline-alert inline-alert--warning">
                    <ShieldCheck size={18} weight="fill" />
                    <div><strong>复制并保存这把密钥</strong><p>离开本页后，控制台只能显示它的前缀。</p></div>
                  </div>
                  <div className="onboarding-secret-value">
                    <span>完整访问密钥</span>
                    <div><code className="mono">{secret}</code><CopyButton value={secret} label="复制密钥" onCopied={notify} /></div>
                  </div>
                  <CodeBlock code={codexConfig} language="toml" onCopied={notify} />
                  <label className="checkbox-label"><input type="checkbox" checked={savedSecret} onChange={(event) => setSavedSecret(event.target.checked)} /><span>我已将密钥保存到安全位置</span></label>
                </div>
              )}

              <div className="onboarding-actions">
                <Button onClick={() => setStep(2)} icon={ArrowLeft}>上一步</Button>
                <Button variant="primary" disabled={!secret || !savedSecret} onClick={finish} iconRight={ArrowRight}>完成接入</Button>
              </div>
            </div>
          )}
        </Card>
      </div>

      <div className="onboarding-bottom-hint">
        <StatusDot tone="info"><Code size={14} /> 统一 Base URL</StatusDot>
        <span className="mono">{BASE_URL}</span>
        <span><Lightning size={15} /> Responses + SSE</span>
      </div>
    </div>
  )
}

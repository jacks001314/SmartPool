import { CheckCircle, GlobeHemisphereWest, QrCode, ShieldCheck, XCircle } from '@phosphor-icons/react'
import { useEffect, useState } from 'react'
import { api, type SessionResponse } from '../api'
import { Button, Card } from '../components/ui'

type Authorization = {
  id: string
  client_id: string
  device_name: string
  client_version: string
  scope: string
  models: string[]
  expires_at: string
  status: string
}

type Props = {
  session: SessionResponse | null
  githubEnabled: boolean
  googleEnabled: boolean
  lanxinEnabled: boolean
}

export function AuthorizePage({ session, githubEnabled, googleEnabled, lanxinEnabled }: Props) {
  const authorizationId = new URLSearchParams(window.location.search).get('authorization_id') ?? ''
  const [authorization, setAuthorization] = useState<Authorization | null>(null)
  const [loading, setLoading] = useState(Boolean(session && authorizationId))
  const [busy, setBusy] = useState<'approve' | 'deny' | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [denied, setDenied] = useState(false)
  const returnTo = window.location.pathname + window.location.search

  useEffect(() => {
    if (!session || !authorizationId) return
    let active = true
    setLoading(true)
    api
      .authorizeInfo(authorizationId)
      .then((result) => {
        if (active) setAuthorization(result.authorization)
      })
      .catch((cause) => {
        if (active) setError(cause instanceof Error ? cause.message : '无法读取授权申请。')
      })
      .finally(() => {
        if (active) setLoading(false)
      })
    return () => {
      active = false
    }
  }, [authorizationId, session])

  async function approve() {
    if (!authorization || busy) return
    setBusy('approve')
    setError(null)
    try {
      const result = await api.approveAuthorization(authorization.id)
      window.location.replace(result.redirect_url)
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : '授权失败，请重试。')
      setBusy(null)
    }
  }

  async function deny() {
    if (!authorization || busy) return
    setBusy('deny')
    setError(null)
    try {
      await api.denyAuthorization(authorization.id)
      setDenied(true)
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : '无法取消授权。')
    } finally {
      setBusy(null)
    }
  }

  return (
    <div className="authorize-shell">
      <Card className="authorize-card">
        <div className="authorize-brand">
          <span className="authorize-mark"><ShieldCheck size={25} weight="duotone" /></span>
          <div>
            <span>Syntropy Model Gateway</span>
            <strong>桌面应用授权</strong>
          </div>
        </div>

        {!authorizationId ? (
          <AuthorizationMessage title="缺少授权申请" detail="请从 Syntropy 桌面端重新发起登录。" />
        ) : !session ? (
          <>
            <div className="authorize-heading">
              <h1>登录后继续授权</h1>
              <p>Syntropy 将请求访问你的平台模型。授权只绑定当前桌面设备，可随时撤销。</p>
            </div>
            <div className="authorize-login-actions">
              {githubEnabled ? (
                <a className="button button--primary" href={`/api/v1/auth/github/start?return_to=${encodeURIComponent(returnTo)}`}>
                  <GlobeHemisphereWest size={18} /> 使用 GitHub 登录
                </a>
              ) : null}
              {googleEnabled ? (
                <a className="button button--secondary" href={`/api/v1/auth/google/start?return_to=${encodeURIComponent(returnTo)}`}>
                  <GlobeHemisphereWest size={18} /> 使用 Google 登录
                </a>
              ) : null}
              {lanxinEnabled ? (
                <a className="button button--secondary" href={`/api/v1/auth/lanxin/start?return_to=${encodeURIComponent(returnTo)}`}>
                  <QrCode size={18} /> 蓝信扫码登录
                </a>
              ) : null}
              {!githubEnabled && !googleEnabled && !lanxinEnabled ? (
                <a className="button button--primary" href={`/login?return_to=${encodeURIComponent(returnTo)}`}>
                  使用邮箱登录
                </a>
              ) : null}
            </div>
          </>
        ) : loading ? (
          <div className="authorize-progress" role="status">正在读取授权申请…</div>
        ) : denied ? (
          <AuthorizationMessage title="授权已取消" detail="你可以关闭此页面，回到 Syntropy 重新发起登录。" />
        ) : authorization ? (
          <>
            <div className="authorize-heading">
              <h1>允许 Syntropy 访问平台模型？</h1>
              <p>授权完成后，Agent 将通过 Syntropy 网关调用管理员配置的平台模型。</p>
            </div>
            <dl className="authorize-details">
              <div><dt>账户</dt><dd>{session.user.email}</dd></div>
              <div><dt>设备</dt><dd>{authorization.device_name}</dd></div>
              <div><dt>客户端</dt><dd>Syntropy Desktop {authorization.client_version}</dd></div>
              <div><dt>能力</dt><dd>读取模型目录、创建模型响应、自动续期访问令牌</dd></div>
            </dl>
            <div className="authorize-models">
              <div className="authorize-models-head">
                <strong>可用模型</strong>
                <span>{authorization.models.length} 个</span>
              </div>
              {authorization.models.length ? (
                <div className="authorize-model-list">
                  {authorization.models.slice(0, 12).map((model) => <code key={model}>{model}</code>)}
                  {authorization.models.length > 12 ? <span>另有 {authorization.models.length - 12} 个</span> : null}
                </div>
              ) : (
                <p>管理员尚未配置可用的平台模型。</p>
              )}
            </div>
            <div className="authorize-note">
              <CheckCircle size={18} weight="fill" />
              <span>上游 Provider Key 由 SmartPool 管理，不会保存到 Agent 或页面。</span>
            </div>
            {error ? <div className="inline-alert inline-alert--danger" role="alert">{error}</div> : null}
            <div className="authorize-actions">
              <Button variant="secondary" onClick={() => void deny()} loading={busy === 'deny'} disabled={Boolean(busy)}>
                <XCircle size={17} /> 取消
              </Button>
              <Button
                variant="primary"
                onClick={() => void approve()}
                loading={busy === 'approve'}
                disabled={Boolean(busy) || authorization.models.length === 0}
              >
                允许并继续
              </Button>
            </div>
          </>
        ) : (
          <AuthorizationMessage title="授权申请不可用" detail={error ?? '该申请可能已过期，请从 Syntropy 重新发起登录。'} />
        )}
      </Card>
    </div>
  )
}

function AuthorizationMessage({ title, detail }: { title: string; detail: string }) {
  return (
    <div className="authorize-heading">
      <h1>{title}</h1>
      <p>{detail}</p>
    </div>
  )
}

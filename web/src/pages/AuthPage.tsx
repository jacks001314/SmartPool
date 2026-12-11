import {
  ArrowRight,
  Check,
  CheckCircle,
  EnvelopeSimple,
  Eye,
  EyeSlash,
  GithubLogo,
  GoogleLogo,
  LockKey,
  QrCode,
  ShieldCheck,
  User,
} from '@phosphor-icons/react'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { api, setCsrfToken, type SessionResponse } from '../api'
import {
  Button,
  Field,
  Logo,
  TextInput,
} from '../components/ui'

export type AuthMode =
  | 'login'
  | 'register'
  | 'verify-email'
  | 'forgot-password'
  | 'reset-password'

const authCopy: Record<AuthMode, { eyebrow: string; title: string; description: string }> = {
  login: {
    eyebrow: '欢迎回来',
    title: '登录 Syntropy',
    description: '使用蓝信、GitHub 或 Google 账号继续。',
  },
  register: {
    eyebrow: '创建账号',
    title: '开始统一管理模型',
    description: '绑定你自己的 Provider Key，几分钟内完成第一次调用。',
  },
  'verify-email': {
    eyebrow: '验证邮箱',
    title: '检查你的收件箱',
    description: '我们已经发送了一封验证邮件。验证后即可登录并创建连接。',
  },
  'forgot-password': {
    eyebrow: '找回密码',
    title: '发送重设链接',
    description: '输入注册邮箱。我们会发送一条密码重设链接。',
  },
  'reset-password': {
    eyebrow: '设置新密码',
    title: '重设登录密码',
    description: '新密码至少需要 10 个字符，并包含字母与数字。',
  },
}

export function AuthPage({
  mode,
  navigate,
  registrationEnabled,
  githubOAuthEnabled,
  githubOAuthSignupEnabled,
  googleOAuthEnabled,
  googleOAuthSignupEnabled,
  lanxinOAuthEnabled,
  lanxinOAuthSignupEnabled,
  emailDeliveryEnabled,
  onAuthenticated,
}: {
  mode: AuthMode
  navigate: (path: string) => void
  registrationEnabled: boolean
  githubOAuthEnabled: boolean
  githubOAuthSignupEnabled: boolean
  googleOAuthEnabled: boolean
  googleOAuthSignupEnabled: boolean
  lanxinOAuthEnabled: boolean
  lanxinOAuthSignupEnabled: boolean
  emailDeliveryEnabled: boolean
  onAuthenticated: (session: SessionResponse) => Promise<void> | void
}) {
  const oauthProviders = [
    lanxinOAuthEnabled ? '蓝信' : '',
    githubOAuthEnabled ? 'GitHub' : '',
    googleOAuthEnabled ? 'Google' : '',
  ].filter(Boolean)
  const returnTo = new URLSearchParams(window.location.search).get('return_to') === '/download'
    ? '/download'
    : undefined
  const copy = mode === 'login'
    ? {
        ...authCopy.login,
        description: returnTo
          ? '登录后继续下载 Syntropy 安装包。首次登录会自动创建账号。'
          : oauthProviders.length > 0
            ? `使用 ${oauthProviders.join('、')} 继续。首次登录会自动创建账号。`
            : '使用管理员账号进入控制台。',
      }
    : authCopy[mode]

  return (
    <main className="account-auth">
      <header className="account-auth-header">
        <a href="/" className="account-auth-brand" onClick={(event) => { event.preventDefault(); navigate('/') }}>
          <Logo />
        </a>
        <a href="/" className="account-auth-back" onClick={(event) => { event.preventDefault(); navigate('/') }}>
          <ArrowRight size={15} className="account-auth-back-icon" aria-hidden="true" />
          返回主页
        </a>
      </header>

      <div className="account-auth-layout">
        <aside className="account-auth-story" aria-label="Syntropy 账户介绍">
          <div className="account-auth-story-copy">
            <span className="public-kicker"><span className="public-kicker-dot" />Syntropy account</span>
            <h1>登录一次，<br /><span>工作区继续。</span></h1>
            <p>账号连接你的项目、设备与模型。回到 Syntropy 后，可以从上次停下的地方继续。</p>
          </div>
          <figure className="account-auth-visual">
            <div className="account-auth-visual-bar"><span /><span /><span /></div>
            <img src="/syntropy-workspace-dark.jpg" alt="Syntropy Desktop 工作区界面" width="1600" height="992" />
          </figure>
          <ul className="account-auth-points">
            <li><Check size={16} weight="bold" aria-hidden="true" /><span>设备授权由应用安全保存</span></li>
            <li><ShieldCheck size={16} weight="bold" aria-hidden="true" /><span>登录后可继续使用模型与项目</span></li>
            <li><LockKey size={16} weight="bold" aria-hidden="true" /><span>不在浏览器中暴露完整访问令牌</span></li>
          </ul>
        </aside>

        <section className="account-auth-panel">
          <div className="account-auth-card">
            <div className="auth-card-heading">
              <span>{copy.eyebrow}</span>
              <h2>{copy.title}</h2>
              <p>{copy.description}</p>
            </div>

            {mode === 'login' && (
              <LoginForm
                navigate={navigate}
                registrationEnabled={registrationEnabled}
                githubOAuthEnabled={githubOAuthEnabled}
                githubOAuthSignupEnabled={githubOAuthSignupEnabled}
                googleOAuthEnabled={googleOAuthEnabled}
                googleOAuthSignupEnabled={googleOAuthSignupEnabled}
                lanxinOAuthEnabled={lanxinOAuthEnabled}
                lanxinOAuthSignupEnabled={lanxinOAuthSignupEnabled}
                emailDeliveryEnabled={emailDeliveryEnabled}
                returnTo={returnTo}
                onAuthenticated={onAuthenticated}
              />
            )}
            {mode === 'register' && registrationEnabled && <RegisterForm navigate={navigate} />}
            {mode === 'verify-email' && <VerifyEmail navigate={navigate} />}
            {mode === 'forgot-password' && <ForgotPassword navigate={navigate} />}
            {mode === 'reset-password' && <ResetPassword navigate={navigate} />}

            <div className="auth-legal">
              {mode !== 'verify-email' && mode !== 'reset-password' && (
                <span>继续即表示你同意 <a href="/terms.html">服务条款</a> 与 <a href="/privacy.html">隐私政策</a>。</span>
              )}
              {mode === 'verify-email' && <span>没有收到邮件？请检查垃圾邮件目录。</span>}
              {mode === 'reset-password' && <span>重设链接有效期为 30 分钟。</span>}
            </div>
          </div>
        </section>
      </div>

      <footer className="account-auth-footer">
        <span>© Syntropy</span>
        <span>Agent Workspace</span>
      </footer>
    </main>
  )
}

function LoginForm({
  navigate,
  registrationEnabled,
  githubOAuthEnabled,
  githubOAuthSignupEnabled,
  googleOAuthEnabled,
  googleOAuthSignupEnabled,
  lanxinOAuthEnabled,
  lanxinOAuthSignupEnabled,
  emailDeliveryEnabled,
  returnTo,
  onAuthenticated,
}: {
  navigate: (path: string) => void
  registrationEnabled: boolean
  githubOAuthEnabled: boolean
  githubOAuthSignupEnabled: boolean
  googleOAuthEnabled: boolean
  googleOAuthSignupEnabled: boolean
  lanxinOAuthEnabled: boolean
  lanxinOAuthSignupEnabled: boolean
  emailDeliveryEnabled: boolean
  returnTo?: string
  onAuthenticated: (session: SessionResponse) => Promise<void> | void
}) {
  const oauthEnabled = githubOAuthEnabled || googleOAuthEnabled || lanxinOAuthEnabled
  const oauthSignupEnabled = (githubOAuthEnabled && githubOAuthSignupEnabled) ||
    (googleOAuthEnabled && googleOAuthSignupEnabled) ||
    (lanxinOAuthEnabled && lanxinOAuthSignupEnabled)
  const [showPasswordLogin, setShowPasswordLogin] = useState(() => !oauthEnabled)
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [showPassword, setShowPassword] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState(() => oauthErrorMessage())

  async function submit(event: FormEvent) {
    event.preventDefault()
    setError('')
    if (!email.trim() || !password) {
      setError('请输入邮箱和密码。')
      return
    }
    setSubmitting(true)
    try {
      const result = await api.login(email.trim(), password)
      setCsrfToken(result.csrf_token)
      await onAuthenticated(result)
      navigate(returnTo ?? '/app/overview')
    } catch (err) {
      setError(err instanceof Error ? err.message : '登录失败，请稍后重试。')
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <form className="auth-form" onSubmit={submit} noValidate>
      {error && (
        <div className="inline-alert inline-alert--danger" role="alert">
          {error}
        </div>
      )}
      {oauthEnabled && (
        <>
          <div className="oauth-login-grid">
            {lanxinOAuthEnabled && (
              <a className="oauth-login-button" href={oauthStartUrl('lanxin', returnTo)}>
                <QrCode size={20} weight="bold" aria-hidden="true" />
                <span>{lanxinOAuthSignupEnabled ? '蓝信扫码登录或注册' : '蓝信扫码登录'}</span>
                <ArrowRight size={16} weight="bold" aria-hidden="true" />
              </a>
            )}
            {githubOAuthEnabled && (
              <a className="oauth-login-button" href={oauthStartUrl('github', returnTo)}>
                <GithubLogo size={20} weight="fill" aria-hidden="true" />
                <span>{githubOAuthSignupEnabled ? 'GitHub 登录或注册' : '使用 GitHub 登录'}</span>
                <ArrowRight size={16} weight="bold" aria-hidden="true" />
              </a>
            )}
            {googleOAuthEnabled && (
              <a className="oauth-login-button" href={oauthStartUrl('google', returnTo)}>
                <GoogleLogo size={20} weight="bold" aria-hidden="true" />
                <span>{googleOAuthSignupEnabled ? 'Google 登录或注册' : '使用 Google 登录'}</span>
                <ArrowRight size={16} weight="bold" aria-hidden="true" />
              </a>
            )}
          </div>
          {oauthSignupEnabled && (
            <p className="oauth-signup-note">首次登录会自动创建账号与个人工作区。</p>
          )}
          <button
            type="button"
            className="password-login-toggle"
            aria-expanded={showPasswordLogin}
            onClick={() => { setShowPasswordLogin((value) => !value); setError('') }}
          >
            {showPasswordLogin ? '收起密码登录' : '管理员密码登录'}
          </button>
        </>
      )}
      {(!oauthEnabled || showPasswordLogin) && (
        <>
          {oauthEnabled && <div className="auth-divider"><span>管理员密码</span></div>}
          <Field label="邮箱" htmlFor="login-email">
            <div className="input-with-icon">
              <EnvelopeSimple size={18} aria-hidden="true" />
              <TextInput
                id="login-email"
                type="email"
                autoComplete="email"
                placeholder="name@company.com"
                value={email}
                onChange={(event) => { setEmail(event.target.value); setError('') }}
              />
            </div>
          </Field>
          <Field label="密码" htmlFor="login-password">
            <div className="input-with-icon input-with-action">
              <LockKey size={18} aria-hidden="true" />
              <TextInput
                id="login-password"
                type={showPassword ? 'text' : 'password'}
                autoComplete="current-password"
                placeholder="输入登录密码"
                value={password}
                onChange={(event) => { setPassword(event.target.value); setError('') }}
              />
              <button
                type="button"
                className="password-toggle"
                onClick={() => setShowPassword((value) => !value)}
                aria-label={showPassword ? '隐藏密码' : '显示密码'}
              >
                {showPassword ? <EyeSlash size={18} /> : <Eye size={18} />}
              </button>
            </div>
          </Field>
          {emailDeliveryEnabled && (
            <div className="auth-form-row">
              <span />
              <button type="button" className="text-link" onClick={() => navigate('/forgot-password')}>
                忘记密码？
              </button>
            </div>
          )}
          <Button type="submit" variant="primary" size="lg" loading={submitting} className="auth-submit">
            {returnTo === '/download' ? '登录并继续下载' : '登录并进入控制台'}
            {!submitting && <ArrowRight size={17} weight="bold" aria-hidden="true" />}
          </Button>
          {registrationEnabled && !oauthEnabled && (
            <p className="auth-switch">
              还没有账号？
              <button type="button" onClick={() => navigate('/register')}>创建账号</button>
            </p>
          )}
        </>
      )}
    </form>
  )
}
function oauthStartUrl(provider: 'github' | 'google' | 'lanxin', returnTo?: string) {
  const start = `/api/v1/auth/${provider}/start`
  return returnTo ? `${start}?return_to=${encodeURIComponent(returnTo)}` : start
}

function oauthErrorMessage() {
  const code = new URLSearchParams(window.location.search).get('oauth_error')
  if (!code) return ''
  const provider = code.startsWith('google_') ? 'Google' : code.startsWith('lanxin_') ? '蓝信' : 'GitHub'
  if (code.endsWith('_signup_disabled')) {
    return `该 ${provider} 账号尚未关联控制台用户。请联系管理员。`
  }
  if (code.endsWith('_email_unverified')) {
    return `${provider} 账号需要先验证邮箱，才能登录控制台。`
  }
  if (code.endsWith('_access_denied')) {
    return `${provider} 授权已取消。`
  }
  if (code.endsWith('_not_configured')) {
    return `${provider} 登录尚未配置。`
  }
  if (code.endsWith('_identity_conflict')) {
    return `该 ${provider} 账号已经绑定到其他用户，请联系管理员。`
  }
  if (code.endsWith('_invalid_account') || code.endsWith('_profile_invalid')) {
    return `${provider} 返回的账号信息不完整，请稍后重试。`
  }
  switch (code) {
    case 'oauth_state_invalid':
      return '登录校验已过期，请重新发起。'
    case 'oauth_code_invalid':
      return '登录授权码无效，请重新发起。'
    case 'oauth_rate_limited':
      return '登录尝试过于频繁，请稍后再试。'
    case 'user_suspended':
      return '该账号已被停用。'
    case 'tenant_suspended':
      return '该工作区已被停用。'
    default:
      return `${provider} 登录暂时不可用，请稍后重试。`
  }
}
function RegisterForm({ navigate }: { navigate: (path: string) => void }) {
  const [name, setName] = useState('')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [showPassword, setShowPassword] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState('')

  async function submit(event: FormEvent) {
    event.preventDefault()
    setError('')
    if (!name.trim() || !email.trim() || password.length < 10) {
      setError('请填写全部字段，密码至少需要 10 个字符。')
      return
    }
    setSubmitting(true)
    try {
      const result = await api.register(email.trim(), password, name.trim())
      if (result.verification_token) {
        await api.verifyEmail(result.verification_token)
        navigate('/login?verified=1')
      } else {
        navigate('/verify-email')
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : '注册失败，请稍后重试。')
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <form className="auth-form" onSubmit={submit} noValidate>
      {error && (
        <div className="inline-alert inline-alert--danger" role="alert">
          {error}
        </div>
      )}
      <Field label="显示名称" htmlFor="register-name">
        <div className="input-with-icon">
          <User size={18} aria-hidden="true" />
          <TextInput
            id="register-name"
            autoComplete="name"
            placeholder="例如：林辰"
            value={name}
            onChange={(event) => setName(event.target.value)}
          />
        </div>
      </Field>
      <Field label="邮箱" htmlFor="register-email">
        <div className="input-with-icon">
          <EnvelopeSimple size={18} aria-hidden="true" />
          <TextInput
            id="register-email"
            type="email"
            autoComplete="email"
            placeholder="name@company.com"
            value={email}
            onChange={(event) => setEmail(event.target.value)}
          />
        </div>
      </Field>
      <Field
        label="密码"
        htmlFor="register-password"
        hint="至少 10 个字符，建议混合字母、数字与符号。"
      >
        <div className="input-with-icon input-with-action">
          <LockKey size={18} aria-hidden="true" />
          <TextInput
            id="register-password"
            type={showPassword ? 'text' : 'password'}
            autoComplete="new-password"
            placeholder="设置登录密码"
            value={password}
            onChange={(event) => setPassword(event.target.value)}
          />
          <button
            type="button"
            className="password-toggle"
            onClick={() => setShowPassword((value) => !value)}
            aria-label={showPassword ? '隐藏密码' : '显示密码'}
          >
            {showPassword ? <EyeSlash size={18} /> : <Eye size={18} />}
          </button>
        </div>
      </Field>
      <label className="checkbox-label auth-terms">
        <input type="checkbox" defaultChecked />
        <span>我同意服务条款和隐私政策</span>
      </label>
      <Button type="submit" variant="primary" size="lg" loading={submitting} className="auth-submit">
        创建账号
        {!submitting && <ArrowRight size={17} weight="bold" aria-hidden="true" />}
      </Button>
      <p className="auth-switch">
        已有账号？
        <button type="button" onClick={() => navigate('/login')}>直接登录</button>
      </p>
    </form>
  )
}

function VerifyEmail({ navigate }: { navigate: (path: string) => void }) {
  const [state, setState] = useState<'idle' | 'verifying' | 'success' | 'error'>('idle')
  const [message, setMessage] = useState('')
  const token = new URLSearchParams(window.location.search).get('token')
  const verificationStarted = useRef(false)

  useEffect(() => {
    if (!token || verificationStarted.current) return
    verificationStarted.current = true
    setState('verifying')
    api.verifyEmail(token)
      .then((result) => {
        setMessage(result.message)
        setState('success')
      })
      .catch((err) => {
        setMessage(err instanceof Error ? err.message : '验证失败，请重新获取验证邮件。')
        setState('error')
      })
  }, [token])

  return (
    <div className="auth-result">
      <span className={`auth-result-icon ${state === 'success' ? 'auth-result-icon--success' : ''}`}>
        {state === 'success' ? <CheckCircle size={28} weight="duotone" /> : <EnvelopeSimple size={28} weight="duotone" />}
      </span>
      <div className="auth-result-copy">
        <strong>{state === 'success' ? '邮箱已验证' : state === 'error' ? '验证未完成' : state === 'verifying' ? '正在验证邮箱' : '验证邮件已发送'}</strong>
        <p>{state === 'verifying' ? '正在确认一次性验证链接，请稍候。' : message || '打开邮件中的链接完成验证。未验证账号不能创建模型连接。'}</p>
      </div>
      <Button variant="primary" size="lg" onClick={() => navigate('/login')}>
        返回登录
      </Button>
      {state !== 'success' && !token && (
        <span className="text-link">请在当前部署中配置邮件发送。开发环境注册后会直接返回验证链接。</span>
      )}
    </div>
  )
}

function ForgotPassword({ navigate }: { navigate: (path: string) => void }) {
  const [email, setEmail] = useState('')
  const [sent, setSent] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState('')

  async function submit(event: FormEvent) {
    event.preventDefault()
    if (!email.trim()) return
    setSubmitting(true)
    try {
      const result = await api.requestPasswordReset(email.trim())
      if (result.reset_token) {
        navigate(`/reset-password?token=${encodeURIComponent(result.reset_token)}`)
      } else {
        setSent(true)
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : '发送失败，请稍后重试。')
    } finally {
      setSubmitting(false)
    }
  }

  if (sent) {
    return (
      <div className="auth-result">
        <span className="auth-result-icon auth-result-icon--success">
          <CheckCircle size={28} weight="duotone" />
        </span>
        <div className="auth-result-copy">
          <strong>请检查你的邮箱</strong>
          <p>如果该邮箱已注册，你会收到一条密码重设链接。链接将在 30 分钟后过期。</p>
        </div>
        <Button size="lg" onClick={() => navigate('/login')}>返回登录</Button>
      </div>
    )
  }

  return (
    <form className="auth-form" onSubmit={submit}>
      <Field label="注册邮箱" htmlFor="forgot-email">
        <div className="input-with-icon">
          <EnvelopeSimple size={18} aria-hidden="true" />
          <TextInput
            id="forgot-email"
            type="email"
            autoComplete="email"
            placeholder="name@company.com"
            value={email}
            onChange={(event) => { setEmail(event.target.value); setError('') }}
          />
        </div>
      </Field>
      {error && <div className="inline-alert inline-alert--danger" role="alert">{error}</div>}
      <Button type="submit" variant="primary" size="lg" loading={submitting} className="auth-submit">
        发送重设链接
      </Button>
      <button type="button" className="text-link auth-back" onClick={() => navigate('/login')}>
        返回登录
      </button>
    </form>
  )
}

function ResetPassword({ navigate }: { navigate: (path: string) => void }) {
  const [password, setPassword] = useState('')
  const [confirmation, setConfirmation] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState('')

  useEffect(() => {
    if (!password && !confirmation) setError('')
  }, [password, confirmation])

  async function submit(event: FormEvent) {
    event.preventDefault()
    if (password.length < 10) {
      setError('新密码至少需要 10 个字符。')
      return
    }
    if (password !== confirmation) {
      setError('两次输入的密码不一致。')
      return
    }
    const token = new URLSearchParams(window.location.search).get('token')
    if (!token) {
      setError('重设链接缺少 token。请重新发起找回密码。')
      return
    }
    setSubmitting(true)
    try {
      await api.resetPassword(token, password)
      navigate('/login')
    } catch (err) {
      setError(err instanceof Error ? err.message : '密码重设失败。')
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <form className="auth-form" onSubmit={submit} noValidate>
      {error && (
        <div className="inline-alert inline-alert--danger" role="alert">{error}</div>
      )}
      <Field label="新密码" htmlFor="reset-password-input">
        <div className="input-with-icon">
          <LockKey size={18} aria-hidden="true" />
          <TextInput
            id="reset-password-input"
            type="password"
            autoComplete="new-password"
            value={password}
            onChange={(event) => setPassword(event.target.value)}
          />
        </div>
      </Field>
      <Field label="确认新密码" htmlFor="reset-password-confirm">
        <div className="input-with-icon">
          <LockKey size={18} aria-hidden="true" />
          <TextInput
            id="reset-password-confirm"
            type="password"
            autoComplete="new-password"
            value={confirmation}
            onChange={(event) => setConfirmation(event.target.value)}
          />
        </div>
      </Field>
      <Button type="submit" variant="primary" size="lg" loading={submitting} className="auth-submit">
        保存新密码
      </Button>
    </form>
  )
}




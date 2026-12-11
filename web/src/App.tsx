import {
  Pulse,
  Bell,
  CaretDown,
  ChartBar,
  ChartLineUp,
  ChatCircleDots,
  Cube,
  Desktop,
  GearSix,
  Key,
  List,
  ListMagnifyingGlass,
  Moon,
  Plugs,
  SignOut,
  Sun,
  UsersThree,
  X,
} from '@phosphor-icons/react'
import { useCallback, useEffect, useRef, useState } from 'react'
import {
  Button,
  IconButton,
  Logo,
  StatusDot,
  ToastHost,
} from './components/ui'
import { api, clearCsrfToken, setCsrfToken, type SessionResponse, type UsageSummary, type TrendPoint } from './api'
import { setBaseUrl } from './data'
import { FeedbackComposer } from './components/FeedbackComposer'
import { AccessKeysPage } from './pages/AccessKeysPage'
import { AuthPage, type AuthMode } from './pages/AuthPage'
import { AuthorizePage } from './pages/AuthorizePage'
import { AdminFeedbackPage } from './pages/AdminFeedbackPage'
import { AdminUsagePage } from './pages/AdminUsagePage'
import {
  AdminAuditPage,
  AdminHealthPage,
  AdminModelsPage,
  AdminUsersPage,
} from './pages/AdminPages'
import { ConnectionsPage, ConnectionDetailPage } from './pages/ConnectionsPage'
import { OnboardingPage } from './pages/OnboardingPage'
import { PublicSite } from './pages/PublicSite'
import { ModelsPage } from './pages/ModelsPage'
import { OverviewPage } from './pages/OverviewPage'
import { SettingsPage } from './pages/SettingsPage'
import { UsagePage } from './pages/UsagePage'
import type {
  AccessKey,
  ModelConnection,
  ModelOption,
  ProviderTemplate,
  RequestRecord,
  ThemePreference,
  ToastMessage,
} from './types'

const authModes: Record<string, AuthMode> = {
  '/login': 'login',
  '/register': 'register',
  '/verify-email': 'verify-email',
  '/forgot-password': 'forgot-password',
  '/reset-password': 'reset-password',
}

function authReturnPath() {
  const returnTo = new URLSearchParams(window.location.search).get('return_to')
  return returnTo === '/download' ? returnTo : '/app/overview'
}

const mainNav = [
  { path: '/app/overview', label: '概览', icon: ChartLineUp, requiresExternalAccessKeys: false },
  { path: '/app/models', label: '可用模型', icon: Cube, requiresExternalAccessKeys: false },
  { path: '/app/connections', label: '自由上游', icon: Plugs, requiresExternalAccessKeys: false },
  { path: '/app/access-keys', label: '访问密钥', icon: Key, requiresExternalAccessKeys: true },
  { path: '/app/usage', label: '用量与请求', icon: ChartBar, requiresExternalAccessKeys: false },
  { path: '/app/settings', label: '设置', icon: GearSix, requiresExternalAccessKeys: false },
]

const adminNav = [
  { path: '/admin/users', label: '用户', icon: UsersThree },
  { path: '/admin/usage', label: '用量', icon: ChartBar },
  { path: '/admin/models', label: '模型与渠道', icon: Cube },
  { path: '/admin/feedback', label: 'Syntropy 反馈', icon: ChatCircleDots },
  { path: '/admin/health', label: '系统状态', icon: Pulse },
  { path: '/admin/audit', label: '日志中心', icon: ListMagnifyingGlass },
]

function useBrowserRoute() {
  const [path, setPath] = useState(() => window.location.pathname)

  useEffect(() => {
    const onPopState = () => setPath(window.location.pathname)
    window.addEventListener('popstate', onPopState)
    return () => window.removeEventListener('popstate', onPopState)
  }, [])

  const navigate = useCallback((nextPath: string) => {
    if (nextPath !== window.location.pathname + window.location.search) {
      window.history.pushState({}, ' ', nextPath)
    }
    setPath(nextPath.split(/[?#]/, 1)[0])
    window.scrollTo({ top: 0, behavior: 'instant' })
  }, [])

  return { path, navigate }
}

function useTheme() {
  const [theme, setTheme] = useState<ThemePreference>(() => {
    const stored = window.localStorage.getItem('model-gateway-theme')
    return stored === 'light' || stored === 'dark' || stored === 'system' ? stored : 'system'
  })

  useEffect(() => {
    const media = window.matchMedia('(prefers-color-scheme: dark)')
    const applyTheme = () => {
      const resolved = theme === 'system' ? (media.matches ? 'dark' : 'light') : theme
      document.documentElement.dataset.theme = resolved
      document.documentElement.style.colorScheme = resolved
    }
    applyTheme()
    window.localStorage.setItem('model-gateway-theme', theme)
    media.addEventListener('change', applyTheme)
    return () => media.removeEventListener('change', applyTheme)
  }, [theme])

  return { theme, setTheme }
}

export default function App() {
  const { path, navigate } = useBrowserRoute()
  const { theme, setTheme } = useTheme()
  const [session, setSession] = useState<SessionResponse | null>(null)
  const [ready, setReady] = useState(false)
  const [connections, setConnections] = useState<ModelConnection[]>([])
  const [accessKeys, setAccessKeys] = useState<AccessKey[]>([])
  const [models, setModels] = useState<ModelOption[]>([])
  const [providers, setProviders] = useState<ProviderTemplate[]>([])
  const [summary, setSummary] = useState<UsageSummary | null>(null)
  const [environment, setEnvironment] = useState('development')
  const [registrationEnabled, setRegistrationEnabled] = useState(false)
  const [githubOAuthEnabled, setGitHubOAuthEnabled] = useState(false)
  const [githubOAuthSignupEnabled, setGitHubOAuthSignupEnabled] = useState(false)
  const [googleOAuthEnabled, setGoogleOAuthEnabled] = useState(false)
  const [googleOAuthSignupEnabled, setGoogleOAuthSignupEnabled] = useState(false)
  const [lanxinOAuthEnabled, setLanxinOAuthEnabled] = useState(false)
  const [lanxinOAuthSignupEnabled, setLanxinOAuthSignupEnabled] = useState(false)
  const [emailDeliveryEnabled, setEmailDeliveryEnabled] = useState(false)
  const [syntropyIssuesEnabled, setSyntropyIssuesEnabled] = useState(false)
  const requestedAuthMode = authModes[path]
  const authMode = requestedAuthMode === 'register' && !registrationEnabled ? 'login' : requestedAuthMode
  const [trend, setTrend] = useState<TrendPoint[]>([])
  const [requests, setRequests] = useState<RequestRecord[]>([])
  const [toasts, setToasts] = useState<ToastMessage[]>([])
  const [feedbackOpen, setFeedbackOpen] = useState(false)
  const toastIdRef = useRef(0)
  const pageTitles: Record<string, string> = {
    '/': '产品首页', '/download': '下载', '/guide/install': '安装指南', '/models': '模型服务', '/login': '登录', '/register': '注册', '/verify-email': '验证邮箱',
    '/forgot-password': '找回密码', '/reset-password': '重设密码', '/authorize': '授权桌面应用',
    '/app/overview': '概览', '/app/onboarding': '首次接入', '/app/models': '可用模型', '/app/connections': '自由上游',
    '/app/access-keys': '访问密钥', '/app/usage': '用量与请求', '/app/settings': '设置',
    '/admin/users': '用户管理', '/admin/usage': '用量总览', '/admin/models': '模型与渠道',
    '/admin/feedback': 'Syntropy 反馈', '/admin/health': '系统状态', '/admin/audit': '日志中心',
  }
  const documentTitle = path.startsWith('/app/connections/')
    ? '连接详情'
    : path.startsWith('/app/access-keys/')
      ? '密钥详情'
      : pageTitles[path] ?? '控制台'

  useEffect(() => {
    document.title = documentTitle === '产品首页' ? 'Syntropy · Agent Workspace' : `${documentTitle} · Syntropy`
  }, [documentTitle])

  const dismissToast = useCallback((id: number) => {
    setToasts((items) => items.filter((toast) => toast.id !== id))
  }, [])

  const notify = useCallback((title: string, description?: string, tone: 'success' | 'danger' | 'info' = 'success') => {
    toastIdRef.current += 1
    const id = toastIdRef.current
    setToasts((items) => [...items.slice(-2), { id, title, description, tone }])
    window.setTimeout(() => dismissToast(id), 4200)
  }, [dismissToast])

  const loadWorkspace = useCallback(async (externalAccessKeysEnabled = false) => {
    const [connectionResult, keyResult, modelResult, providerResult, usageResult, trendResult, requestResult] = await Promise.all([
      api.listConnections(), externalAccessKeysEnabled ? api.listAccessKeys() : Promise.resolve({ data: [] }), api.listModels(), api.listProviders(), api.usageSummary('30d'),
      api.usageTimeseries('30d'), api.listRequests('30d', 50),
    ])
    setConnections(connectionResult.data)
    setAccessKeys(keyResult.data)
    setModels(modelResult.data)
    setProviders(providerResult.data)
    setSummary(usageResult)
    setTrend(trendResult.data)
    setRequests(requestResult.data)
  }, [])

  const applySession = useCallback(async (next: SessionResponse) => {
    setSession(next)
    setCsrfToken(next.csrf_token)
    try {
      await loadWorkspace(next.user.externalAccessKeysEnabled)
    } catch (err) {
      notify('工作区数据加载失败', err instanceof Error ? err.message : '请刷新页面后重试。', 'danger')
    }
  }, [loadWorkspace, notify])

  useEffect(() => {
    let active = true

    async function initialize() {
      const [configResult, sessionResult] = await Promise.allSettled([
        api.publicConfig(),
        api.session(),
      ])
      if (!active) return

      if (configResult.status === 'fulfilled') {
        setBaseUrl(configResult.value.gateway_base_url)
        if (configResult.value.environment) setEnvironment(configResult.value.environment)
        setRegistrationEnabled(configResult.value.registration_enabled)
        setGitHubOAuthEnabled(configResult.value.github_oauth_enabled)
        setGitHubOAuthSignupEnabled(configResult.value.github_oauth_signup_enabled)
        setGoogleOAuthEnabled(configResult.value.google_oauth_enabled)
        setGoogleOAuthSignupEnabled(configResult.value.google_oauth_signup_enabled)
        setLanxinOAuthEnabled(configResult.value.lanxin_oauth_enabled)
        setLanxinOAuthSignupEnabled(configResult.value.lanxin_oauth_signup_enabled)
        setEmailDeliveryEnabled(configResult.value.email_delivery_enabled)
        setSyntropyIssuesEnabled(configResult.value.syntropy_issues_enabled)
      }
      if (sessionResult.status === 'fulfilled') {
        await applySession(sessionResult.value)
      }
      if (active) setReady(true)
    }

    initialize().catch(() => {
      if (active) setReady(true)
    })
    return () => { active = false }
  }, [applySession])

  useEffect(() => {
    if (!ready) return
    if (path === '/register' && !registrationEnabled) {
      navigate('/login')
      return
    }
    if (authMode && session) {
      navigate(authReturnPath())
      return
    }
    const protectedPath = path.startsWith('/app') || path.startsWith('/admin')
    if (!protectedPath) return
    if (session) {
      if (path.startsWith('/admin') && !session.user.isPlatformAdmin) navigate('/app/overview')
      if (path.startsWith('/app/access-keys') && !session.user.externalAccessKeysEnabled) navigate('/app/models')
      if (path === '/app/onboarding' && !session.user.externalAccessKeysEnabled) navigate('/app/models')
      return
    }
    api.session().then(applySession).catch(() => {
      clearCsrfToken()
      navigate('/login')
    })
  }, [ready, path, session, authMode, registrationEnabled, applySession, navigate])

  const logout = useCallback(async () => {
    try {
      await api.logout()
    } catch {
      // Clear local state even if the session already expired.
    } finally {
      clearCsrfToken()
      setSession(null)
      setConnections([])
      setAccessKeys([])
      setModels([])
      setProviders([])
      setSummary(null)
      setTrend([])
      setRequests([])
      setFeedbackOpen(false)
      navigate('/login')
    }
  }, [navigate])

  const handleProfileUpdated = useCallback((user: SessionResponse['user']) => {
    setSession((current) => current ? { ...current, user } : current)
  }, [])

  const refreshWorkspace = useCallback(async () => {
    try {
      await loadWorkspace(session?.user.externalAccessKeysEnabled)
      notify('控制台数据已刷新')
    } catch (err) {
      notify('刷新失败', err instanceof Error ? err.message : '请稍后重试。', 'danger')
    }
  }, [loadWorkspace, notify, session?.user.externalAccessKeysEnabled])

  const isPublicPage = path === '/' || path === '/download' || path === '/guide/install' || path === '/models'
  if (isPublicPage) {
    return <PublicSite path={path} navigate={navigate} signedIn={Boolean(session)} githubEnabled={githubOAuthEnabled} googleEnabled={googleOAuthEnabled} lanxinEnabled={lanxinOAuthEnabled} />
  }
  if (!ready) {
    return <div className="auth-shell"><div className="auth-form-column"><div className="auth-card"><p>正在加载控制台…</p></div></div></div>
  }
  if (path === '/authorize') {
    return (
      <AuthorizePage
        session={session}
        githubEnabled={githubOAuthEnabled}
        googleEnabled={googleOAuthEnabled}
        lanxinEnabled={lanxinOAuthEnabled}
      />
    )
  }
  if (authMode) {
    return (
      <AuthPage
        mode={authMode}
        navigate={navigate}
        registrationEnabled={registrationEnabled}
        githubOAuthEnabled={githubOAuthEnabled}
        githubOAuthSignupEnabled={githubOAuthSignupEnabled}
        googleOAuthEnabled={googleOAuthEnabled}
        googleOAuthSignupEnabled={googleOAuthSignupEnabled}
        lanxinOAuthEnabled={lanxinOAuthEnabled}
        lanxinOAuthSignupEnabled={lanxinOAuthSignupEnabled}
        emailDeliveryEnabled={emailDeliveryEnabled}
        onAuthenticated={applySession}
      />
    )
  }
  if ((path.startsWith('/app') || path.startsWith('/admin')) && !session) {
    return <div className="auth-shell"><div className="auth-form-column"><div className="auth-card"><p>正在确认登录状态…</p></div></div></div>
  }
  if (path.startsWith('/admin') && session && !session.user.isPlatformAdmin) {
    return <ConsoleShell path={path} navigate={navigate} theme={theme} setTheme={setTheme} session={session} onLogout={logout} connections={connections} accessKeys={accessKeys} environment={environment} syntropyIssuesEnabled={syntropyIssuesEnabled} onOpenFeedback={() => setFeedbackOpen(true)}><NotFoundPage navigate={navigate} /></ConsoleShell>
  }

  return (
    <>
      <ConsoleShell path={path} navigate={navigate} theme={theme} setTheme={setTheme} session={session} onLogout={logout} connections={connections} accessKeys={accessKeys} environment={environment} syntropyIssuesEnabled={syntropyIssuesEnabled} onOpenFeedback={() => setFeedbackOpen(true)}>
        {(path === '/app' || path === '/app/overview') && (
          <OverviewPage connections={connections} accessKeys={accessKeys} externalAccessKeysEnabled={session?.user.externalAccessKeysEnabled ?? false} navigate={navigate} copied={notify} summary={summary} trend={trend} requests={requests} onRefresh={refreshWorkspace} />
        )}
        {path === '/app/onboarding' && <OnboardingPage connections={connections} models={models.filter((model) => model.sources?.includes('personal'))} providers={providers} setConnections={setConnections} setAccessKeys={setAccessKeys} setModels={setModels} navigate={navigate} notify={notify} />}
        {path === '/app/models' && <ModelsPage models={models} />}
        {path === '/app/connections' && <ConnectionsPage connections={connections} providers={providers} setConnections={setConnections} setModels={setModels} navigate={navigate} notify={notify} />}
        {path.startsWith('/app/connections/') && (
          <ConnectionDetailPage connectionId={path.split('/').at(-1) ?? ''} connections={connections} setConnections={setConnections} navigate={navigate} notify={notify} />
        )}
        {(path === '/app/access-keys' || path.startsWith('/app/access-keys/')) && (
          <AccessKeysPage accessKeys={accessKeys} setAccessKeys={setAccessKeys} models={models.filter((model) => model.sources?.includes('personal'))} summary={summary} notify={notify} initialKeyId={path.startsWith('/app/access-keys/') ? path.split('/').at(-1) : undefined} />
        )}
        {path === '/app/usage' && <UsagePage models={models} notify={notify} />}
        {path === '/app/settings' && <SettingsPage theme={theme} setTheme={setTheme} notify={notify} session={session} onLogout={logout} onProfileUpdated={handleProfileUpdated} onOpenConnections={() => navigate('/app/connections')} />}
        {path === '/admin/users' && <AdminUsersPage notify={notify} currentUserId={session?.user.id ?? ''} />}
        {path === '/admin/usage' && <AdminUsagePage notify={notify} navigate={navigate} />}
        {path === '/admin/models' && <AdminModelsPage notify={notify} />}
        {path === '/admin/feedback' && <AdminFeedbackPage notify={notify} />}
        {path === '/admin/health' && <AdminHealthPage notify={notify} navigate={navigate} />}
        {path === '/admin/audit' && <AdminAuditPage notify={notify} />}
        {!['/app', '/app/overview', '/app/onboarding', '/app/models', '/app/connections', '/app/access-keys', '/app/usage', '/app/settings', '/admin/users', '/admin/usage', '/admin/models', '/admin/feedback', '/admin/health', '/admin/audit'].includes(path) && !path.startsWith('/app/connections/') && !path.startsWith('/app/access-keys/') && <NotFoundPage navigate={navigate} />}
      </ConsoleShell>
      {syntropyIssuesEnabled && <FeedbackComposer open={feedbackOpen} onClose={() => setFeedbackOpen(false)} notify={notify} />}
      <ToastHost toasts={toasts} onDismiss={dismissToast} />
    </>
  )
}

function ConsoleShell({
  path,
  navigate,
  theme,
  setTheme,
  session,
  onLogout,
  connections,
  accessKeys,
  environment,
  syntropyIssuesEnabled,
  onOpenFeedback,
  children,
}: {
  path: string
  navigate: (path: string) => void
  theme: ThemePreference
  setTheme: (theme: ThemePreference) => void
  session: SessionResponse | null
  onLogout: () => void
  connections: ModelConnection[]
  accessKeys: AccessKey[]
  environment: string
  syntropyIssuesEnabled: boolean
  onOpenFeedback: () => void
  children: React.ReactNode
}) {
  const [mobileOpen, setMobileOpen] = useState(false)

  useEffect(() => {
    setMobileOpen(false)
  }, [path])

  const isPlatformAdmin = Boolean(session?.user.isPlatformAdmin)
  const workspaceNav = mainNav.filter((item) => !item.requiresExternalAccessKeys || session?.user.externalAccessKeysEnabled)
  const allNav = isPlatformAdmin ? [...workspaceNav, ...adminNav] : workspaceNav
  const current =
    allNav.find((item) => path.startsWith(item.path))?.label ??
    (path === '/' ? '概览' : path.startsWith('/app/onboarding') ? '首次接入' : path.startsWith('/app/connections') ? '自由上游' : '控制台')

  return (
    <div className="app-shell">
      <button
        type="button"
        className={`sidebar-backdrop ${mobileOpen ? 'is-visible' : ''}`}
        aria-label="关闭导航"
        tabIndex={mobileOpen ? 0 : -1}
        onClick={() => setMobileOpen(false)}
      />
      <aside className={`sidebar ${mobileOpen ? 'is-open' : ''}`}>
        <div className="sidebar-brand-row">
          <Logo />
          <IconButton
            className="sidebar-close"
            label="关闭导航"
            icon={X}
            onClick={() => setMobileOpen(false)}
          />
        </div>

        <button type="button" className="workspace-switcher" onClick={() => navigate('/app/settings')}>
          <span className="workspace-avatar">{(session?.tenant.name ?? '个人空间').slice(0, 1)}</span>
          <span><strong>{session?.tenant.name ?? '个人空间'}</strong><small>{session?.tenant.kind === 'team' ? '团队空间' : '个人账户'}</small></span>
          <CaretDown size={15} aria-hidden="true" />
        </button>

        <nav className="sidebar-nav" aria-label="主导航">
          <div className="nav-section">
            <span className="nav-section-label">工作区</span>
            {workspaceNav.map(({ path: itemPath, label, icon: Icon }) => (
              <a
                key={itemPath}
                href={itemPath}
                className={isNavActive(path, itemPath) ? 'is-active' : undefined}
                aria-current={isNavActive(path, itemPath) ? 'page' : undefined}
                onClick={(event) => { event.preventDefault(); navigate(itemPath) }}
              >
                <Icon size={19} weight={isNavActive(path, itemPath) ? 'fill' : 'regular'} aria-hidden="true" />
                <span>{label}</span>
              </a>
            ))}
          </div>
          {isPlatformAdmin && (
            <div className="nav-section">
              <span className="nav-section-label">管理</span>
              {adminNav.map(({ path: itemPath, label, icon: Icon }) => (
                <a
                  key={itemPath}
                  href={itemPath}
                  className={path.startsWith(itemPath) ? 'is-active' : undefined}
                  aria-current={path.startsWith(itemPath) ? 'page' : undefined}
                  onClick={(event) => { event.preventDefault(); navigate(itemPath) }}
                >
                  <Icon size={19} weight={path.startsWith(itemPath) ? 'fill' : 'regular'} aria-hidden="true" />
                  <span>{label}</span>
                </a>
              ))}
            </div>
          )}
        </nav>

      </aside>

      <div className="main-shell">
        <header className="topbar">
          <div className="topbar-left">
            <IconButton className="mobile-menu-button" label="打开导航" icon={List} onClick={() => setMobileOpen(true)} />
            <div className="breadcrumbs"><span>控制台</span><i>/</i><strong>{current}</strong></div>
          </div>
          <div className="topbar-right">
            <StatusDot tone={environment === 'production' ? 'success' : 'info'}>{environmentLabel(environment)}</StatusDot>
            <NotificationMenu navigate={navigate} connections={connections} accessKeys={accessKeys} />
            <UserMenu theme={theme} setTheme={setTheme} navigate={navigate} session={session} onLogout={onLogout} onOpenFeedback={onOpenFeedback} syntropyIssuesEnabled={syntropyIssuesEnabled} />
          </div>
        </header>
        <main className="page-shell">{children}</main>
      </div>
    </div>
  )
}

function isNavActive(path: string, itemPath: string) {
  if (itemPath === '/app/connections') return path.startsWith('/app/connections')
  return path === itemPath
}

function NotificationMenu({
  navigate,
  connections,
  accessKeys,
}: {
  navigate: (path: string) => void
  connections: ModelConnection[]
  accessKeys: AccessKey[]
}) {
  const attentionConnections = connections.filter((connection) => connection.status === 'action-needed')
  const expiringKeys = accessKeys.filter((key) => key.status === 'expiring')
  const count = attentionConnections.length + expiringKeys.length

  return (
    <details className="popover-menu notification-menu">
      <summary className="icon-button" aria-label={`通知，${count} 项`}>
        <Bell size={19} />
        {count > 0 && <span className="notification-dot" />}
      </summary>
      <div className="popover-panel">
        <div className="popover-heading"><strong>需要处理</strong><span>{count} 项</span></div>
        {attentionConnections.map((connection) => (
          <button key={connection.id} type="button" className="notification-item" onClick={() => navigate(`/app/connections/${connection.id}`)}>
            <span className="notification-icon notification-icon--warning">!</span>
            <div><strong>{connection.name} 需要检查</strong><p>{connection.lastErrorClass ? `最近错误：${connection.lastErrorClass}` : '上游验证未通过。'}</p><span>模型连接</span></div>
          </button>
        ))}
        {expiringKeys.map((key) => (
          <button key={key.id} type="button" className="notification-item" onClick={() => navigate(`/app/access-keys/${key.id}`)}>
            <span className="notification-icon notification-icon--info">i</span>
            <div><strong>{key.name} 即将到期</strong><p>请在到期前创建替代密钥并切换客户端。</p><span>{key.expiresAt ?? ''}</span></div>
          </button>
        ))}
        {count === 0 && <div className="notification-empty">当前没有需要处理的通知。</div>}
      </div>
    </details>
  )
}

function environmentLabel(environment: string) {
  if (environment === 'production') return '生产环境'
  if (environment === 'staging') return '测试环境'
  return '本地开发'
}

function UserMenu({
  theme,
  setTheme,
  navigate,
  session,
  onLogout,
  onOpenFeedback,
  syntropyIssuesEnabled,
}: {
  theme: ThemePreference
  setTheme: (theme: ThemePreference) => void
  navigate: (path: string) => void
  session: SessionResponse | null
  onLogout: () => void
  onOpenFeedback: () => void
  syntropyIssuesEnabled: boolean
}) {
  const displayName = session?.user.displayName ?? '用户'
  const email = session?.user.email ?? ''
  const avatarText = displayName.slice(0, 1)
  return (
    <details className="popover-menu user-menu">
      <summary className="user-menu-trigger">
        <span className="avatar">{avatarText}</span>
        <span className="user-menu-copy"><strong>{displayName}</strong><small>{session?.tenant.name ?? "个人空间"}</small></span>
        <CaretDown size={14} />
      </summary>
      <div className="popover-panel user-panel">
        <div className="user-panel-head"><span className="avatar avatar--large">{avatarText}</span><div><strong>{displayName}</strong><span>{email}</span></div></div>
        <div className="user-panel-links">
          <button type="button" onClick={() => navigate('/app/settings')}><GearSix size={16} /> 账户设置</button>
          {session?.user.externalAccessKeysEnabled && <button type="button" onClick={() => navigate('/app/onboarding')}><Cube size={16} /> 接入向导</button>}
          {syntropyIssuesEnabled && (
            <button type="button" onClick={(event) => { event.currentTarget.closest('details')?.removeAttribute('open'); onOpenFeedback() }}><ChatCircleDots size={16} /> 上报 Syntropy 问题</button>
          )}
        </div>
        <div className="menu-theme-section">
          <span>主题</span>
          <div className="menu-theme-switcher">
            <button type="button" className={theme === 'light' ? 'is-active' : undefined} onClick={() => setTheme('light')} aria-label="浅色主题"><Sun size={16} /></button>
            <button type="button" className={theme === 'dark' ? 'is-active' : undefined} onClick={() => setTheme('dark')} aria-label="深色主题"><Moon size={16} /></button>
            <button type="button" className={theme === 'system' ? 'is-active' : undefined} onClick={() => setTheme('system')} aria-label="跟随系统"><Desktop size={16} /></button>
          </div>
        </div>
        <button type="button" className="user-signout" onClick={onLogout}><SignOut size={16} /> 退出登录</button>
      </div>
    </details>
  )
}

function NotFoundPage({ navigate }: { navigate: (path: string) => void }) {
  return (
    <div className="not-found">
      <span>404</span>
      <h1>没有找到这个页面</h1>
      <p>链接可能已经更新，或者你没有访问该页面的权限。</p>
      <Button variant="primary" onClick={() => navigate('/app/overview')}>返回概览</Button>
    </div>
  )
}


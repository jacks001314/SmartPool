import {
  CheckCircle,
  Database,
  Desktop,
  Key,
  DeviceMobile,
  LockKey,
  Monitor,
  Moon,
  Plugs,
  ShieldCheck,
  SignOut,
  Sun,
  UserCircle,
} from '@phosphor-icons/react'
import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { api, type LoginSessionInfo, type SessionResponse, type UserInfo } from '../api'
import {
  Button,
  Card,
  Field,
  PageHeader,
  TextInput,
} from '../components/ui'
import type { ThemePreference } from '../types'

type SettingsTab = 'profile' | 'security' | 'data' | 'advanced'

type Notify = (title: string, description?: string, tone?: 'success' | 'danger' | 'info') => void

type DesktopGrant = {
  id: string
  device_name: string
  client_id: string
  created_at: string
  last_used_at?: string
  revoked_at?: string
  expires_at: string
}

export function SettingsPage({
  theme,
  setTheme,
  notify,
  session,
  onLogout,
  onProfileUpdated,
  onOpenConnections,
}: {
  theme: ThemePreference
  setTheme: (theme: ThemePreference) => void
  notify: Notify
  session: SessionResponse | null
  onLogout: () => void
  onProfileUpdated: (user: UserInfo) => void
  onOpenConnections: () => void
}) {
  const [tab, setTab] = useState<SettingsTab>('profile')
  const [displayName, setDisplayName] = useState(session?.user.displayName ?? '')
  const [profileBusy, setProfileBusy] = useState(false)
  const [currentPassword, setCurrentPassword] = useState('')
  const [newPassword, setNewPassword] = useState('')
  const [confirmation, setConfirmation] = useState('')
  const [passwordError, setPasswordError] = useState('')
  const [passwordBusy, setPasswordBusy] = useState(false)
  const [sessions, setSessions] = useState<LoginSessionInfo[]>([])
  const [sessionsLoading, setSessionsLoading] = useState(false)
  const [revokingSession, setRevokingSession] = useState<string | null>(null)
  const [desktopGrants, setDesktopGrants] = useState<DesktopGrant[]>([])
  const [desktopGrantsLoading, setDesktopGrantsLoading] = useState(false)
  const [revokingDesktopGrant, setRevokingDesktopGrant] = useState<string | null>(null)

  useEffect(() => {
    setDisplayName(session?.user.displayName ?? '')
  }, [session?.user.displayName])

  const loadSessions = useCallback(async () => {
    setSessionsLoading(true)
    try {
      const result = await api.listSessions()
      setSessions(result.data)
    } catch (err) {
      notify('无法读取登录会话', err instanceof Error ? err.message : '请稍后重试。', 'danger')
    } finally {
      setSessionsLoading(false)
    }
  }, [notify])

  const loadDesktopGrants = useCallback(async () => {
    setDesktopGrantsLoading(true)
    try {
      const result = await api.desktopGrants()
      setDesktopGrants(result.data)
    } catch (err) {
      notify('无法读取设备授权', err instanceof Error ? err.message : '请稍后重试。', 'danger')
    } finally {
      setDesktopGrantsLoading(false)
    }
  }, [notify])

  useEffect(() => {
    if (tab !== 'security') return
    void loadSessions()
    void loadDesktopGrants()
  }, [tab, loadSessions, loadDesktopGrants])

  async function saveProfile(event: FormEvent) {
    event.preventDefault()
    if (!displayName.trim()) {
      notify('显示名称不能为空', undefined, 'danger')
      return
    }
    setProfileBusy(true)
    try {
      const result = await api.updateProfile(displayName.trim())
      onProfileUpdated(result.user)
      notify('账户信息已保存')
    } catch (err) {
      notify('账户信息保存失败', err instanceof Error ? err.message : '请稍后重试。', 'danger')
    } finally {
      setProfileBusy(false)
    }
  }

  async function updatePassword(event: FormEvent) {
    event.preventDefault()
    setPasswordError('')
    if (newPassword.length < 10) {
      setPasswordError('新密码至少需要 10 个字符。')
      return
    }
    if (newPassword !== confirmation) {
      setPasswordError('两次输入的新密码不一致。')
      return
    }
    setPasswordBusy(true)
    try {
      await api.changePassword(currentPassword, newPassword)
      setCurrentPassword('')
      setNewPassword('')
      setConfirmation('')
      notify('密码已更新', '其他浏览器中的登录会话已退出。')
      await loadSessions()
    } catch (err) {
      setPasswordError(err instanceof Error ? err.message : '密码更新失败，请稍后重试。')
    } finally {
      setPasswordBusy(false)
    }
  }

  async function revokeSession(id: string) {
    setRevokingSession(id)
    try {
      await api.revokeSession(id)
      setSessions((items) => items.filter((item) => item.id !== id))
      notify('登录会话已撤销')
    } catch (err) {
      notify('撤销会话失败', err instanceof Error ? err.message : '请稍后重试。', 'danger')
    } finally {
      setRevokingSession(null)
    }
  }

  async function revokeDesktopGrant(grant: DesktopGrant) {
    setRevokingDesktopGrant(grant.id)
    try {
      await api.revokeDesktopGrant(grant.id)
      setDesktopGrants((items) =>
        items.map((item) =>
          item.id === grant.id ? { ...item, revoked_at: new Date().toISOString() } : item,
        ),
      )
      notify('设备授权已撤销', `${grant.device_name || '该设备'}需要重新登录才能继续使用。`)
    } catch (err) {
      notify('撤销设备授权失败', err instanceof Error ? err.message : '请稍后重试。', 'danger')
    } finally {
      setRevokingDesktopGrant(null)
    }
  }

  async function revokeOtherSessions() {
    const others = sessions.filter((item) => !item.is_current)
    if (others.length === 0) {
      notify('没有其他登录会话', undefined, 'info')
      return
    }
    setRevokingSession('others')
    try {
      await Promise.all(others.map((item) => api.revokeSession(item.id)))
      await loadSessions()
      notify('其他会话已撤销', `已退出 ${others.length} 个设备。`)
    } catch (err) {
      notify('部分会话撤销失败', err instanceof Error ? err.message : '请刷新后重试。', 'danger')
    } finally {
      setRevokingSession(null)
    }
  }

  return (
    <div className="page-stack">
      <PageHeader title="设置" />

      <div className="settings-layout">
        <nav className="settings-nav" aria-label="设置分类">
          <button type="button" className={tab === 'profile' ? 'is-active' : undefined} aria-pressed={tab === 'profile'} onClick={() => setTab('profile')}>
            <UserCircle size={18} /> 账户与外观
          </button>
          <button type="button" className={tab === 'security' ? 'is-active' : undefined} aria-pressed={tab === 'security'} onClick={() => setTab('security')}>
            <ShieldCheck size={18} /> 登录与安全
          </button>
          <button type="button" className={tab === 'data' ? 'is-active' : undefined} aria-pressed={tab === 'data'} onClick={() => setTab('data')}>
            <Database size={18} /> 数据与隐私
          </button>
          <button type="button" className={tab === 'advanced' ? 'is-active' : undefined} aria-pressed={tab === 'advanced'} onClick={() => setTab('advanced')}>
            <Plugs size={18} /> 高级
          </button>
        </nav>

        <div className="settings-content">
          {tab === 'profile' && (
            <>
              <Card className="settings-card">
                <div className="settings-card-heading">
                  <div><h2>账户信息</h2><p>显示名称会出现在控制台和审计记录中。</p></div>
                </div>
                <form className="settings-form" onSubmit={saveProfile}>
                  <Field label="显示名称" htmlFor="settings-name">
                    <TextInput
                      id="settings-name"
                      value={displayName}
                      onChange={(event) => setDisplayName(event.target.value)}
                      maxLength={100}
                    />
                  </Field>
                  <Field label="邮箱" htmlFor="settings-email" hint="邮箱地址用于登录验证与密码重置。">
                    <div className="input-with-action">
                      <TextInput id="settings-email" value={session?.user.email ?? ''} readOnly />
                      <span className="input-trailing-label">
                        {session?.user.emailVerifiedAt ? '已验证' : '待验证'}
                      </span>
                    </div>
                  </Field>
                  <Field label="个人空间" htmlFor="settings-workspace">
                    <TextInput id="settings-workspace" value={session?.tenant.name ?? ''} readOnly />
                  </Field>
                  <div className="settings-form-actions">
                    <Button type="submit" variant="primary" loading={profileBusy}>保存修改</Button>
                  </div>
                </form>
              </Card>

              <Card className="settings-card">
                <div className="settings-card-heading">
                  <div><h2>外观</h2><p>主题偏好保存在当前浏览器中。</p></div>
                </div>
                <div className="theme-picker">
                  <ThemeOption icon={Desktop} label="跟随系统" value="system" current={theme} setTheme={setTheme} />
                  <ThemeOption icon={Sun} label="浅色" value="light" current={theme} setTheme={setTheme} />
                  <ThemeOption icon={Moon} label="深色" value="dark" current={theme} setTheme={setTheme} />
                </div>
              </Card>
            </>
          )}

          {tab === 'security' && (
            <>
              <Card className="settings-card">
                <div className="settings-card-heading">
                  <div><h2>修改密码</h2><p>修改后，其他设备上的登录会话会立即退出。</p></div>
                </div>
                <form className="settings-form" onSubmit={updatePassword}>
                  <Field label="当前密码" htmlFor="current-password">
                    <TextInput
                      id="current-password"
                      type="password"
                      autoComplete="current-password"
                      value={currentPassword}
                      onChange={(event) => { setCurrentPassword(event.target.value); setPasswordError('') }}
                    />
                  </Field>
                  <div className="form-grid form-grid--two">
                    <Field label="新密码" htmlFor="new-password">
                      <TextInput
                        id="new-password"
                        type="password"
                        autoComplete="new-password"
                        value={newPassword}
                        onChange={(event) => { setNewPassword(event.target.value); setPasswordError('') }}
                      />
                    </Field>
                    <Field label="确认新密码" htmlFor="confirm-password">
                      <TextInput
                        id="confirm-password"
                        type="password"
                        autoComplete="new-password"
                        value={confirmation}
                        onChange={(event) => { setConfirmation(event.target.value); setPasswordError('') }}
                      />
                    </Field>
                  </div>
                  {passwordError && <div className="inline-alert inline-alert--danger" role="alert">{passwordError}</div>}
                  <div className="settings-form-actions">
                    <Button type="submit" variant="primary" loading={passwordBusy} disabled={!currentPassword || !newPassword}>更新密码</Button>
                  </div>
                </form>
              </Card>

              <Card className="settings-card">
                <div className="settings-card-heading">
                  <div>
                    <h2>登录会话</h2>
                    <p>{sessionsLoading ? '正在读取会话…' : `当前账号有 ${sessions.length} 个活跃会话。`}</p>
                  </div>
                  <Button
                    variant="secondary"
                    icon={SignOut}
                    loading={revokingSession === 'others'}
                    disabled={sessionsLoading || sessions.length < 2}
                    onClick={revokeOtherSessions}
                  >
                    撤销其他会话
                  </Button>
                </div>
                <div className="session-list">
                  {sessions.map((item) => (
                    <div className="session-item" key={item.id}>
                      <span className="session-icon">
                        {isMobileAgent(item.user_agent) ? <DeviceMobile size={20} weight="duotone" /> : <Monitor size={20} weight="duotone" />}
                      </span>
                      <div>
                        <strong>
                          {describeUserAgent(item.user_agent)}
                          {item.is_current && <span className="current-session">当前会话</span>}
                        </strong>
                        <p>创建于 {formatDate(item.created_at)} · 最近活跃 {formatDate(item.last_seen_at)}</p>
                      </div>
                      {!item.is_current && (
                        <Button
                          variant="ghost"
                          size="sm"
                          loading={revokingSession === item.id}
                          onClick={() => revokeSession(item.id)}
                        >
                          撤销
                        </Button>
                      )}
                    </div>
                  ))}
                  {!sessionsLoading && sessions.length === 0 && (
                    <p className="muted-copy">没有可显示的活跃会话。</p>
                  )}
                </div>
              </Card>

              <Card className="settings-card">
                <div className="settings-card-heading">
                  <div>
                    <h2>桌面设备</h2>
                    <p>{desktopGrantsLoading ? '正在读取设备授权…' : `已授权 ${desktopGrants.filter(isActiveDesktopGrant).length} 台设备使用此账号。`}</p>
                  </div>
                  <Button
                    variant="secondary"
                    loading={desktopGrantsLoading}
                    onClick={() => void loadDesktopGrants()}
                  >
                    刷新
                  </Button>
                </div>
                <div className="session-list">
                  {desktopGrants.map((grant) => {
                    const active = isActiveDesktopGrant(grant)
                    return (
                      <div className="session-item" key={grant.id}>
                        <span className="session-icon"><Key size={20} weight="duotone" /></span>
                        <div>
                          <strong>
                            {grant.device_name || '未命名设备'}
                            {!active && <span className="current-session">{grant.revoked_at ? '已撤销' : '已过期'}</span>}
                          </strong>
                          <p>
                            客户端 {grant.client_id} · 授权于 {formatDate(grant.created_at)} · 最后使用 {grant.last_used_at ? formatDate(grant.last_used_at) : '尚未使用'}
                          </p>
                          <p>有效期至 {formatDate(grant.expires_at)}</p>
                        </div>
                        {active && (
                          <Button
                            variant="ghost"
                            size="sm"
                            loading={revokingDesktopGrant === grant.id}
                            onClick={() => void revokeDesktopGrant(grant)}
                          >
                            撤销
                          </Button>
                        )}
                      </div>
                    )
                  })}
                  {!desktopGrantsLoading && desktopGrants.length === 0 && (
                    <p className="muted-copy">还没有桌面设备使用此账号。首次登录桌面应用后，设备会显示在这里。</p>
                  )}
                </div>
              </Card>

              <Card className="settings-card">
                <div className="settings-card-heading">
                  <div><h2>当前登录</h2><p>退出后需要重新输入邮箱和密码。</p></div>
                  <Button variant="danger-soft" icon={SignOut} onClick={onLogout}>退出登录</Button>
                </div>
              </Card>
            </>
          )}

          {tab === 'advanced' && (
            <Card className="settings-card">
              <div className="settings-card-heading">
                <div>
                  <h2>自由上游</h2>
                  <p>使用个人 API Key、企业配额或自建兼容接口。</p>
                </div>
                <Button variant="secondary" icon={Plugs} onClick={onOpenConnections}>
                  管理自由上游
                </Button>
              </div>
            </Card>
          )}

          {tab === 'data' && (
            <>
              <Card className="settings-card">
                <div className="settings-card-heading">
                  <div><h2>请求元数据</h2><p>网关只保存排障和计费所需的最小字段。</p></div>
                </div>
                <div className="data-note">
                  <LockKey size={18} weight="duotone" />
                  <span>请求正文、模型响应正文和完整 Provider Key 都不会写入请求日志。</span>
                </div>
                <dl className="detail-list">
                  <div><dt>保留字段</dt><dd>模型、状态码、Token、费用、延迟和错误分类</dd></div>
                  <div><dt>默认保留期</dt><dd>30 天</dd></div>
                  <div><dt>凭据存储</dt><dd>AES-256-GCM 加密，按租户和连接隔离</dd></div>
                  <div><dt>访问密钥存储</dt><dd>数据库只保存 HMAC 与最后四位</dd></div>
                </dl>
              </Card>

              <Card className="settings-card">
                <div className="settings-card-heading">
                  <div><h2>账户安全</h2><p>如需停用账号或清理全部网关数据，请联系平台管理员完成身份核验。</p></div>
                  <ShieldCheck size={22} weight="duotone" className="text-success" />
                </div>
              </Card>
            </>
          )}
        </div>
      </div>
    </div>
  )
}

function ThemeOption({
  icon: Icon,
  label,
  value,
  current,
  setTheme,
}: {
  icon: typeof Sun
  label: string
  value: ThemePreference
  current: ThemePreference
  setTheme: (theme: ThemePreference) => void
}) {
  return (
    <button type="button" className={current === value ? 'theme-option is-active' : 'theme-option'} onClick={() => setTheme(value)}>
      <span className="theme-preview">
        <span className="theme-preview-sidebar" />
        <span className="theme-preview-content"><span /><span /><span /></span>
      </span>
      <span><Icon size={16} /> {label}</span>
      {current === value && <CheckCircle size={17} weight="fill" />}
    </button>
  )
}

function describeUserAgent(userAgent: string) {
  const value = (userAgent ?? '').toLowerCase()
  const browser = value.includes('edg/') ? 'Edge' : value.includes('chrome/') ? 'Chrome' : value.includes('firefox/') ? 'Firefox' : value.includes('safari/') ? 'Safari' : '未知浏览器'
  const system = value.includes('windows') ? 'Windows' : value.includes('mac os') || value.includes('macintosh') ? 'macOS' : value.includes('android') ? 'Android' : value.includes('iphone') || value.includes('ipad') ? 'iOS' : value.includes('linux') ? 'Linux' : '未知系统'
  return `${browser} · ${system}`
}

function isMobileAgent(userAgent: string) {
  return /iphone|ipad|android|mobile/i.test(userAgent ?? '')
}

function isActiveDesktopGrant(grant: DesktopGrant) {
  if (grant.revoked_at) return false
  const expiresAt = new Date(grant.expires_at).getTime()
  return !Number.isNaN(expiresAt) && expiresAt > Date.now()
}

function formatDate(value: string) {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return '未知时间'
  return date.toLocaleString('zh-CN', { hour12: false })
}

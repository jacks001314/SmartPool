import {
  ArrowRight,
  Browser,
  Check,
  CheckCircle,
  Desktop,
  DownloadSimple,
  FileText,
  GitBranch,
  HardDrives,
  LockKey,
  ShieldCheck,
  Sparkle,
  UsersThree,
} from '@phosphor-icons/react'
import { useEffect, useMemo, useState } from 'react'
import { Logo } from '../components/ui'
import { fetchPublicModels, fetchPublicRelease, type PublicModel, type PublicRelease } from '../public-api'

type PublicPageProps = {
  path: string
  navigate: (path: string) => void
  signedIn: boolean
  githubEnabled: boolean
  googleEnabled: boolean
  lanxinEnabled: boolean
}

const platformNames: Record<string, string> = { windows: 'Windows', darwin: 'macOS', linux: 'Linux' }
const archNames: Record<string, string> = { amd64: 'x64', arm64: 'ARM64' }

export function PublicSite({ path, navigate, signedIn, githubEnabled, googleEnabled, lanxinEnabled }: PublicPageProps) {
  const openDownload = () => navigate(signedIn ? '/download' : '/login?return_to=%2Fdownload')

  return (
    <div className="public-site">
      <header className="public-header">
        <a className="public-brand" href="/" onClick={(event) => { event.preventDefault(); navigate('/') }}>
          <Logo />
        </a>
        <nav aria-label="产品导航">
          <a href="/models" aria-current={path === '/models' ? 'page' : undefined} onClick={(event) => { event.preventDefault(); navigate('/models') }}>模型服务</a>
          <a href="/download" aria-current={path === '/download' && signedIn ? 'page' : undefined} onClick={(event) => { event.preventDefault(); openDownload() }}>下载</a>
          <a href="/guide/install" aria-current={path === '/guide/install' ? 'page' : undefined} onClick={(event) => { event.preventDefault(); navigate('/guide/install') }}>安装指南</a>
        </nav>
        <div className="public-actions">
          {signedIn ? (
            <button type="button" className="button button--primary button--md" onClick={() => navigate('/app/overview')}>进入控制台</button>
          ) : (
            <>
              <button type="button" className="public-login" onClick={() => navigate('/login')}>登录</button>
              <button type="button" className="button button--primary button--md" onClick={openDownload}>下载 Syntropy</button>
            </>
          )}
        </div>
      </header>
      <main>
        {path === '/' && <PublicHome navigate={navigate} signedIn={signedIn} githubEnabled={githubEnabled} googleEnabled={googleEnabled} lanxinEnabled={lanxinEnabled} onDownload={openDownload} />}
        {path === '/download' && <PublicDownload navigate={navigate} signedIn={signedIn} />}
        {path === '/guide/install' && <InstallGuide navigate={navigate} signedIn={signedIn} onDownload={openDownload} />}
        {path === '/models' && <PublicModels onDownload={openDownload} />}
      </main>
      <footer className="public-footer">
        <span>Syntropy · Agent Workspace</span>
        <div><a href="/terms.html">服务条款</a><a href="/privacy.html">隐私政策</a><a href="/guide/install" onClick={(event) => { event.preventDefault(); navigate('/guide/install') }}>帮助</a></div>
      </footer>
    </div>
  )
}

function PublicHome({ navigate, signedIn, githubEnabled, googleEnabled, lanxinEnabled, onDownload }: { navigate: (path: string) => void; signedIn: boolean; githubEnabled: boolean; googleEnabled: boolean; lanxinEnabled: boolean; onDownload: () => void }) {
  const providers = [lanxinEnabled && '蓝信', githubEnabled && 'GitHub', googleEnabled && 'Google'].filter(Boolean)
  return (
    <>
      <section className="public-hero">
        <div className="public-hero-copy">
          <span className="public-kicker"><span className="public-kicker-dot" />Syntropy for desktop</span>
          <h1>把下一项工作，<br /><span>交给 Agent 团队。</span></h1>
          <p>从项目文件、终端和浏览器，到模型与会话上下文，Syntropy 把本地与远程节点放进同一块可交付的工作区。</p>
          <div className="public-hero-actions">
            {signedIn ? (
              <button className="button button--primary button--lg" type="button" onClick={() => navigate('/app/overview')}>进入控制台 <ArrowRight size={17} /></button>
            ) : (
              <button className="button button--primary button--lg" type="button" onClick={onDownload}><DownloadSimple size={18} weight="bold" /> 下载 Syntropy</button>
            )}
            <button className="public-text-link" type="button" onClick={() => navigate('/guide/install')}>查看安装方式 <ArrowRight size={15} /></button>
          </div>
          <p className="public-platform-note">Windows 10+ · macOS 12+ · 首次启动无需配置</p>
          <div className="public-trust-row">
            <span><ShieldCheck size={16} /> 工件签名校验</span>
            <span><LockKey size={16} /> 凭据留在本机</span>
            {providers.length > 0 && <span><CheckCircle size={16} /> {providers.join(' / ')} 一键登录</span>}
          </div>
        </div>
        <figure className="public-hero-visual">
          <div className="public-window">
            <div className="public-window-bar">
              <span className="public-window-dots" aria-hidden="true"><i /><i /><i /></span>
              <span className="public-window-title">Syntropy</span>
              <span className="public-window-state">桌面工作区</span>
            </div>
            <img
              src="/syntropy-workspace-dark.jpg"
              alt="Syntropy Desktop 的新会话界面，展示项目、Agent 输入框与模型选择"
              width="1600"
              height="992"
              fetchPriority="high"
            />
          </div>
          <figcaption><span>真实界面</span><span>新会话 · 工作区就绪</span></figcaption>
        </figure>
      </section>

      <section className="public-proof-row" aria-label="产品能力">
        <span><Check size={14} weight="bold" /> 项目上下文</span>
        <span><Check size={14} weight="bold" /> 本地与远程节点</span>
        <span><Check size={14} weight="bold" /> 多 Agent 协作</span>
        <span><Check size={14} weight="bold" /> 终端与浏览器</span>
        <span><Check size={14} weight="bold" /> 统一模型入口</span>
      </section>

      <section className="public-feature-section">
        <div className="public-section-heading">
          <div><span className="public-kicker">One workspace</span><h2>工作、工具与上下文，<br />留在同一块工作区。</h2></div>
          <p>Agent 能读取项目、运行命令、检查页面并把结果带回会话。需要你确认的改动和最终产物，也始终留在同一个窗口里。</p>
        </div>
        <div className="public-feature-stage">
          <div className="public-feature-list">
            <article>
              <span className="public-feature-icon"><UsersThree size={20} /></span>
              <div><h3>多 Agent 团队协作</h3><p>拆分任务、保留上下文、查看运行状态与交付结果，并通过 A2A 协作完成更完整的工作。</p></div>
            </article>
            <article>
              <span className="public-feature-icon"><HardDrives size={20} /></span>
              <div><h3>本机与自有服务器</h3><p>在一个工作区里管理本机集群、远程 Master 和 Worker，项目文件与凭据留在你指定的环境中。</p></div>
            </article>
            <article>
              <span className="public-feature-icon"><Browser size={20} /></span>
              <div><h3>浏览器、终端与 Computer Use</h3><p>Agent 可以检查页面、执行命令和操作桌面应用，把每一步结果与截图带回会话。</p></div>
            </article>
            <article>
              <span className="public-feature-icon"><GitBranch size={20} /></span>
              <div><h3>项目、审阅与插件工作台</h3><p>在桌面应用内完成文件浏览、变更审阅、插件运行、自动化与会话恢复。</p></div>
            </article>
          </div>
          <div className="public-workflow-board" aria-label="Syntropy 任务工作流示意">
            <div className="public-workflow-board-head">
              <div><span>工作流</span><strong>一个任务，持续可见</strong></div>
              <em>就绪</em>
            </div>
            <div className="public-workflow-board-list">
              <div className="public-workflow-board-step is-done">
                <span>01</span>
                <div><strong>理解项目</strong><p>读取文件、仓库状态与任务上下文</p></div>
                <em>完成</em>
              </div>
              <div className="public-workflow-board-step is-active">
                <span>02</span>
                <div><strong>执行与验证</strong><p>调用终端、浏览器和需要的工具</p></div>
                <em>进行中</em>
              </div>
              <div className="public-workflow-board-step">
                <span>03</span>
                <div><strong>交付结果</strong><p>变更、产物与证据回到同一会话</p></div>
                <em>待确认</em>
              </div>
            </div>
            <div className="public-workflow-board-foot"><CheckCircle size={16} /><span>上下文连续，过程和结果始终可追溯</span></div>
          </div>
        </div>
      </section>

      <section className="public-dark-section">
        <div className="public-dark-copy">
          <span className="public-kicker">Models & accounts</span>
          <h2>模型连接，<br />登录后自动就绪。</h2>
          <p>使用 Syntropy 模型平台账号，应用会自动读取可用模型并配置本机连接。也可以接入自己的 Provider、ChatGPT 账号或本机模型。</p>
          <div className="public-dark-actions">
            <button type="button" onClick={() => navigate('/models')}>查看模型服务 <ArrowRight size={15} /></button>
            <button type="button" onClick={onDownload}>下载应用</button>
          </div>
        </div>
        <div className="public-model-card" aria-label="Syntropy 模型连接状态">
          <div className="public-model-card-head">
            <span className="public-model-card-mark"><img src="/syntropy-mark.png" alt="" /></span>
            <div><strong>Syntropy 模型平台</strong><span>已登录 · 自动刷新</span></div>
            <em>推荐</em>
          </div>
          <div className="public-model-card-path"><span>模型目录</span><code>/v1/models</code></div>
          <div className="public-model-card-path"><span>连接状态</span><strong><i /> 正常</strong></div>
          <div className="public-model-card-path"><span>凭据</span><span>由应用安全保存</span></div>
          <div className="public-model-card-note"><Sparkle size={15} /><span>在应用内完成一次授权，模型与账户状态会继续保留。</span></div>
        </div>
      </section>

      <section className="public-workflow-section">
        <div className="public-section-lead"><span className="public-kicker">Get started</span><h2>三步，进入第一个会话。</h2></div>
        <div className="public-workflow-grid">
          <article><span>01</span><LockKey size={19} /><h3>登录并下载</h3><p>登录 Syntropy 账号，获取适合当前系统的签名安装包。</p></article>
          <article><span>02</span><DownloadSimple size={19} /><h3>安装并启动</h3><p>运行安装器，准备应用、本地运行时和默认工作区。</p></article>
          <article><span>03</span><Desktop size={19} /><h3>授权并开始</h3><p>在浏览器完成设备授权，模型与本地集群会自动就绪。</p></article>
        </div>
      </section>

      <section className="public-final-cta">
        <div><span className="public-kicker">Start building</span><h2>把下一项工作交给 Syntropy。</h2><p>下载桌面应用，在自己的设备上创建一个完整的 Agent 工作区。</p></div>
        <button className="button button--primary button--lg" type="button" onClick={onDownload}><DownloadSimple size={18} /> 下载 Syntropy</button>
      </section>
    </>
  )
}

function PublicDownload({ navigate, signedIn }: { navigate: (path: string) => void; signedIn: boolean }) {
  const [release, setRelease] = useState<PublicRelease | null>(null)
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)
  useEffect(() => {
    if (!signedIn) {
      setLoading(false)
      return
    }
    const controller = new AbortController()
    setLoading(true)
    fetchPublicRelease(controller.signal).then((result) => { setRelease(result); setError('') }).catch((cause) => { if (!controller.signal.aborted) setError(cause instanceof Error ? cause.message : String(cause)) }).finally(() => { if (!controller.signal.aborted) setLoading(false) })
    return () => controller.abort()
  }, [signedIn])
  const recommended = useMemo(() => {
    if (!release) return null
    const platform = detectClientPlatform()
    return release.downloads.find((item) => item.platform === platform?.platform && item.arch === platform.arch) ?? release.downloads.find((item) => item.platform === platform?.platform) ?? release.downloads[0] ?? null
  }, [release])
  return (
    <section className="public-section public-download-page">
      <div className="public-page-heading"><span className="public-kicker">下载 Syntropy</span><h1>{signedIn ? '选择适合你设备的安装包。' : '登录后获取安装包。'}</h1><p>{signedIn ? '已确认账号登录状态。安装完成后，首次启动会引导你完成本地初始化和设备授权。' : '登录 Syntropy 账号后查看当前签名版本与可用安装包。安装完成后，首次启动会继续引导设备授权。'}</p></div>
      {!signedIn && <div className="public-download-gate"><span className="public-download-gate-icon"><LockKey size={22} /></span><div><span className="public-kicker">Account required</span><h2>下载需要登录。</h2><p>安装包只对已登录用户开放。登录后会回到这里，并自动推荐适合当前设备的版本。</p></div><button className="button button--primary button--lg" type="button" onClick={() => navigate('/login?return_to=%2Fdownload')}>登录并继续下载 <ArrowRight size={18} /></button></div>}
      {signedIn && loading && <div className="public-release-status">正在读取当前签名版本…</div>}
      {signedIn && !loading && error && <div className="public-release-error" role="alert"><strong>暂时无法读取下载信息</strong><p>{error}</p><button type="button" className="public-text-link" onClick={() => window.location.reload()}>重新加载</button></div>}
      {signedIn && release && <>
        <div className="public-release-meta"><span>正式版本 <strong>{release.product_version}</strong></span><span>发布渠道 {release.channel}</span><span>更新于 {formatDate(release.published_at)}</span></div>
        {recommended && <article className="public-recommended"><div><span className="public-kicker">推荐给当前设备</span><h2>{platformNames[recommended.platform] ?? recommended.platform} · {archNames[recommended.arch] ?? recommended.arch}</h2><p>{recommended.filename}</p><p className="public-size">{formatBytes(recommended.size)}</p></div><a className="button button--primary button--lg" href={recommended.url}><DownloadSimple size={17} /> 下载安装包</a></article>}
        <div className="public-download-list">
          {release.downloads.map((item) => <article key={`${item.platform}/${item.arch}`}><div><h3>{platformNames[item.platform] ?? item.platform} · {archNames[item.arch] ?? item.arch}</h3><p>{item.filename}</p></div><div className="public-download-meta"><span>{formatBytes(item.size)}</span><a href={item.url}>下载 <ArrowRight size={14} /></a></div><code title={item.sha256}>SHA-256 {item.sha256}</code></article>)}
        </div>
        {release.downloads.length === 0 && <div className="public-release-status">当前渠道还没有可用的桌面安装包。</div>}
      </>}
      <div className="public-download-help"><FileText size={20} /><div><strong>安装后怎么继续？</strong><p>安装包下载需要登录。启动应用后，再完成本地集群和设备授权。</p></div><a href="/guide/install" onClick={(event) => { event.preventDefault(); navigate('/guide/install') }}>打开安装指南 <ArrowRight size={15} /></a></div>
    </section>
  )
}

function PublicModels({ onDownload }: { onDownload: () => void }) {
  const [models, setModels] = useState<PublicModel[]>([])
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)
  useEffect(() => {
    const controller = new AbortController()
    fetchPublicModels(controller.signal).then(setModels).catch((cause) => { if (!controller.signal.aborted) setError(cause instanceof Error ? cause.message : String(cause)) }).finally(() => { if (!controller.signal.aborted) setLoading(false) })
    return () => controller.abort()
  }, [])
  return <section className="public-section public-download-page"><div className="public-page-heading"><span className="public-kicker">模型服务</span><h1>安装后即可使用平台模型。</h1><p>登录 Syntropy 后，应用会读取当前可访问的模型目录，并自动配置默认模型。</p></div>{loading ? <div className="public-release-status">正在读取模型目录…</div> : error ? <div className="public-release-error" role="alert">{error}</div> : models.length === 0 ? <div className="public-model-empty"><div><img src="/syntropy-mark.png" alt="" /><div><h2>Syntropy 平台模型</h2><p>登录后按账号权限读取可用模型，并自动写入桌面应用的默认连接。</p></div></div><div><span>ChatGPT 账号</span><p>在应用内完成设备授权，直接使用现有 ChatGPT 订阅模型。</p></div><div><span>自有 Provider</span><p>接入 OpenAI 兼容接口、DeepSeek 或本机模型，凭据保留在本地。</p></div></div> : <div className="public-model-grid">{models.map((model) => <article key={model.id}><div><span className="public-model-provider">{model.provider}</span><h2>{model.label}</h2><code>{model.id}</code></div><div className="public-model-meta"><span>{model.context || '上下文由平台决定'}</span><span>{model.abilities.length ? model.abilities.join(' · ') : 'Responses'}</span></div></article>)}</div>}<div className="public-download-help"><Sparkle size={20} /><div><strong>还没有安装 Syntropy？</strong><p>先登录并下载应用，再从首次启动完成设备授权。</p></div><button type="button" className="public-text-link" onClick={onDownload}>前往下载 <ArrowRight size={15} /></button></div></section>
}

function InstallGuide({ navigate, signedIn, onDownload }: { navigate: (path: string) => void; signedIn: boolean; onDownload: () => void }) {
  const steps = [
    ['登录并选择安装包', '登录 Syntropy 账号后回到下载页，选择当前系统和处理器架构对应的安装包。'],
    ['安装并启动', 'Windows 运行安装程序，macOS 打开 DMG 并将 Syntropy 拖入 Applications。首次启动会准备本地工作区。'],
    ['授权设备', 'Syntropy 打开系统浏览器完成设备授权。完成后，应用会取得账号可用的模型与工作区。'],
    ['完成模型配置', '授权成功后，应用自动获取可用模型并配置默认连接。你可以在设置中查看或修改。'],
  ]
  return <section className="public-section public-guide"><div className="public-page-heading"><span className="public-kicker">安装指南</span><h1>从下载到第一个会话。</h1><p>下载安装包需要登录 Syntropy 账号。安装完成后，首次启动会继续完成设备授权。</p></div><div className="public-guide-layout"><ol>{steps.map(([title, description], index) => <li key={title}><span>{String(index + 1).padStart(2, '0')}</span><div><h2>{title}</h2><p>{description}</p></div></li>)}</ol><aside><h2>正在安装时遇到问题？</h2><p>先确认安装包来自下载页，校验值与页面一致。启动失败时重新打开应用；应用会保留日志和已完成步骤。</p><button className="button button--primary button--md" type="button" onClick={onDownload}>查看安装包 <ArrowRight size={16} /></button>{!signedIn && <button className="public-text-link" type="button" onClick={() => navigate('/login?return_to=%2Fdownload')}>已有账号，登录并下载</button>}</aside></div></section>
}

function detectClientPlatform() {
  const ua = navigator.userAgent.toLowerCase()
  const platform = navigator.platform.toLowerCase()
  const arch = platform.includes('arm') || /arm64|aarch64/.test(ua) ? 'arm64' : 'amd64'
  if (ua.includes('mac') || platform.includes('mac')) return { platform: 'darwin', arch }
  if (ua.includes('win') || platform.includes('win')) return { platform: 'windows', arch: 'amd64' }
  if (ua.includes('linux') || platform.includes('linux')) return { platform: 'linux', arch }
  return null
}
function formatBytes(bytes: number) { if (!Number.isFinite(bytes) || bytes <= 0) return '大小未知'; if (bytes >= 1024 ** 3) return `${(bytes / 1024 ** 3).toFixed(2)} GB`; return `${(bytes / 1024 ** 2).toFixed(1)} MB` }
function formatDate(raw: string) { const date = new Date(raw); return Number.isNaN(date.getTime()) ? raw : date.toLocaleDateString('zh-CN') }

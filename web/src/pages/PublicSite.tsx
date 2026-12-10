import {
  ArrowRight,
  Check,
  Desktop,
  DownloadSimple,
  GitBranch,
  HardDrives,
  LockKey,
  ShieldCheck,
  Sparkle,
  UsersThree,
  Code,
  Cpu,
  FileText,
  Browser,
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
  return (
    <div className="public-site">
      <header className="public-header">
        <a className="public-brand" href="/" onClick={(event) => { event.preventDefault(); navigate('/') }}>
          <Logo />
        </a>
        <nav aria-label="产品导航">
          <a href="/models" onClick={(event) => { event.preventDefault(); navigate('/models') }}>模型服务</a>
          <a href="/download" onClick={(event) => { event.preventDefault(); navigate('/download') }}>下载</a>
          <a href="/guide/install" onClick={(event) => { event.preventDefault(); navigate('/guide/install') }}>安装指南</a>
        </nav>
        <div className="public-actions">
          {signedIn ? (
            <button type="button" className="button button--primary button--md" onClick={() => navigate('/app/overview')}>进入控制台</button>
          ) : (
            <>
              <button type="button" className="public-login" onClick={() => navigate('/login')}>登录</button>
              <button type="button" className="button button--primary button--md" onClick={() => navigate('/download')}>下载 Syntropy</button>
            </>
          )}
        </div>
      </header>
      <main>
        {path === '/' && <PublicHome navigate={navigate} signedIn={signedIn} githubEnabled={githubEnabled} googleEnabled={googleEnabled} lanxinEnabled={lanxinEnabled} />}
        {path === '/download' && <PublicDownload navigate={navigate} />}
        {path === '/guide/install' && <InstallGuide navigate={navigate} signedIn={signedIn} />}
        {path === '/models' && <PublicModels navigate={navigate} />}
      </main>
      <footer className="public-footer">
        <span>Syntropy</span>
        <div><a href="/terms.html">服务条款</a><a href="/privacy.html">隐私政策</a><a href="/guide/install" onClick={(event) => { event.preventDefault(); navigate('/guide/install') }}>帮助</a></div>
      </footer>
    </div>
  )
}

function PublicHome({ navigate, signedIn, githubEnabled, googleEnabled, lanxinEnabled }: { navigate: (path: string) => void; signedIn: boolean; githubEnabled: boolean; googleEnabled: boolean; lanxinEnabled: boolean }) {
  const providers = [lanxinEnabled && '蓝信', githubEnabled && 'GitHub', googleEnabled && 'Google'].filter(Boolean)
  return (
    <>
      <section className="public-hero">
        <div className="public-hero-copy">
          <span className="public-kicker">Syntropy for desktop</span>
          <h1>你的 Agent 集群，<br /><span>从一个应用开始。</span></h1>
          <p>在本地或自己的服务器上运行 Codex Agent，把项目文件、终端、浏览器和模型放在同一个工作区里。</p>
          <div className="public-hero-actions">
            {signedIn ? (
              <button className="button button--primary button--lg" type="button" onClick={() => navigate('/app/overview')}>进入控制台 <ArrowRight size={17} /></button>
            ) : (
              <button className="button button--primary button--lg" type="button" onClick={() => navigate('/download')}><DownloadSimple size={18} weight="bold" /> 下载 Syntropy</button>
            )}
            <button className="public-text-link" type="button" onClick={() => navigate('/guide/install')}>查看安装方式 <ArrowRight size={15} /></button>
          </div>
          <p className="public-platform-note">Windows 10+ · macOS 12+ · 首次启动无需配置</p>
          <div className="public-trust-row">
            <span><ShieldCheck size={16} /> 工件签名校验</span>
            <span><LockKey size={16} /> 凭据留在本机</span>
            {providers.length > 0 && <span>{providers.join(' / ')} 一键登录</span>}
          </div>
        </div>
        <div className="public-product-frame" aria-label="Syntropy Agent 工作区界面预览">
          <div className="public-product-bar">
            <span className="public-window-dots"><i /><i /><i /></span>
            <span className="public-product-title">Syntropy</span>
            <span className="public-product-status"><i /> 集群在线</span>
          </div>
          <div className="public-product-body">
            <aside className="public-product-rail">
              <div className="public-product-rail-brand"><img src="/syntropy-mark.png" alt="" draggable={false} /><strong>Syntropy</strong></div>
              <button type="button">＋ 新会话</button>
              <span className="public-product-rail-label">工作区</span>
              <div className="public-product-rail-row is-active"><Code size={13} /> product-web</div>
              <div className="public-product-rail-row"><Code size={13} /> api-service</div>
              <span className="public-product-rail-label">节点</span>
              <div className="public-product-rail-row"><i className="is-online" /> 本机</div>
              <div className="public-product-rail-row"><i className="is-online" /> build-01</div>
            </aside>
            <div className="public-product-main">
              <div className="public-product-main-head">
                <div><strong>实现账户设置页</strong><span>product-web</span></div>
                <div className="public-product-model"><Sparkle size={13} /> Syntropy 模型平台 <span>⌄</span></div>
              </div>
              <div className="public-product-conversation">
                <div className="public-product-prompt"><span className="public-product-avatar">你</span><p>加一个账户设置页，并提供登录设备管理。最后补上端到端测试。</p></div>
                <div className="public-product-agent">
                  <span className="public-product-avatar public-product-avatar--agent"><Cpu size={13} /></span>
                  <div>
                    <strong>Syntropy Agent</strong>
                    <div className="public-product-task"><Check size={12} /> 读取项目结构与现有路由</div>
                    <div className="public-product-task"><Check size={12} /> 更新设置页与会话授权接口</div>
                    <div className="public-product-task is-current"><span /> 验证登录、设备撤销与窄屏布局</div>
                    <div className="public-product-code"><span>src/pages/SettingsPage.tsx</span><code>+ 已授权设备</code><code>+ 撤销当前设备</code></div>
                  </div>
                </div>
              </div>
              <div className="public-product-composer"><span>继续描述你想完成的事情…</span><div><button type="button">本机</button><button type="button" className="public-product-send"><ArrowRight size={13} /></button></div></div>
            </div>
          </div>
        </div>
      </section>
      <section className="public-proof-row">
        <span>本地工作区</span><i /><span>远程节点</span><i /><span>多 Agent 协作</span><i /><span>项目文件与终端</span><i /><span>统一模型入口</span>
      </section>
      <section className="public-feature-section">
        <div className="public-section-lead"><span className="public-kicker">Agent workspace</span><h2>一个工作区，覆盖完整的开发任务。</h2><p>从代码修改到运行验证，把需要协作的部分交给多个 Agent；需要你确认和修改的地方仍留在同一块工作区。</p></div>
        <div className="public-feature-grid">
          <article className="public-feature-card public-feature-card--wide"><span className="public-feature-icon"><UsersThree size={21} /></span><h3>多 Agent 团队协作</h3><p>把任务拆分给不同 Agent，保留上下文、运行状态与交付结果，并支持 fork 与 A2A 协作。</p><div className="public-feature-diagram"><span>主 Agent</span><i /><div><em>前端</em><em>后端</em><em>测试</em></div></div></article>
          <article className="public-feature-card"><span className="public-feature-icon"><HardDrives size={21} /></span><h3>本机与自有服务器</h3><p>在同一工作区管理本机集群、远程 Master 和 Worker，文件和凭据保留在你指定的环境中。</p></article>
          <article className="public-feature-card"><span className="public-feature-icon"><Browser size={21} /></span><h3>浏览器、终端与 Computer Use</h3><p>Agent 可以检查页面、操作终端和桌面应用，把执行结果与截图带回会话。</p></article>
          <article className="public-feature-card"><span className="public-feature-icon"><GitBranch size={21} /></span><h3>项目、插件与会话工作台</h3><p>在同一个窗口中管理项目文件、变更审阅、插件工作台、自动化与会话记录。</p></article>
        </div>
      </section>
      <section className="public-dark-section">
        <div className="public-dark-copy"><span className="public-kicker">Models & accounts</span><h2>模型连接，登录即用。</h2><p>使用 Syntropy 模型平台账号，应用会自动配置本机模型连接；也可以接入自己的 Provider、ChatGPT 账号或本机模型。</p><div className="public-dark-actions"><button type="button" onClick={() => navigate('/models')}>查看模型服务 <ArrowRight size={15} /></button><button type="button" onClick={() => navigate('/download')}>下载应用</button></div></div>
        <div className="public-model-card"><div><span className="public-model-card-mark"><Sparkle size={18} /></span><div><strong>Syntropy 模型平台</strong><span>已登录 · 自动刷新</span></div><em>推荐</em></div><div className="public-model-card-path"><span>模型</span><code>/v1/models</code></div><div className="public-model-card-path"><span>状态</span><strong><i /> 连接正常</strong></div><div className="public-model-card-path"><span>API Key</span><span>由应用管理</span></div></div>
      </section>
      <section className="public-workflow-section">
        <div className="public-section-lead"><span className="public-kicker">Get started</span><h2>三步，进入第一个会话。</h2></div>
        <div className="public-workflow-grid">
          <article><span>01</span><DownloadSimple size={19} /><h3>下载并安装</h3><p>选择当前系统的安装包。安装器会完成应用与本地运行时的准备。</p></article>
          <article><span>02</span><LockKey size={19} /><h3>登录一次</h3><p>在浏览器完成账号授权。安装和首次启动不要求登录。</p></article>
          <article><span>03</span><Desktop size={19} /><h3>开始工作</h3><p>模型、默认工作区和本地集群会自动就绪。</p></article>
        </div>
      </section>
      <section className="public-final-cta"><div><span className="public-kicker">Start building</span><h2>把下一项工作交给 Syntropy。</h2><p>下载桌面应用，在自己的设备上创建一个完整的 Agent 工作区。</p></div><button className="button button--primary button--lg" type="button" onClick={() => navigate('/download')}><DownloadSimple size={18} /> 下载 Syntropy</button></section>
    </>
  )
}

function PublicDownload({ navigate }: { navigate: (path: string) => void }) {
  const [release, setRelease] = useState<PublicRelease | null>(null)
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)
  useEffect(() => {
    const controller = new AbortController()
    fetchPublicRelease(controller.signal).then((result) => { setRelease(result); setError('') }).catch((cause) => { if (!controller.signal.aborted) setError(cause instanceof Error ? cause.message : String(cause)) }).finally(() => { if (!controller.signal.aborted) setLoading(false) })
    return () => controller.abort()
  }, [])
  const recommended = useMemo(() => {
    if (!release) return null
    const platform = detectClientPlatform()
    return release.downloads.find((item) => item.platform === platform?.platform && item.arch === platform.arch) ?? release.downloads.find((item) => item.platform === platform?.platform) ?? release.downloads[0] ?? null
  }, [release])
  return (
    <section className="public-section public-download-page">
      <div className="public-page-heading"><span className="public-kicker">下载 Syntropy</span><h1>选择适合你设备的安装包。</h1><p>下载页面无需登录。安装完成后，首次启动会引导你完成本地初始化和账号登录。</p></div>
      {loading && <div className="public-release-status">正在读取当前签名版本…</div>}
      {!loading && error && <div className="public-release-error" role="alert"><strong>暂时无法读取下载信息</strong><p>{error}</p><button type="button" className="public-text-link" onClick={() => window.location.reload()}>重新加载</button></div>}
      {release && <>
        <div className="public-release-meta"><span>正式版本 <strong>{release.product_version}</strong></span><span>发布渠道 {release.channel}</span><span>更新于 {formatDate(release.published_at)}</span></div>
        {recommended && <article className="public-recommended"><div><span className="public-kicker">推荐给当前设备</span><h2>{platformNames[recommended.platform] ?? recommended.platform} · {archNames[recommended.arch] ?? recommended.arch}</h2><p>{recommended.filename}</p><p className="public-size">{formatBytes(recommended.size)}</p></div><a className="button button--primary button--lg" href={recommended.url}><DownloadSimple size={17} /> 下载安装包</a></article>}
        <div className="public-download-list">
          {release.downloads.map((item) => <article key={`${item.platform}/${item.arch}`}><div><h3>{platformNames[item.platform] ?? item.platform} · {archNames[item.arch] ?? item.arch}</h3><p>{item.filename}</p></div><div className="public-download-meta"><span>{formatBytes(item.size)}</span><a href={item.url}>下载 <ArrowRight size={14} /></a></div><code title={item.sha256}>SHA-256 {item.sha256}</code></article>)}
        </div>
        {release.downloads.length === 0 && <div className="public-release-status">当前渠道还没有可用的桌面安装包。</div>}
      </>}
      <div className="public-download-help"><FileText size={20} /><div><strong>安装后怎么继续？</strong><p>本地集群、登录和模型配置都在应用里完成。</p></div><a href="/guide/install" onClick={(event) => { event.preventDefault(); navigate('/guide/install') }}>打开安装指南 <ArrowRight size={15} /></a></div>
    </section>
  )
}

function PublicModels({ navigate }: { navigate: (path: string) => void }) {
  const [models, setModels] = useState<PublicModel[]>([])
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)
  useEffect(() => {
    const controller = new AbortController()
    fetchPublicModels(controller.signal).then(setModels).catch((cause) => { if (!controller.signal.aborted) setError(cause instanceof Error ? cause.message : String(cause)) }).finally(() => { if (!controller.signal.aborted) setLoading(false) })
    return () => controller.abort()
  }, [])
  return <section className="public-section public-download-page"><div className="public-page-heading"><span className="public-kicker">模型服务</span><h1>安装后即可使用平台模型。</h1><p>登录 Syntropy 后，应用会读取当前可访问的模型目录，并自动配置默认模型。</p></div>{loading ? <div className="public-release-status">正在读取模型目录…</div> : error ? <div className="public-release-error" role="alert">{error}</div> : models.length === 0 ? <div className="public-model-empty"><div><img src="/syntropy-mark.png" alt="" /><div><h2>Syntropy 平台模型</h2><p>登录后按账号权限读取可用模型，并自动写入桌面应用的默认连接。</p></div></div><div><span>ChatGPT 账号</span><p>在应用内完成设备授权，直接使用现有 ChatGPT 订阅模型。</p></div><div><span>自有 Provider</span><p>接入 OpenAI 兼容接口、DeepSeek 或本机模型，凭据保留在本地。</p></div></div> : <div className="public-model-grid">{models.map((model) => <article key={model.id}><div><span className="public-model-provider">{model.provider}</span><h2>{model.label}</h2><code>{model.id}</code></div><div className="public-model-meta"><span>{model.context || '上下文由平台决定'}</span><span>{model.abilities.length ? model.abilities.join(' · ') : 'Responses'}</span></div></article>)}</div>}<div className="public-download-help"><Sparkle size={20} /><div><strong>还没有安装 Syntropy？</strong><p>先下载应用，再从首次启动完成登录。</p></div><button type="button" className="public-text-link" onClick={() => navigate('/download')}>前往下载 <ArrowRight size={15} /></button></div></section>
}

function InstallGuide({ navigate, signedIn }: { navigate: (path: string) => void; signedIn: boolean }) {
  const steps = [
    ['选择安装包', '在下载页选择当前系统的安装包。页面会显示版本、大小和 SHA-256 校验值。'],
    ['安装并启动', 'Windows 运行安装程序，macOS 打开 DMG 并将 Syntropy 拖入 Applications。首次启动会准备本地工作区。'],
    ['登录账号', 'Syntropy 打开系统浏览器完成账号授权。安装和首次启动本身不需要登录。'],
    ['完成模型配置', '授权成功后，应用自动获取可用模型并配置默认连接。你可以在设置中查看或修改。'],
  ]
  return <section className="public-section public-guide"><div className="public-page-heading"><span className="public-kicker">安装指南</span><h1>从下载到第一个会话。</h1><p>安装、启动和本地初始化不需要登录。只有账号授权和访问平台模型需要登录。</p></div><div className="public-guide-layout"><ol>{steps.map(([title, description], index) => <li key={title}><span>{String(index + 1).padStart(2, '0')}</span><div><h2>{title}</h2><p>{description}</p></div></li>)}</ol><aside><h2>正在安装时遇到问题？</h2><p>先确认安装包来自下载页，校验值与页面一致。启动失败时重新打开应用；应用会保留日志和已完成步骤。</p><button className="button button--primary button--md" type="button" onClick={() => navigate('/download')}>查看安装包 <ArrowRight size={16} /></button>{!signedIn && <button className="public-text-link" type="button" onClick={() => navigate('/login')}>已有账号，登录控制台</button>}</aside></div></section>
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

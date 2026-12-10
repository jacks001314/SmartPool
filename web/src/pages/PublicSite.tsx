import {
  ArrowRight,
  Check,
  DownloadSimple,
  FileText,
  LockKey,
  ShieldCheck,
  Sparkle,
} from '@phosphor-icons/react'
import { useEffect, useMemo, useState } from 'react'
import { Button, Logo } from '../components/ui'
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
        <span>Syntropy Model Gateway</span>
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
          <span className="public-kicker">Syntropy Desktop</span>
          <h1>安装一次。<br />你的模型，马上可用。</h1>
          <p>下载 Syntropy，启动时创建本地工作区，用已有的 {providers.length ? providers.join('、') : 'Syntropy'} 账号登录。模型连接、凭据和更新都由应用自动完成。</p>
          <div className="public-hero-actions">
            {signedIn ? (
              <Button variant="primary" size="lg" onClick={() => navigate('/app/overview')} iconRight={ArrowRight}>进入控制台</Button>
            ) : (
              <button className="button button--primary button--lg" type="button" onClick={() => navigate('/download')}><DownloadSimple size={18} weight="bold" /> 下载 Syntropy</button>
            )}
            <a className="public-text-link" href="/guide/install" onClick={(event) => { event.preventDefault(); navigate('/guide/install') }}>先看安装流程 <ArrowRight size={15} /></a>
          </div>
          <div className="public-trust-row">
            <span><ShieldCheck size={16} /> 安装包签名校验</span>
            <span><LockKey size={16} /> 密钥保存在系统安全存储</span>
          </div>
        </div>
        <div className="public-hero-visual" aria-label="Syntropy 首次启动流程">
          <div className="public-visual-top"><span className="public-window-dot" /><span className="public-window-dot" /><span className="public-window-dot" /><span>首次启动</span></div>
          <div className="public-visual-content">
            <span className="public-visual-icon"><Sparkle size={24} weight="duotone" /></span>
            <h2>让 Syntropy 准备就绪</h2>
            <p>本地工作区已在当前设备创建</p>
            <div className="public-step-list">
              <div><span className="public-step-state">1</span><div><strong>检查系统与网络</strong><small>Windows 10+ / macOS 12+</small></div><Check size={17} /></div>
              <div><span className="public-step-state">2</span><div><strong>准备本地组件</strong><small>已通过签名校验</small></div><Check size={17} /></div>
              <div data-active="true"><span className="public-step-state">3</span><div><strong>登录 Syntropy 账号</strong><small>在浏览器中完成授权</small></div><ArrowRight size={17} /></div>
              <div><span className="public-step-state">4</span><div><strong>配置模型</strong><small>登录后自动完成</small></div></div>
            </div>
            <button className="public-visual-cta" type="button" onClick={() => navigate('/download')}>从下载开始 <ArrowRight size={15} /></button>
          </div>
        </div>
      </section>
      <section className="public-feature-strip">
        <div><strong>从下载到可用</strong><span>一条安装路径，不需要手工拼配置。</span></div>
        <div><strong>模型由平台托管</strong><span>登录后获取当前可用模型与权限。</span></div>
        <div><strong>设备随时可撤销</strong><span>在账号设置里管理每台已授权设备。</span></div>
      </section>
      <section className="public-section public-how">
        <div className="public-section-heading"><span className="public-kicker">第一次使用</span><h2>不需要先理解网关。</h2><p>网站负责开始，应用负责把本地工作区和模型服务准备好。</p></div>
        <div className="public-how-grid">
          <article><span>01</span><h3>下载并安装</h3><p>选择当前系统，核对安装包校验值后运行安装程序。</p></article>
          <article><span>02</span><h3>启动并登录</h3><p>首次启动创建本地工作区，浏览器完成账号授权。</p></article>
          <article><span>03</span><h3>开始工作</h3><p>应用自动接入可用模型，直接打开一个新会话。</p></article>
        </div>
      </section>
      <section className="public-cta"><div><span className="public-kicker">准备好了吗</span><h2>从安装 Syntropy 开始。</h2><p>下载、登录和模型配置都可以在首次启动中完成。</p></div><button className="button button--primary button--lg" type="button" onClick={() => navigate('/download')}>查看下载选项 <ArrowRight size={17} /></button></section>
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
  return <section className="public-section public-download-page"><div className="public-page-heading"><span className="public-kicker">模型服务</span><h1>安装后即可使用平台模型。</h1><p>登录 Syntropy 后，应用会读取当前可访问的模型目录，并自动配置默认模型。</p></div>{loading ? <div className="public-release-status">正在读取模型目录…</div> : error ? <div className="public-release-error" role="alert">{error}</div> : models.length === 0 ? <div className="public-release-status">当前还没有公开模型。</div> : <div className="public-model-grid">{models.map((model) => <article key={model.id}><div><span className="public-model-provider">{model.provider}</span><h2>{model.label}</h2><code>{model.id}</code></div><div className="public-model-meta"><span>{model.context || '上下文由平台决定'}</span><span>{model.abilities.length ? model.abilities.join(' · ') : 'Responses'}</span></div></article>)}</div>}<div className="public-download-help"><Sparkle size={20} /><div><strong>还没有安装 Syntropy？</strong><p>先下载应用，再从首次启动完成登录。</p></div><button type="button" className="public-text-link" onClick={() => navigate('/download')}>前往下载 <ArrowRight size={15} /></button></div></section>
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

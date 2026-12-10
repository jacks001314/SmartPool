export interface PublicReleaseDownload {
  platform: string
  arch: string
  filename: string
  size: number
  sha256: string
  url: string
  alternate_urls?: string[]
}

export interface PublicRelease {
  product_version: string
  channel: string
  published_at: string
  downloads: PublicReleaseDownload[]
}

export interface PublicModel {
  id: string
  label: string
  provider: string
  context: string
  context_window: number
  abilities: string[]
}

export async function fetchPublicRelease(signal?: AbortSignal): Promise<PublicRelease> {
  const response = await fetch('/api/v1/public/release', { headers: { Accept: 'application/json' }, signal })
  const text = await response.text()
  let payload: unknown = null
  try { payload = text ? JSON.parse(text) : null } catch { payload = null }
  if (!response.ok) {
    const error = (payload as { error?: { message?: string } } | null)?.error
    throw new Error(error?.message ?? `无法读取安装包信息（HTTP ${response.status}）`)
  }
  const release = payload as PublicRelease
  if (!release || typeof release !== "object" || !Array.isArray(release.downloads)) {
    throw new Error("安装包信息格式无效")
  }
  return release
}

export async function fetchPublicModels(signal?: AbortSignal): Promise<PublicModel[]> {
  const response = await fetch('/api/v1/public/models', { headers: { Accept: 'application/json' }, signal })
  const text = await response.text()
  let payload: unknown = null
  try { payload = text ? JSON.parse(text) : null } catch { payload = null }
  if (!response.ok) {
    const error = (payload as { error?: { message?: string } } | null)?.error
    throw new Error(error?.message ?? `无法读取模型目录（HTTP ${response.status}）`)
  }
  const data = (payload as { data?: unknown } | null)?.data
  return Array.isArray(data) ? data as PublicModel[] : []
}

export function detectDownloadPlatform(): { platform: string; arch: string } | null {
  const ua = navigator.userAgent.toLowerCase()
  const platform = navigator.platform.toLowerCase()
  const arch = platform.includes('arm') || /arm64|aarch64/.test(ua) ? 'arm64' : 'amd64'
  if (ua.includes('mac') || platform.includes('mac')) return { platform: 'darwin', arch }
  if (ua.includes('win') || platform.includes('win')) return { platform: 'windows', arch: 'amd64' }
  if (ua.includes('linux') || platform.includes('linux')) return { platform: 'linux', arch }
  return null
}

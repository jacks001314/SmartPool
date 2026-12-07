import {
  ArrowClockwise,
  Clock,
  DownloadSimple,
  Funnel,
  ShieldCheck,
  WarningCircle,
} from '@phosphor-icons/react'
import { useCallback, useEffect, useState } from 'react'
import {
  api,
  type AdminUsageOverview,
  type BreakdownItem,
  type UsageSummary,
} from '../api'
import { ModelUsageChart, TrafficChart, UsageBars } from '../components/charts'
import {
  Button,
  Card,
  EmptyState,
  PageHeader,
  StatusDot,
} from '../components/ui'
import { providerLabels } from '../data'
import type { TrendPoint } from '../types'

const chartColors = ['#155EEF', '#36BFFA', '#12B76A', '#F79009', '#98A2B3', '#7A5AF8']

const emptySummary: UsageSummary = {
  requests: 0,
  successes: 0,
  errors: 0,
  input_tokens: 0,
  output_tokens: 0,
  cost: 0,
  avg_latency_ms: 0,
  p95_latency_ms: 0,
  active_keys: 0,
  active_connections: 0,
}

const emptyOverview: AdminUsageOverview = {
  from: '',
  to: '',
  summary: emptySummary,
  timeseries: [],
  models: [],
  providers: [],
  users: [],
}

type UsageRange = '24h' | '7d' | '30d' | '90d'

const rangeLabels: Record<UsageRange, string> = {
  '24h': '过去 24 小时',
  '7d': '过去 7 天',
  '30d': '过去 30 天',
  '90d': '过去 90 天',
}

export function AdminUsagePage({
  notify,
  navigate,
}: {
  notify: (title: string, description?: string, tone?: 'success' | 'danger' | 'info') => void
  navigate: (path: string) => void
}) {
  const [range, setRange] = useState<UsageRange>('30d')
  const [chartMetric, setChartMetric] = useState<'requests' | 'cost'>('requests')
  const [overview, setOverview] = useState<AdminUsageOverview>(emptyOverview)
  const [loading, setLoading] = useState(true)
  const [loadError, setLoadError] = useState('')

  const loadUsage = useCallback(async () => {
    setLoading(true)
    setLoadError('')
    try {
      setOverview(await api.adminUsage(range))
    } catch (err) {
      const message = err instanceof Error ? err.message : '请稍后重试。'
      setLoadError(message)
      notify('管理员用量加载失败', message, 'danger')
    } finally {
      setLoading(false)
    }
  }, [notify, range])

  useEffect(() => {
    void loadUsage()
  }, [loadUsage])

  const summary = overview.summary
  const successRate = summary.requests > 0
    ? `${((summary.successes / summary.requests) * 100).toFixed(1)}%`
    : '—'
  const totalTokens = summary.input_tokens + summary.output_tokens
  const modelItems = breakdownChartItems(overview.models, summary.requests)
  const providerItems = breakdownChartItems(overview.providers, summary.requests).map((item) => ({
    ...item,
    model: providerLabels[item.model as keyof typeof providerLabels] ?? overview.providers.find((provider) => provider.key === item.model)?.label ?? item.model,
  }))

  function exportUsers() {
    if (overview.users.length === 0) return
    downloadCsv(
      `syntropy-admin-user-usage-${range}.csv`,
      ['user', 'email', 'tenant', 'requests', 'errors', 'input_tokens', 'output_tokens', 'cost', 'last_request_at'],
      overview.users.map((user) => [
        user.user_display_name || user.user_email || user.user_id,
        user.user_email,
        user.tenant_name,
        user.requests,
        user.errors,
        user.input_tokens,
        user.output_tokens,
        (user.cost_micros / 1_000_000).toFixed(6),
        user.last_request_at ?? '',
      ]),
    )
    notify('用户用量已导出', `已导出 ${overview.users.length} 个用户的用量排行。`)
  }

  return (
    <div className="page-stack">
      <PageHeader
        title="用量总览"
        description="查看全平台请求、Token、费用、渠道分布与用户排行。"
        actions={
          <Button variant="secondary" onClick={() => navigate('/admin/audit')}>
            请求日志
          </Button>
        }
      />

      <Card className="filter-card">
        <div className="filter-row">
          <div className="segmented-control" aria-label="管理员用量时间范围">
            {(['24h', '7d', '30d', '90d'] as UsageRange[]).map((value) => (
              <button
                key={value}
                type="button"
                className={range === value ? 'is-active' : undefined}
                onClick={() => setRange(value)}
              >
                {value === '24h' ? '24 小时' : `${value.slice(0, -1)} 天`}
              </button>
            ))}
          </div>
          <Button variant="ghost" size="sm" icon={ArrowClockwise} loading={loading} onClick={() => void loadUsage()}>
            刷新
          </Button>
        </div>
        <div className="filter-meta">
          <span><Clock size={15} /> 汇总范围：{rangeLabels[range]}，按 UTC 自然日展示趋势</span>
          <StatusDot tone="info"><ShieldCheck size={14} /> 仅管理员可见</StatusDot>
        </div>
      </Card>

      {loadError && (
        <div className="inline-alert inline-alert--danger" role="alert">
          <WarningCircle size={18} />
          <div><strong>数据加载失败</strong><p>{loadError}</p></div>
        </div>
      )}

      <section className="usage-metrics" aria-label="全平台用量关键指标">
        <AdminUsageMetric label="请求" value={formatNumber(summary.requests)} detail={`${formatNumber(summary.errors)} 个失败请求`} />
        <AdminUsageMetric label="成功率" value={successRate} detail={`${formatNumber(summary.successes)} 个成功请求`} positive={summary.errors === 0} />
        <AdminUsageMetric label="Token" value={formatCompactNumber(totalTokens)} detail={`入 ${formatCompactNumber(summary.input_tokens)} · 出 ${formatCompactNumber(summary.output_tokens)}`} />
        <AdminUsageMetric label="估算费用" value={formatCost(summary.cost * 1_000_000)} detail="按平台模型价格累计" />
        <AdminUsageMetric label="平均延迟" value={`${formatNumber(summary.avg_latency_ms)}ms`} detail={`P95 ${formatNumber(summary.p95_latency_ms)}ms`} />
        <AdminUsageMetric label="活跃资源" value={formatNumber(summary.active_keys)} detail={`${formatNumber(summary.active_connections)} 个渠道产生流量`} />
      </section>

      <section className="usage-chart-grid">
        <Card className="chart-card">
          <div className="card-heading-row">
            <div><h2>调用趋势</h2><p>{rangeLabels[range]}</p></div>
            <div className="segmented-control" aria-label="管理员图表指标">
              <button type="button" className={chartMetric === 'requests' ? 'is-active' : undefined} onClick={() => setChartMetric('requests')}>请求数</button>
              <button type="button" className={chartMetric === 'cost' ? 'is-active' : undefined} onClick={() => setChartMetric('cost')}>费用</button>
            </div>
          </div>
          <div className="chart-summary">
            <strong>{chartMetric === 'requests' ? formatNumber(summary.requests) : formatCost(summary.cost * 1_000_000)}</strong>
            <span>{chartMetric === 'requests' ? '请求数' : '估算费用'}</span>
          </div>
          <TrafficChart data={overview.timeseries as TrendPoint[]} metric={chartMetric} ariaLabel="全平台调用趋势图" />
        </Card>
        <Card className="model-usage-card">
          <div className="card-heading-row">
            <div><h2>模型分布</h2><p>按请求数</p></div>
          </div>
          <ModelUsageChart items={modelItems} total={summary.requests} />
        </Card>
      </section>

      <Card className="model-usage-card">
        <div className="card-heading-row">
          <div><h2>Provider 分布</h2><p>全平台请求路由占比</p></div>
          <StatusDot tone="info">{overview.providers.length} 个 Provider</StatusDot>
        </div>
        {providerItems.length > 0 ? (
          <UsageBars items={providerItems} />
        ) : (
          <div className="chart-empty-state">当前时间范围暂无 Provider 请求</div>
        )}
      </Card>

      <Card className="table-card">
        <div className="table-toolbar">
          <div>
            <h2>用户用量排行</h2>
            <p>{rangeLabels[range]} · 按估算费用排序 · 最多展示 20 个用户</p>
          </div>
          <Button
            variant="secondary"
            size="sm"
            icon={DownloadSimple}
            disabled={overview.users.length === 0}
            onClick={exportUsers}
          >
            导出排行
          </Button>
        </div>
        {overview.users.length === 0 ? (
          <EmptyState
            icon={Funnel}
            title={loading ? '正在汇总用量' : '当前范围暂无用户用量'}
            description={loading ? '请稍候。' : '用户产生模型请求后会出现在这里。'}
          />
        ) : (
          <div className="table-wrap">
            <table className="data-table responsive-table admin-users-table">
              <thead>
                <tr>
                  <th>用户</th>
                  <th>租户</th>
                  <th>请求</th>
                  <th>Token</th>
                  <th>费用</th>
                  <th>最近请求</th>
                </tr>
              </thead>
              <tbody>
                {overview.users.map((user) => {
                  const name = user.user_display_name || user.user_email || user.user_id
                  const tokens = user.input_tokens + user.output_tokens
                  return (
                    <tr key={`${user.user_id}-${user.tenant_id}`}>
                      <td data-label="用户">
                        <div className="user-cell">
                          <span className="avatar avatar--small">{name.slice(0, 1).toUpperCase()}</span>
                          <div>
                            <strong>{name}</strong>
                            <span>{user.user_email || user.user_id}</span>
                          </div>
                        </div>
                      </td>
                      <td data-label="租户"><span className="mono">{user.tenant_name || user.tenant_id || '—'}</span></td>
                      <td data-label="请求">
                        <div className="stacked-cell">
                          <strong>{formatNumber(user.requests)}</strong>
                          <span className={user.errors > 0 ? 'text-danger' : undefined}>
                            {user.errors > 0 ? `${formatNumber(user.errors)} 个错误` : '无错误'}
                          </span>
                        </div>
                      </td>
                      <td data-label="Token">
                        <div className="stacked-cell">
                          <strong>{formatCompactNumber(tokens)}</strong>
                          <span>入 {formatCompactNumber(user.input_tokens)} · 出 {formatCompactNumber(user.output_tokens)}</span>
                        </div>
                      </td>
                      <td data-label="费用"><strong>{formatCost(user.cost_micros)}</strong></td>
                      <td data-label="最近请求">{formatDateTime(user.last_request_at)}</td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        )}
      </Card>
    </div>
  )
}

function AdminUsageMetric({
  label,
  value,
  detail,
  positive,
}: {
  label: string
  value: string
  detail: string
  positive?: boolean
}) {
  return (
    <Card className="usage-metric">
      <span>{label}</span>
      <strong>{value}</strong>
      <small className={positive ? 'metric-detail--positive' : undefined}>{detail}</small>
    </Card>
  )
}

function breakdownChartItems(items: BreakdownItem[], total: number) {
  return items.map((item, index) => ({
    model: item.key,
    requests: item.requests,
    share: total > 0 ? Math.round((item.requests / total) * 1000) / 10 : 0,
    color: chartColors[index % chartColors.length],
  }))
}

function formatNumber(value: number) {
  return Number.isFinite(value) ? value.toLocaleString('zh-CN') : '—'
}

function formatCompactNumber(value: number) {
  if (!Number.isFinite(value)) return '—'
  return new Intl.NumberFormat('zh-CN', { notation: 'compact', maximumFractionDigits: 1 }).format(value)
}

function formatCost(micros: number) {
  const dollars = micros / 1_000_000
  if (dollars === 0) return '$0.00'
  if (dollars < 0.01) return `$${dollars.toFixed(4)}`
  return `$${dollars.toLocaleString('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 4 })}`
}

function formatDateTime(value?: string) {
  if (!value) return '—'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return '—'
  return date.toLocaleString('zh-CN', {
    year: 'numeric', month: '2-digit', day: '2-digit',
    hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false,
  })
}

function downloadCsv(filename: string, header: string[], rows: Array<Array<string | number>>) {
  const content = [header, ...rows].map((row) => row.map(csvCell).join(',')).join('\r\n')
  const blob = new Blob(['\uFEFF', content], { type: 'text/csv;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const anchor = document.createElement('a')
  anchor.href = url
  anchor.download = filename
  document.body.appendChild(anchor)
  anchor.click()
  anchor.remove()
  window.setTimeout(() => URL.revokeObjectURL(url), 0)
}

function csvCell(value: string | number) {
  let text = String(value).replace(/\r?\n/g, ' ').trim()
  if (/^[=+\-@]/.test(text)) text = `'${text}`
  return `"${text.replace(/"/g, '""')}"`
}

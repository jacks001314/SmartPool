import {
  ArrowClockwise,
  Clock,
  DownloadSimple,
  Funnel,
  Hash,
  Key,
  ShieldCheck,
  WarningCircle,
} from '@phosphor-icons/react'
import { useCallback, useEffect, useState } from 'react'
import { api, type BreakdownItem, type TrendPoint, type UsageSummary } from '../api'
import { ModelUsageChart, TrafficChart } from '../components/charts'
import {
  Button,
  Card,
  CopyButton,
  EmptyState,
  Modal,
  PageHeader,
  Select,
  StatusDot,
} from '../components/ui'
import { providerLabel } from '../data'
import type { ModelOption, Provider, RequestRecord, RequestStatus as RequestStatusType } from '../types'
import { RequestStatus } from './OverviewPage'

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

const chartColors = ['#155EEF', '#36BFFA', '#12B76A', '#F79009', '#98A2B3', '#7A5AF8']

export function UsagePage({
  models,
  notify,
}: {
  models: ModelOption[]
  notify: (title: string, description?: string, tone?: 'success' | 'danger' | 'info') => void
}) {
  const [range, setRange] = useState<'24h' | '7d' | '30d'>('24h')
  const [provider, setProvider] = useState<'all' | Provider>('all')
  const [model, setModel] = useState('all')
  const [status, setStatus] = useState<'all' | RequestStatusType>('all')
  const [chartMetric, setChartMetric] = useState<'requests' | 'cost'>('requests')
  const [selectedRequest, setSelectedRequest] = useState<RequestRecord | null>(null)
  const [summary, setSummary] = useState<UsageSummary>(emptySummary)
  const [trend, setTrend] = useState<TrendPoint[]>([])
  const [breakdown, setBreakdown] = useState<BreakdownItem[]>([])
  const [requests, setRequests] = useState<RequestRecord[]>([])
  const [loading, setLoading] = useState(true)
  const [loadError, setLoadError] = useState('')

  const visibleRequests = status === 'all' || status === 'success'
    ? requests
    : requests.filter((request) => request.status === status)

  const providerModels = models.filter((item) => provider === 'all' || item.provider === provider)
  const providerOptions = Array.from(
    new Set([...models.map((item) => item.provider), ...requests.map((request) => request.provider)]),
  ).sort((left, right) => providerLabel(left).localeCompare(providerLabel(right), 'zh-CN'))

  const loadUsage = useCallback(async () => {
    setLoading(true)
    setLoadError('')
    try {
      const [summaryResult, trendResult, breakdownResult, requestResult] = await Promise.all([
        api.usageSummary(range),
        api.usageTimeseries(range),
        api.usageBreakdown(range),
        api.listRequests(range, 200, {
          provider: provider === 'all' ? undefined : provider,
          model: model === 'all' ? undefined : model,
          status: status === 'all' ? undefined : status === 'success' ? 'success' : 'error',
        }),
      ])
      setSummary(summaryResult)
      setTrend(trendResult.data)
      setBreakdown(breakdownResult.data)
      setRequests(requestResult.data)
    } catch (err) {
      const message = err instanceof Error ? err.message : '请稍后重试。'
      setLoadError(message)
      notify('用量数据加载失败', message, 'danger')
    } finally {
      setLoading(false)
    }
  }, [range, provider, model, status, notify])

  useEffect(() => {
    void loadUsage()
  }, [loadUsage])

  function changeProvider(nextProvider: typeof provider) {
    setProvider(nextProvider)
    if (nextProvider !== 'all' && model !== 'all') {
      const selected = models.find((item) => item.id === model)
      if (selected?.provider !== nextProvider) setModel('all')
    }
  }

  function exportCsv() {
    const header = 'time,request_id,model,provider,status,http_status,input_tokens,output_tokens,cost,latency_ms\n'
    const rows = visibleRequests
      .map((request) => [
        request.createdAt,
        request.id,
        request.model,
        request.provider,
        request.status,
        request.httpStatus,
        request.inputTokens,
        request.outputTokens,
        request.cost,
        request.latency,
      ].join(','))
      .join('\n')
    const blob = new Blob([header + rows], { type: 'text/csv;charset=utf-8' })
    const url = URL.createObjectURL(blob)
    const anchor = document.createElement('a')
    anchor.href = url
    anchor.download = 'syntropy-usage.csv'
    anchor.click()
    URL.revokeObjectURL(url)
    notify('请求记录已导出', `已导出 ${visibleRequests.length} 条脱敏记录。`)
  }

  const successRate = summary.requests > 0 ? `${((summary.successes / summary.requests) * 100).toFixed(1)}%` : '—'
  const modelItems = breakdown.map((item, index) => ({
    model: item.label || item.key,
    requests: item.requests,
    share: summary.requests > 0 ? Math.round((item.requests / summary.requests) * 1000) / 10 : 0,
    color: chartColors[index % chartColors.length],
  }))

  return (
    <div className="page-stack">
      <PageHeader
        title="用量与请求"
        actions={<Button variant="secondary" icon={DownloadSimple} disabled={visibleRequests.length === 0} onClick={exportCsv}>导出 CSV</Button>}
      />

      <Card className="filter-card">
        <div className="filter-row">
          <div className="segmented-control" aria-label="时间范围">
            <button type="button" className={range === '24h' ? 'is-active' : undefined} onClick={() => setRange('24h')}>24 小时</button>
            <button type="button" className={range === '7d' ? 'is-active' : undefined} onClick={() => setRange('7d')}>7 天</button>
            <button type="button" className={range === '30d' ? 'is-active' : undefined} onClick={() => setRange('30d')}>30 天</button>
          </div>
          <div className="filter-selects">
            <Select aria-label="Provider" value={provider} onChange={(event) => changeProvider(event.target.value as typeof provider)}>
              <option value="all">全部 Provider</option>
              {providerOptions.map((item) => <option key={item} value={item}>{providerLabel(item)}</option>)}
            </Select>
            <Select aria-label="模型" value={model} onChange={(event) => setModel(event.target.value)}>
              <option value="all">全部模型</option>
              {providerModels.map((item) => <option key={item.id} value={item.id}>{item.label}</option>)}
            </Select>
            <Select aria-label="请求状态" value={status} onChange={(event) => setStatus(event.target.value as typeof status)}>
              <option value="all">全部状态</option>
              <option value="success">成功</option>
              <option value="rate-limited">已限流</option>
              <option value="server-error">服务错误</option>
              <option value="unauthorized">未授权</option>
            </Select>
          </div>
        </div>
        <div className="filter-meta">
          <span><Clock size={15} /> 汇总范围：{range === '24h' ? '过去 24 小时' : range === '7d' ? '过去 7 天' : '过去 30 天'}，记录筛选即时生效</span>
          <Button variant="ghost" size="sm" icon={ArrowClockwise} loading={loading} onClick={() => void loadUsage()}>刷新</Button>
        </div>
      </Card>

      {loadError && <div className="inline-alert inline-alert--danger" role="alert"><WarningCircle size={18} /> <div><strong>数据加载失败</strong><p>{loadError}</p></div></div>}

      <section className="usage-metrics" aria-label="用量关键指标">
        <UsageMetric label="请求" value={summary.requests.toLocaleString('zh-CN')} detail={`${summary.successes.toLocaleString('zh-CN')} 个成功请求`} />
        <UsageMetric label="输入 Token" value={formatTokens(summary.input_tokens)} detail="来自 Provider 或网关估算" />
        <UsageMetric label="输出 Token" value={formatTokens(summary.output_tokens)} detail="流式响应按完成时用量记录" />
        <UsageMetric label="估算费用" value={`$${summary.cost.toFixed(3)}`} detail="按当前价格表计算" />
        <UsageMetric label="成功率" value={successRate} detail={`${summary.errors.toLocaleString('zh-CN')} 个失败请求`} positive={summary.errors === 0} />
        <UsageMetric label="延迟" value={`${summary.avg_latency_ms.toLocaleString('zh-CN')}ms`} detail={`P95 ${summary.p95_latency_ms.toLocaleString('zh-CN')}ms`} />
      </section>

      <section className="usage-chart-grid">
        <Card className="chart-card">
          <div className="card-heading-row">
            <div><h2>调用趋势</h2><p>{range === '24h' ? '过去 24 小时' : range === '7d' ? '过去 7 天' : '过去 30 天'}</p></div>
            <div className="segmented-control" aria-label="图表指标">
              <button type="button" className={chartMetric === 'requests' ? 'is-active' : undefined} onClick={() => setChartMetric('requests')}>请求数</button>
              <button type="button" className={chartMetric === 'cost' ? 'is-active' : undefined} onClick={() => setChartMetric('cost')}>费用</button>
            </div>
          </div>
          <div className="chart-summary">
            <strong>{chartMetric === 'requests' ? summary.requests.toLocaleString('zh-CN') : `$${summary.cost.toFixed(2)}`}</strong>
            <span>{chartMetric === 'requests' ? '请求数' : '估算费用'}</span>
          </div>
          <TrafficChart data={trend} metric={chartMetric} />
        </Card>
        <Card className="model-usage-card">
          <div className="card-heading-row">
            <div><h2>模型分布</h2><p>按请求数</p></div>
          </div>
          <ModelUsageChart items={modelItems} total={summary.requests} />
        </Card>
      </section>

      <Card className="table-card">
        <div className="card-heading-row table-card-heading">
          <div><h2>请求记录</h2><p>{visibleRequests.length} 条已加载记录 · 不包含请求正文</p></div>
          <StatusDot tone="info"><ShieldCheck size={14} /> 元数据保留 30 天</StatusDot>
        </div>
        {visibleRequests.length === 0 ? (
          <EmptyState
            icon={Funnel}
            title="没有匹配的请求"
            description={loading ? '正在读取请求记录…' : '暂无匹配请求。'}
            action={!loading && (provider !== 'all' || model !== 'all' || status !== 'all') ? <Button onClick={() => { setProvider('all'); setModel('all'); setStatus('all') }}>清除筛选</Button> : undefined}
          />
        ) : (
          <div className="table-wrap">
            <table className="data-table responsive-table usage-table">
              <thead>
                <tr><th>时间</th><th>请求 ID</th><th>模型</th><th>访问密钥</th><th>状态</th><th>Token</th><th>费用</th><th>延迟</th></tr>
              </thead>
              <tbody>
                {visibleRequests.map((request) => (
                  <tr
                    key={request.id}
                    className="interactive-row"
                    tabIndex={0}
                    onClick={() => setSelectedRequest(request)}
                    onKeyDown={(event) => {
                      if (event.key === 'Enter' || event.key === ' ') {
                        event.preventDefault()
                        setSelectedRequest(request)
                      }
                    }}
                  >
                    <td data-label="时间">{request.createdAt}</td>
                    <td data-label="请求 ID">
                      <button type="button" className="table-inline-button mono" onClick={(event) => { event.stopPropagation(); setSelectedRequest(request) }}>
                        {request.shortId}
                      </button>
                    </td>
                    <td data-label="模型"><div className="stacked-cell"><span className="mono">{request.model}</span><span>{providerLabel(request.provider)}</span></div></td>
                    <td data-label="访问密钥">{request.accessKey}</td>
                    <td data-label="状态"><RequestStatus request={request} /></td>
                    <td data-label="Token"><div className="stacked-cell"><span className="mono">{(request.inputTokens + request.outputTokens).toLocaleString('zh-CN')}</span><span>{request.inputTokens.toLocaleString('zh-CN')} / {request.outputTokens.toLocaleString('zh-CN')}</span></div></td>
                    <td data-label="费用" className="mono">${request.cost.toFixed(4)}</td>
                    <td data-label="延迟"><div className="stacked-cell"><span className="mono">{request.latency.toLocaleString('zh-CN')}ms</span><span>首字 {request.ttft ? `${request.ttft}ms` : '—'}</span></div></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
        <div className="table-pagination">
          <span>显示 {visibleRequests.length} 条，最多加载最近 200 条</span>
          <div><span className="page-number">1</span></div>
        </div>
      </Card>

      <RequestDetailDrawer request={selectedRequest} onClose={() => setSelectedRequest(null)} notify={notify} />
    </div>
  )
}

function UsageMetric({ label, value, detail, positive }: { label: string; value: string; detail: string; positive?: boolean }) {
  return (
    <Card className="usage-metric">
      <span>{label}</span>
      <strong>{value}</strong>
      <small className={positive ? 'metric-detail--positive' : undefined}>{detail}</small>
    </Card>
  )
}

function RequestDetailDrawer({
  request,
  onClose,
  notify,
}: {
  request: RequestRecord | null
  onClose: () => void
  notify: (title: string, description?: string, tone?: 'success' | 'danger' | 'info') => void
}) {
  return (
    <Modal
      open={Boolean(request)}
      onClose={onClose}
      title="请求详情"
      variant="drawer"
      width={560}
      footer={<Button onClick={onClose}>关闭</Button>}
    >
      {request && (
        <div className="detail-drawer-content">
          <div className="request-detail-header">
            <div><RequestStatus request={request} /><span className="mono">HTTP {request.httpStatus}</span></div>
            <CopyButton value={request.id} label="复制请求 ID" onCopied={notify} />
          </div>

          {request.status !== 'success' && (
            <div className="inline-alert inline-alert--danger">
              <WarningCircle size={18} weight="fill" aria-hidden="true" />
              <div><strong>{request.errorCode}</strong><p>{request.errorMessage}</p></div>
            </div>
          )}

          <section className="detail-section">
            <h3>请求</h3>
            <dl className="detail-list">
              <div><dt>请求 ID</dt><dd className="mono">{request.id}</dd></div>
              <div><dt>时间</dt><dd>{request.createdAt}</dd></div>
              <div><dt>模型</dt><dd><span className="mono">{request.model}</span> · {providerLabel(request.provider)}</dd></div>
              <div><dt>访问密钥</dt><dd><Key size={15} /> {request.accessKey}</dd></div>
            </dl>
          </section>

          <section className="detail-section">
            <h3>用量与计费</h3>
            <div className="detail-metric-grid">
              <div><span>输入 Token</span><strong>{request.inputTokens.toLocaleString('zh-CN')}</strong></div>
              <div><span>输出 Token</span><strong>{request.outputTokens.toLocaleString('zh-CN')}</strong></div>
              <div><span>估算费用</span><strong>${request.cost.toFixed(4)}</strong></div>
              <div><span>HTTP 状态</span><strong>{request.httpStatus}</strong></div>
            </div>
          </section>

          <section className="detail-section">
            <h3>延迟</h3>
            <div className="latency-bar">
              <div><span>首字延迟</span><strong>{request.ttft ? `${request.ttft}ms` : '—'}</strong></div>
              <div><span>总延迟</span><strong>{request.latency}ms</strong></div>
              <div><span>上游耗时</span><strong>{request.ttft ? `${Math.max(request.latency - request.ttft, 0)}ms` : '—'}</strong></div>
            </div>
          </section>

          <div className="inline-alert inline-alert--info">
            <Hash size={18} weight="duotone" aria-hidden="true" />
            <div><strong>请求正文不在此展示</strong><p>网关不保存 prompt 和 response。排查模型行为请在客户端保留调试日志。</p></div>
          </div>
        </div>
      )}
    </Modal>
  )
}

function formatTokens(value: number) {
  if (value >= 1_000_000) return `${(value / 1_000_000).toFixed(2)}M`
  if (value >= 1000) return `${(value / 1000).toFixed(1)}K`
  return value.toLocaleString('zh-CN')
}

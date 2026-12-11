import {
  ArrowRight,
  ArrowsClockwise,
  CaretRight,
  ChartLineUp,
  CheckCircle,
  Clock,
  Code,
  Coins,
  Key,
  Lightning,
  Plugs,
  ShieldCheck,
  Warning,
} from '@phosphor-icons/react'
import { useState } from 'react'
import { TrafficChart, MiniSparkline } from '../components/charts'
import {
  Button,
  Card,
  ConnectionStatusBadge,
  CopyButton,
  PageHeader,
  ProviderMark,
  StatusDot,
} from '../components/ui'
import { BASE_URL, providerLabel } from '../data'
import type { TrendPoint, UsageSummary } from '../api'
import type { AccessKey, ModelConnection, RequestRecord } from '../types'

export function OverviewPage({
  connections,
  accessKeys,
  externalAccessKeysEnabled,
  navigate,
  copied,
  summary,
  trend,
  requests,
  onRefresh,
}: {
  connections: ModelConnection[]
  accessKeys: AccessKey[]
  externalAccessKeysEnabled: boolean
  navigate: (path: string) => void
  copied: (message: string) => void
  summary?: UsageSummary | null
  trend?: TrendPoint[]
  requests?: RequestRecord[]
  onRefresh?: () => void
}) {
  const [chartMetric, setChartMetric] = useState<'requests' | 'cost'>('requests')
  const healthyConnections = connections.filter((connection) => connection.status === 'healthy').length
  const attentionCount = connections.filter((connection) => connection.status === 'action-needed').length
  const needsAttention = attentionCount > 0
  const sparkRequests = (trend ?? []).slice(-7).map((point) => point.requests)
  const sparkTokens = (trend ?? []).slice(-7).map((point) => (point.inputTokens ?? 0) + (point.outputTokens ?? 0))
  const sparkSuccess = (trend ?? []).slice(-7).map((point) => point.requests === 0 ? 100 : 100 - ((point.errors ?? 0) / point.requests) * 100)
  const sparkCost = (trend ?? []).slice(-7).map((point) => point.cost)

  if (connections.length === 0) {
    return (
      <div className="page-stack">
        <PageHeader
          title="概览"
          actions={<StatusDot tone="info">尚未接入模型</StatusDot>}
        />
        <Card className="first-run-card">
          <span className="first-run-icon"><Plugs size={27} weight="duotone" /></span>
          <div className="first-run-copy">
            <span>开始使用</span>
            <h2>{externalAccessKeysEnabled ? '先连接你的第一个模型' : '通过 Syntropy App 使用模型'}</h2>
            <p>{externalAccessKeysEnabled ? '添加 Provider 并创建访问密钥即可开始调用。' : '平台默认不签发可复制的外部密钥，请在 Syntropy App 中登录并连接当前账号。'}</p>
          </div>
          <Button variant="primary" onClick={() => navigate(externalAccessKeysEnabled ? '/app/onboarding' : '/app/models')} iconRight={ArrowRight}>
            {externalAccessKeysEnabled ? '开始接入' : '查看可用模型'}
          </Button>
          {externalAccessKeysEnabled && <div className="first-run-steps">
            <div><span>1</span><strong>连接 Provider</strong><small>加密保存自己的 Key</small></div>
            <CaretRight size={17} />
            <div><span>2</span><strong>选择模型</strong><small>设置默认模型</small></div>
            <CaretRight size={17} />
            <div><span>3</span><strong>签发访问密钥</strong><small>复制到你的 Agent</small></div>
          </div>}
        </Card>
      </div>
    )
  }

  const defaultModel = connections[0]?.enabledModels[0] ?? "openai/gpt-5.1"
  const syntropyConfig = `[model_providers.syntropy]\nname = "Syntropy Model Gateway"\nbase_url = "${BASE_URL}"\nenv_key = "SYNTROPY_API_KEY"\nwire_api = "responses"\n\nmodel = "${defaultModel}"\nmodel_provider = "syntropy"`

  return (
    <div className="page-stack">
      <PageHeader
        title="概览"
        actions={
          <>
            <StatusDot tone={needsAttention ? 'warning' : 'success'}>
              {needsAttention ? `${attentionCount} 个连接需处理` : '所有连接正常'}
            </StatusDot>
            <Button
              variant="secondary"
              icon={ArrowsClockwise}
              onClick={() => onRefresh?.()}
            >
              刷新
            </Button>
          </>
        }
      />

      <Card className="quickstart-card">
        <div className="quickstart-main">
          <span className="feature-icon"><Code size={22} weight="duotone" aria-hidden="true" /></span>
          <div className="quickstart-copy">
            <div className="quickstart-title-row">
              <h2>统一入口已就绪</h2>
              <span className="inline-check">
                <CheckCircle size={15} weight="fill" aria-hidden="true" /> {(summary?.requests ?? 0) > 0 ? "首个请求已完成" : "等待首个请求"}
              </span>
            </div>
            <p>{externalAccessKeysEnabled ? 'Syntropy Desktop、SDK 与其他 Agent 只需替换 Base URL 和访问密钥。' : '当前账号默认仅允许 Syntropy App 托管连接，外部访问密钥未开放。'}</p>
            {externalAccessKeysEnabled && <div className="endpoint-row">
              <div className="endpoint-value">
                <span className="mono">{BASE_URL}</span>
                <CopyButton value={BASE_URL} compact onCopied={copied} />
              </div>
              <CopyButton value={syntropyConfig} label="复制接入配置" onCopied={copied} />
            </div>}
          </div>
        </div>
        <div className="quickstart-side">
          {externalAccessKeysEnabled && <div>
            <span>连接</span>
            <strong>{healthyConnections}<small> / {connections.length} 正常</small></strong>
          </div>}
          <div>
            <span>访问密钥</span>
            <strong>{accessKeys.length}<small> 把</small></strong>
          </div>
        </div>
      </Card>

      <section className="metric-grid" aria-label="今日关键指标">
        <MetricCard
          label="近 30 天请求"
          value={(summary?.requests ?? 0).toLocaleString('zh-CN')}
          detail={`${summary?.errors ?? 0} 个失败请求`}
          positive={(summary?.errors ?? 0) === 0}
          icon={Lightning}
          sparkValues={sparkRequests}
        />
        <MetricCard
          label="输入 / 输出 Token"
          value={formatTokens((summary?.input_tokens ?? 0) + (summary?.output_tokens ?? 0))}
          detail={`输入 ${formatTokens(summary?.input_tokens ?? 0)} · 输出 ${formatTokens(summary?.output_tokens ?? 0)}`}
          icon={ChartLineUp}
          sparkValues={sparkTokens}
        />
        <MetricCard
          label="成功率"
          value={summary && summary.requests > 0 ? `${((summary.successes / summary.requests) * 100).toFixed(1)}%` : '—'}
          detail={`${summary?.errors ?? 0} 个失败请求`}
          positive={(summary?.errors ?? 0) === 0}
          icon={ShieldCheck}
          sparkValues={sparkSuccess}
        />
        <MetricCard
          label="平均延迟 / 估算费用"
          value={summary ? `${summary.avg_latency_ms}ms` : '—'}
          detail={summary ? `30 天 $${summary.cost.toFixed(2)} · P95 ${summary.p95_latency_ms}ms` : '尚无请求'}
          icon={Coins}
          sparkValues={sparkCost}
          tone="amber"
        />
      </section>

      <section className="dashboard-grid">
        <Card className="chart-card">
          <div className="card-heading-row">
            <div>
              <h2>近 30 天趋势</h2>
              <p>请求量与估算费用</p>
            </div>
            <div className="segmented-control" aria-label="选择图表指标">
              <button
                type="button"
                className={chartMetric === 'requests' ? 'is-active' : undefined}
                onClick={() => setChartMetric('requests')}
              >
                请求数
              </button>
              <button
                type="button"
                className={chartMetric === 'cost' ? 'is-active' : undefined}
                onClick={() => setChartMetric('cost')}
              >
                估算费用
              </button>
            </div>
          </div>
          <div className="chart-summary">
            <strong>{chartMetric === 'requests' ? (summary?.requests ?? 0).toLocaleString('zh-CN') : `$${(summary?.cost ?? 0).toFixed(2)}`}</strong>
            <span>{chartMetric === 'requests' ? '近 30 天请求' : '近 30 天估算费用'}</span>
          </div>
          <TrafficChart data={trend ?? []} metric={chartMetric} />
        </Card>

        <Card className="health-card">
          <div className="card-heading-row">
            <div>
              <h2>连接状态</h2>
              <p>最近 24 小时</p>
            </div>
            <Button variant="ghost" size="sm" iconRight={ArrowRight} onClick={() => navigate('/app/connections')}>
              管理
            </Button>
          </div>
          <div className="connection-summary-list">
            {connections.map((connection) => (
              <button
                type="button"
                className="connection-summary"
                key={connection.id}
                onClick={() => navigate('/app/connections')}
              >
                <ProviderMark provider={connection.provider} />
                <span className="connection-summary-copy">
                  <strong>{connection.name}</strong>
                  <span>{providerLabel(connection.provider)} · {connection.enabledModels.length} 个模型</span>
                </span>
                <span className="connection-summary-numbers">
                  <strong>{connection.requestCount24h}</strong>
                  <span>请求</span>
                </span>
                <ConnectionStatusBadge status={connection.status} />
                <CaretRight size={16} aria-hidden="true" />
              </button>
            ))}
          </div>
          {needsAttention && (
            <div className="attention-note">
              <Warning size={18} weight="fill" aria-hidden="true" />
              <div>
                <strong>{attentionCount} 个连接需要检查</strong>
                <p>请查看连接详情中的最近错误，并重新验证 Provider 凭据或上游状态。</p>
              </div>
            </div>
          )}
          <div className="health-footer">
            <span><Clock size={15} /> 平均延迟 {summary?.avg_latency_ms ?? 0}ms</span>
            <span><Plugs size={15} /> {new Set(connections.map((item) => item.provider)).size} 个 Provider</span>
          </div>
        </Card>
      </section>

      <Card className="recent-card">
        <div className="card-heading-row">
          <div>
            <h2>最近请求</h2>
            <p>仅记录元数据，不保存 prompt 与 response 正文。</p>
          </div>
          <Button
            variant="secondary"
            size="sm"
            iconRight={ArrowRight}
            onClick={() => navigate('/app/usage')}
          >
            查看全部
          </Button>
        </div>
        <div className="table-wrap">
          <table className="data-table responsive-table">
            <thead>
              <tr>
                <th>时间</th>
                <th>模型</th>
                <th>访问密钥</th>
                <th>状态</th>
                <th>Token</th>
                <th>首字 / 总延迟</th>
              </tr>
            </thead>
            <tbody>
              {(requests ?? []).slice(0, 5).map((request) => (
                <tr key={request.id} onClick={() => navigate('/app/usage')}>
                  <td data-label="时间">
                    <button type="button" className="table-inline-button" onClick={() => navigate('/app/usage')}>
                      {request.createdAt.replace('今天 ', '')}
                    </button>
                  </td>
                  <td data-label="模型">
                    <span className="model-cell">
                      <span className={`model-dot model-dot--${request.provider}`} />
                      <span className="mono">{request.model}</span>
                    </span>
                  </td>
                  <td data-label="访问密钥">{request.accessKey}</td>
                  <td data-label="状态"><RequestStatus request={request} /></td>
                  <td data-label="Token" className="mono">
                    {(request.inputTokens + request.outputTokens).toLocaleString('zh-CN')}
                  </td>
                  <td data-label="首字 / 总延迟" className="mono">
                    {request.ttft ? `${request.ttft} / ${request.latency}ms` : '—'}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </Card>
    </div>
  )
}

function formatTokens(value: number) {
  if (value >= 1_000_000) return `${(value / 1_000_000).toFixed(2)}M`
  if (value >= 1000) return `${(value / 1000).toFixed(1)}K`
  return value.toLocaleString('zh-CN')
}

function MetricCard({
  label,
  value,
  detail,
  icon: Icon,
  sparkValues,
  positive,
  tone = 'blue',
}: {
  label: string
  value: string
  detail: string
  icon: typeof Key
  sparkValues: number[]
  positive?: boolean
  tone?: 'blue' | 'green' | 'amber'
}) {
  return (
    <Card className="metric-card">
      <div className="metric-card-head">
        <span>{label}</span>
        <span className={`metric-icon metric-icon--${tone}`}><Icon size={17} weight="duotone" /></span>
      </div>
      <div className="metric-card-body">
        <strong>{value}</strong>
        <MiniSparkline values={sparkValues} tone={tone === 'blue' ? 'blue' : tone} />
      </div>
      <span className={positive ? 'metric-detail metric-detail--positive' : 'metric-detail'}>
        {detail}
      </span>
    </Card>
  )
}

export function RequestStatus({ request }: { request: RequestRecord }) {
  if (request.status === 'success') {
    return <span className="request-status request-status--success"><span />成功</span>
  }
  if (request.status === 'rate-limited') {
    return <span className="request-status request-status--warning"><span />已限流</span>
  }
  if (request.status === 'unauthorized') {
    return <span className="request-status request-status--danger"><span />未授权</span>
  }
  return <span className="request-status request-status--danger"><span />服务错误</span>
}

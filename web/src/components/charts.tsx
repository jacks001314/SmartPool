import type { TrendPoint } from '../types'

const CHART_WIDTH = 760
const CHART_HEIGHT = 248
const PADDING = { top: 18, right: 18, bottom: 34, left: 48 }

function niceMax(value: number) {
  if (value <= 10) return 10
  const magnitude = 10 ** Math.floor(Math.log10(value))
  return Math.ceil(value / magnitude) * magnitude
}

export function TrafficChart({
  data,
  metric,
  ariaLabel,
}: {
  data: TrendPoint[]
  metric: 'requests' | 'cost'
  ariaLabel?: string
}) {
  if (data.length === 0) {
    return <div className="chart-empty-state">暂无请求数据</div>
  }
  const values = data.map((point) => point[metric])
  const max = niceMax(Math.max(...values) * 1.15)
  const plotWidth = CHART_WIDTH - PADDING.left - PADDING.right
  const plotHeight = CHART_HEIGHT - PADDING.top - PADDING.bottom
  const points = values.map((value, index) => {
    const x = PADDING.left + (index / Math.max(values.length - 1, 1)) * plotWidth
    const y = PADDING.top + (1 - value / max) * plotHeight
    return { x, y, value, label: data[index].label }
  })
  const line = points.map((point) => `${point.x},${point.y}`).join(' ')
  const area = [
    `${PADDING.left},${PADDING.top + plotHeight}`,
    ...points.map((point) => `${point.x},${point.y}`),
    `${PADDING.left + plotWidth},${PADDING.top + plotHeight}`,
  ].join(' ')
  const ticks = [0, 0.25, 0.5, 0.75, 1]
  const formatTick = (value: number) =>
    metric === 'cost' ? `$${value.toFixed(2)}` : Math.round(value).toLocaleString('zh-CN')

  return (
    <div className="traffic-chart">
      <svg
        viewBox={`0 0 ${CHART_WIDTH} ${CHART_HEIGHT}`}
        role="img"
        aria-label={ariaLabel ?? (metric === 'cost' ? '估算费用趋势图' : '请求量趋势图')}
      >
        <defs>
          <linearGradient id={`chartFill-${metric}`} x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="var(--chart-primary)" stopOpacity="0.2" />
            <stop offset="100%" stopColor="var(--chart-primary)" stopOpacity="0" />
          </linearGradient>
        </defs>

        {ticks.map((tick) => {
          const y = PADDING.top + tick * plotHeight
          const value = max * (1 - tick)
          return (
            <g key={tick}>
              <line
                x1={PADDING.left}
                x2={CHART_WIDTH - PADDING.right}
                y1={y}
                y2={y}
                stroke="var(--chart-grid)"
                strokeDasharray={tick === 1 ? undefined : '3 5'}
              />
              <text
                x={PADDING.left - 10}
                y={y + 4}
                textAnchor="end"
                className="chart-axis-label"
              >
                {formatTick(value)}
              </text>
            </g>
          )
        })}

        <polygon points={area} fill={`url(#chartFill-${metric})`} />
        <polyline
          points={line}
          fill="none"
          stroke="var(--chart-primary)"
          strokeWidth="2.5"
          strokeLinecap="round"
          strokeLinejoin="round"
        />

        {points.map((point, index) => (
          <g key={point.label} className="chart-point">
            <circle
              cx={point.x}
              cy={point.y}
              r="7"
              fill="var(--surface)"
              stroke="var(--chart-primary)"
              strokeWidth="2"
            >
              <title>
                {point.label}：{formatTick(point.value)}
              </title>
            </circle>
            <circle cx={point.x} cy={point.y} r="2.5" fill="var(--chart-primary)" />
            <text
              x={point.x}
              y={CHART_HEIGHT - 8}
              textAnchor={index === 0 ? 'start' : index === points.length - 1 ? 'end' : 'middle'}
              className="chart-x-label"
            >
              {point.label}
            </text>
          </g>
        ))}
      </svg>
    </div>
  )
}

export function MiniSparkline({
  values,
  tone = 'blue',
}: {
  values: number[]
  tone?: 'blue' | 'green' | 'amber'
}) {
  const width = 84
  const height = 32
  if (values.length < 2) {
    return <svg className={`sparkline sparkline--${tone}`} viewBox={`0 0 ${width} ${height}`} aria-hidden="true"><line x1="0" y1={height / 2} x2={width} y2={height / 2} stroke="currentColor" strokeWidth="2" opacity="0.35" /></svg>
  }
  const max = Math.max(...values)
  const min = Math.min(...values)
  const span = Math.max(max - min, 1)
  const points = values
    .map((value, index) => {
      const x = (index / Math.max(values.length - 1, 1)) * width
      const y = 3 + (1 - (value - min) / span) * (height - 6)
      return `${x},${y}`
    })
    .join(' ')

  return (
    <svg
      className={`sparkline sparkline--${tone}`}
      viewBox={`0 0 ${width} ${height}`}
      aria-hidden="true"
    >
      <polyline points={points} fill="none" stroke="currentColor" strokeWidth="2" />
    </svg>
  )
}

export function UsageBars({
  items,
}: {
  items: Array<{ model: string; requests: number; share: number; color: string }>
}) {
  return (
    <div className="usage-bars">
      {items.map((item) => (
        <div className="usage-row" key={item.model}>
          <div className="usage-row-head">
            <span className="mono">{item.model}</span>
            <span>
              {item.requests.toLocaleString('zh-CN')} 次
              <small>{item.share}%</small>
            </span>
          </div>
          <div className="usage-track" aria-hidden="true">
            <span style={{ width: `${item.share}%`, background: item.color }} />
          </div>
        </div>
      ))}
    </div>
  )
}
export function ModelUsageChart({
  items,
  total = 1284,
}: {
  items: Array<{ model: string; requests: number; share: number; color: string }>
  total?: number
}) {
  if (items.length === 0) {
    return <div className="chart-empty-state">当前时间范围暂无模型请求</div>
  }
  let cursor = 0
  const stops = items.map((item) => {
    const start = cursor
    cursor += item.share
    return `${item.color} ${start}% ${cursor}%`
  })
  const background = `conic-gradient(${stops.join(', ')})`

  return (
    <div className="model-usage-chart">
      <div className="donut-chart" style={{ background }} aria-hidden="true">
        <div className="donut-hole">
          <strong>{total.toLocaleString('zh-CN')}</strong>
          <span>请求</span>
        </div>
      </div>
      <div className="donut-legend">
        {items.map((item) => (
          <div key={item.model}>
            <span className="legend-dot" style={{ background: item.color }} />
            <span className="mono">{item.model}</span>
            <strong>{item.share}%</strong>
          </div>
        ))}
      </div>
    </div>
  )
}






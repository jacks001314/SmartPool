import { ArrowClockwise, ArrowSquareOut, ChatCircleDots } from '@phosphor-icons/react'
import { useEffect, useMemo, useState } from 'react'
import {
  api,
  emptyAdminStats,
  type AdminStats,
  type FeedbackDeliveryStatus,
  type FeedbackItem,
  type FeedbackStatus,
  type SyntropyFeedbackEvent,
  type SyntropyFeedbackStats,
} from '../api'
import {
  Button,
  Card,
  EmptyState,
  Field,
  Modal,
  PageHeader,
  SearchInput,
  Select,
} from '../components/ui'

type Notify = (title: string, description?: string, tone?: 'success' | 'danger' | 'info') => void
type FeedbackView = 'runtime' | 'issues'
type SeverityFilter = 'all' | SyntropyFeedbackEvent['severity']

const emptySyntropyFeedbackStats: SyntropyFeedbackStats = {
  total: 0,
  last_24h: 0,
  errors_24h: 0,
  tests: 0,
}

const categoryLabels: Record<string, string> = {
  bug: '功能异常',
  feature: '功能建议',
  experience: '体验问题',
  other: '其他问题',
}

const statusLabels: Record<FeedbackStatus, string> = {
  open: '待处理',
  in_progress: '处理中',
  resolved: '已解决',
}

const deliveryLabels: Record<FeedbackDeliveryStatus, string> = {
  pending: '上报中',
  uploaded: '已上报',
  failed: '上报失败',
  legacy: '历史记录',
}

const severityLabels: Record<SyntropyFeedbackEvent['severity'], string> = {
  info: '信息',
  warning: '警告',
  error: '错误',
  fatal: '严重',
}

export function AdminFeedbackPage({ notify }: { notify: Notify }) {
  const [view, setView] = useState<FeedbackView>('runtime')
  const [eventItems, setEventItems] = useState<SyntropyFeedbackEvent[]>([])
  const [eventStats, setEventStats] = useState<SyntropyFeedbackStats>(emptySyntropyFeedbackStats)
  const [eventSearch, setEventSearch] = useState('')
  const [severityFilter, setSeverityFilter] = useState<SeverityFilter>('all')
  const [selectedEvent, setSelectedEvent] = useState<SyntropyFeedbackEvent | null>(null)

  const [items, setItems] = useState<FeedbackItem[]>([])
  const [stats, setStats] = useState<AdminStats>(emptyAdminStats)
  const [deliveryFilter, setDeliveryFilter] = useState<'all' | FeedbackDeliveryStatus>('all')
  const [search, setSearch] = useState('')
  const [loading, setLoading] = useState(true)
  const [selected, setSelected] = useState<FeedbackItem | null>(null)
  const [draftStatus, setDraftStatus] = useState<FeedbackStatus>('open')
  const [draftNote, setDraftNote] = useState('')
  const [saving, setSaving] = useState(false)
  const [retrying, setRetrying] = useState(false)

  async function load() {
    setLoading(true)
    const [eventsResult, issuesResult] = await Promise.allSettled([
      api.adminSyntropyFeedback(),
      api.adminFeedback(),
    ])
    if (eventsResult.status === 'fulfilled') {
      setEventItems(eventsResult.value.data)
      setEventStats(eventsResult.value.stats ?? emptySyntropyFeedbackStats)
    } else {
      notify('加载 Syntropy 运行时反馈失败', errorMessage(eventsResult.reason), 'danger')
    }
    if (issuesResult.status === 'fulfilled') {
      setItems(issuesResult.value.data)
      setStats(issuesResult.value.stats ?? emptyAdminStats)
    } else {
      notify('加载 Issue 投递记录失败', errorMessage(issuesResult.reason), 'danger')
    }
    setLoading(false)
  }

  useEffect(() => {
    void load()
  }, [])

  const filteredEvents = useMemo(() => {
    const query = eventSearch.trim().toLowerCase()
    return eventItems.filter((item) => {
      if (severityFilter !== 'all' && item.severity !== severityFilter) return false
      if (!query) return true
      return [
        item.report_id,
        item.event_id,
        item.source,
        item.kind,
        item.component,
        item.error_code,
        item.message,
        item.route,
        item.user_email,
        item.user_display_name,
        item.tenant_name,
        item.access_key_name,
        item.node_id,
        item.agent_id,
        item.task_id,
        item.thread_id,
        item.trace_id,
      ].filter(Boolean).join(' ').toLowerCase().includes(query)
    })
  }, [eventItems, eventSearch, severityFilter])

  const filteredIssues = useMemo(() => {
    const query = search.trim().toLowerCase()
    return items.filter((item) => {
      if (deliveryFilter !== 'all' && item.delivery_status !== deliveryFilter) return false
      if (!query) return true
      return `${item.user_email} ${item.user_display_name} ${item.tenant_name} ${item.message} ${
        item.external_issue_url ?? ''
      } ${categoryLabels[item.category] ?? item.category}`.toLowerCase().includes(query)
    })
  }, [deliveryFilter, items, search])

  function openItem(item: FeedbackItem) {
    setSelected(item)
    setDraftStatus(item.status)
    setDraftNote(item.admin_note ?? '')
  }

  async function saveStatus() {
    if (!selected) return
    setSaving(true)
    try {
      await api.adminUpdateFeedback(selected.id, draftStatus, draftNote.trim())
      await load()
      setSelected(null)
      notify('本地跟进状态已更新', statusLabels[draftStatus])
    } catch (err) {
      notify('更新跟进状态失败', errorMessage(err), 'danger')
    } finally {
      setSaving(false)
    }
  }

  async function retryDelivery() {
    if (!selected) return
    setRetrying(true)
    try {
      const result = await api.adminRetryFeedback(selected.id)
      await load()
      setSelected(result.feedback)
      notify('已重新上报到 Syntropy', result.issue_url)
    } catch (err) {
      notify('重新上报失败', errorMessage(err), 'danger')
    } finally {
      setRetrying(false)
    }
  }

  return (
    <div className="page-stack">
      <PageHeader
        title="Syntropy 反馈"
        description="查看 Syntropy 客户端上传的脱敏运行事件，以及控制台问题的 Issue 投递状态。"
        actions={
          <>
            <div className="segmented-control" aria-label="选择反馈类型">
              <button
                type="button"
                className={view === 'runtime' ? 'is-active' : undefined}
                aria-pressed={view === 'runtime'}
                onClick={() => setView('runtime')}
              >
                Syntropy 反馈
              </button>
              <button
                type="button"
                className={view === 'issues' ? 'is-active' : undefined}
                aria-pressed={view === 'issues'}
                onClick={() => setView('issues')}
              >
                Issue 投递
              </button>
            </div>
            <Button
              variant="secondary"
              icon={ArrowClockwise}
              loading={loading}
              onClick={() => void load()}
            >
              刷新
            </Button>
          </>
        }
      />

      {view === 'runtime' ? (
        <>
          <div className="summary-strip" aria-label="Syntropy 反馈统计">
            <div>
              <span>累计反馈</span>
              <strong>{eventStats.total.toLocaleString('zh-CN')}</strong>
            </div>
            <div>
              <span>近 24 小时</span>
              <strong className="text-info">{eventStats.last_24h.toLocaleString('zh-CN')}</strong>
            </div>
            <div>
              <span>错误 / 严重</span>
              <strong className={eventStats.errors_24h ? 'text-warning' : undefined}>
                {eventStats.errors_24h.toLocaleString('zh-CN')}
              </strong>
            </div>
            <div>
              <span>测试事件</span>
              <strong>{eventStats.tests.toLocaleString('zh-CN')}</strong>
            </div>
          </div>

          <Card className="table-card">
            <div className="table-toolbar">
              <SearchInput
                value={eventSearch}
                onChange={setEventSearch}
                placeholder="搜索事件、错误码、来源或用户"
                label="搜索 Syntropy 反馈"
              />
              <div className="toolbar-actions">
                <Select
                  aria-label="按严重级别筛选"
                  value={severityFilter}
                  onChange={(event) => setSeverityFilter(event.target.value as SeverityFilter)}
                >
                  <option value="all">全部严重级别</option>
                  <option value="info">信息</option>
                  <option value="warning">警告</option>
                  <option value="error">错误</option>
                  <option value="fatal">严重</option>
                </Select>
              </div>
            </div>

            {filteredEvents.length === 0 && !loading ? (
              <EmptyState
                icon={ChatCircleDots}
                title={eventItems.length ? '没有匹配的反馈' : '暂时没有 Syntropy 反馈'}
                description={
                  eventItems.length
                    ? '调整搜索或严重级别筛选后重试。'
                    : '在 Syntropy 设置的反馈上报中发送测试事件，网关收到后会显示在这里。'
                }
              />
            ) : (
              <div className="table-wrap">
                <table className="data-table responsive-table admin-feedback-table syntropy-feedback-table">
                  <thead>
                    <tr>
                      <th>事件</th>
                      <th>来源</th>
                      <th>上报用户</th>
                      <th>版本与环境</th>
                      <th>发生时间</th>
                      <th>次数</th>
                      <th>操作</th>
                    </tr>
                  </thead>
                  <tbody>
                    {filteredEvents.map((item) => (
                      <tr key={item.report_id}>
                        <td data-label="事件">
                          <button type="button" className="feedback-cell" onClick={() => setSelectedEvent(item)}>
                            <span className="feedback-cell-top">
                              <SeverityBadge severity={item.severity} />
                              <span className="mono">{item.kind}</span>
                              {item.kind === 'feedback.test' && <span className="tag">测试</span>}
                            </span>
                            <strong>{item.message || item.error_code || item.kind}</strong>
                            {item.error_code && item.message && (
                              <span className="feedback-page-cell mono">{item.error_code}</span>
                            )}
                          </button>
                        </td>
                        <td data-label="来源">
                          <div className="stacked-cell">
                            <span>{item.source}</span>
                            <span>{item.component || '未指定组件'}</span>
                          </div>
                        </td>
                        <td data-label="上报用户">
                          <div className="stacked-cell">
                            <span>{item.user_display_name || item.user_email}</span>
                            <span>{item.user_email} · {item.access_key_name || '未知密钥'}</span>
                          </div>
                        </td>
                        <td data-label="版本与环境">
                          <div className="stacked-cell">
                            <span className="mono">
                              {versionLabel(item.app_version, item.build_version)}
                            </span>
                            <span>{environmentLabel(item.platform, item.architecture)}</span>
                          </div>
                        </td>
                        <td data-label="发生时间">
                          <div className="stacked-cell">
                            <span>{formatDate(item.occurred_at)}</span>
                            <span>接收于 {formatDate(item.received_at)}</span>
                          </div>
                        </td>
                        <td data-label="次数">{item.occurrence_count.toLocaleString('zh-CN')} 次</td>
                        <td data-label="操作">
                          <Button size="sm" variant="ghost" onClick={() => setSelectedEvent(item)}>查看</Button>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </Card>
        </>
      ) : (
        <>
          <div className="summary-strip" aria-label="Syntropy 问题统计">
            <div>
              <span>已上报</span>
              <strong className="text-success">
                {items.filter((item) => item.delivery_status === 'uploaded').toLocaleString('zh-CN')}
              </strong>
            </div>
            <div>
              <span>上报中</span>
              <strong className="text-info">
                {items.filter((item) => item.delivery_status === 'pending').toLocaleString('zh-CN')}
              </strong>
            </div>
            <div>
              <span>上报失败</span>
              <strong className={items.some((item) => item.delivery_status === 'failed') ? 'text-warning' : undefined}>
                {items.filter((item) => item.delivery_status === 'failed').toLocaleString('zh-CN')}
              </strong>
            </div>
            <div>
              <span>累计记录</span>
              <strong>{stats.feedback_total.toLocaleString('zh-CN')}</strong>
            </div>
          </div>

          <Card className="table-card">
            <div className="table-toolbar">
              <SearchInput
                value={search}
                onChange={setSearch}
                placeholder="搜索问题、用户或 Issue 链接"
                label="搜索 Syntropy 问题"
              />
              <div className="toolbar-actions">
                <Select
                  aria-label="按上报状态筛选"
                  value={deliveryFilter}
                  onChange={(event) => setDeliveryFilter(event.target.value as typeof deliveryFilter)}
                >
                  <option value="all">全部上报状态</option>
                  <option value="uploaded">已上报</option>
                  <option value="pending">上报中</option>
                  <option value="failed">上报失败</option>
                  <option value="legacy">历史记录</option>
                </Select>
              </div>
            </div>

            {filteredIssues.length === 0 && !loading ? (
              <EmptyState
                icon={ChatCircleDots}
                title={items.length ? '没有匹配的问题' : '暂时没有 Syntropy 问题'}
                description={items.length ? '调整搜索或上报状态筛选后重试。' : '用户可以从右上角账户菜单自动上报 Syntropy 问题。'}
              />
            ) : (
              <div className="table-wrap">
                <table className="data-table responsive-table admin-feedback-table">
                  <thead>
                    <tr>
                      <th>问题</th>
                      <th>上报用户</th>
                      <th>Syntropy Issue</th>
                      <th>上报时间</th>
                      <th>上报状态</th>
                      <th>操作</th>
                    </tr>
                  </thead>
                  <tbody>
                    {filteredIssues.map((item) => (
                      <tr key={item.id}>
                        <td data-label="问题">
                          <button type="button" className="feedback-cell" onClick={() => openItem(item)}>
                            <span className="feedback-cell-top">
                              <span className={`feedback-category feedback-category--${item.category}`}>
                                {categoryLabels[item.category] ?? item.category}
                              </span>
                              <span className="mono">{shortFeedbackId(item.id)}</span>
                            </span>
                            <strong>{item.message}</strong>
                          </button>
                        </td>
                        <td data-label="上报用户">
                          <div className="stacked-cell">
                            <span>{item.user_display_name || item.user_email}</span>
                            <span>{item.user_email} · {item.tenant_name || '个人空间'}</span>
                          </div>
                        </td>
                        <td data-label="Syntropy Issue">
                          {item.external_issue_url ? (
                            <a
                              className="feedback-issue-link mono"
                              href={item.external_issue_url}
                              target="_blank"
                              rel="noreferrer"
                            >
                              #{item.external_issue_number}
                              <ArrowSquareOut size={13} />
                            </a>
                          ) : (
                            <span className="feedback-page-cell">{item.delivery_status === 'failed' ? '未创建' : '等待上报'}</span>
                          )}
                        </td>
                        <td data-label="上报时间">{formatDate(item.created_at)}</td>
                        <td data-label="上报状态"><DeliveryStatusBadge status={item.delivery_status} /></td>
                        <td data-label="操作">
                          <Button size="sm" variant="ghost" onClick={() => openItem(item)}>查看</Button>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </Card>
        </>
      )}

      <Modal
        open={Boolean(selectedEvent)}
        title={selectedEvent?.kind || 'Syntropy 反馈'}
        description={
          selectedEvent
            ? `${severityLabels[selectedEvent.severity]} · 接收于 ${formatDate(selectedEvent.received_at)}`
            : undefined
        }
        onClose={() => setSelectedEvent(null)}
        width={760}
        footer={<Button onClick={() => setSelectedEvent(null)}>关闭</Button>}
      >
        {selectedEvent && <SyntropyFeedbackDetail event={selectedEvent} />}
      </Modal>

      <Modal
        open={Boolean(selected)}
        title={selected ? categoryLabels[selected.category] ?? 'Syntropy 问题' : 'Syntropy 问题'}
        description={selected ? `上报于 ${formatDate(selected.created_at)} · ${selected.user_display_name || selected.user_email}` : undefined}
        onClose={() => setSelected(null)}
        dismissible={!saving && !retrying}
        width={680}
        footer={
          <>
            {selected?.delivery_status === 'failed' && (
              <Button variant="secondary" loading={retrying} onClick={() => void retryDelivery()}>
                重新上报
              </Button>
            )}
            <Button onClick={() => setSelected(null)} disabled={saving || retrying}>取消</Button>
            <Button variant="primary" loading={saving} onClick={() => void saveStatus()}>保存本地跟进</Button>
          </>
        }
      >
        {selected && (
          <div className="feedback-detail">
            <div className="feedback-detail-meta">
              <div><span>上报用户</span><strong>{selected.user_display_name || selected.user_email}</strong></div>
              <div><span>Syntropy Issue</span><strong>{selected.external_issue_number ? `#${selected.external_issue_number}` : '尚未创建'}</strong></div>
              <div><span>上报状态</span><DeliveryStatusBadge status={selected.delivery_status} /></div>
            </div>

            <section className="feedback-message-panel">
              <div className="feedback-message-head">
                <span>{categoryLabels[selected.category] ?? selected.category}</span>
                <code>{shortFeedbackId(selected.id)}</code>
              </div>
              <p>{selected.message}</p>
              {selected.page_url && (
                <div className="feedback-page-reference">
                  <span>来源页面</span>
                  <code>{selected.page_url}</code>
                </div>
              )}
              {selected.external_issue_url && (
                <div className="feedback-page-reference">
                  <span>Syntropy GitHub Issue</span>
                  <a href={selected.external_issue_url} target="_blank" rel="noreferrer">
                    {selected.external_issue_url}
                  </a>
                </div>
              )}
              {selected.delivery_error && (
                <div className="feedback-delivery-error">
                  <span>上报错误</span>
                  <code>{selected.delivery_error}</code>
                </div>
              )}
            </section>

            <div className="feedback-detail-form">
              <Field label="本地跟进状态" htmlFor="feedback-detail-status">
                <Select
                  id="feedback-detail-status"
                  value={draftStatus}
                  onChange={(event) => setDraftStatus(event.target.value as FeedbackStatus)}
                >
                  <option value="open">待处理</option>
                  <option value="in_progress">处理中</option>
                  <option value="resolved">已解决</option>
                </Select>
              </Field>
              <Field
                label="内部备注"
                htmlFor="feedback-admin-note"
                optional
                hint={`${draftNote.length} / 2000`}
              >
                <textarea
                  id="feedback-admin-note"
                  className="text-input feedback-textarea"
                  value={draftNote}
                  maxLength={2000}
                  rows={5}
                  placeholder="记录内部处理信息；Syntropy 团队会在 GitHub Issue 中跟进。"
                  onChange={(event) => setDraftNote(event.target.value)}
                />
              </Field>
            </div>
          </div>
        )}
      </Modal>
    </div>
  )
}

function SyntropyFeedbackDetail({ event }: { event: SyntropyFeedbackEvent }) {
  const identifiers = [
    ['Node', event.node_id],
    ['Agent', event.agent_id],
    ['Task', event.task_id],
    ['Thread', event.thread_id],
    ['Trace', event.trace_id],
    ['Window', event.window_id],
  ].filter((entry): entry is [string, string] => Boolean(entry[1]))
  const attributes = Object.entries(event.attributes ?? {}).sort(([left], [right]) => left.localeCompare(right))

  return (
    <div className="feedback-detail">
      <div className="feedback-detail-meta">
        <div><span>严重级别</span><SeverityBadge severity={event.severity} /></div>
        <div><span>来源</span><strong>{event.source} · {event.component || '未指定组件'}</strong></div>
        <div><span>聚合次数</span><strong>{event.occurrence_count.toLocaleString('zh-CN')} 次</strong></div>
      </div>

      <section className="feedback-message-panel">
        <div className="feedback-message-head">
          <span>{event.kind}</span>
          <code>{shortFeedbackId(event.report_id)}</code>
        </div>
        <p>{event.message || event.error_code || 'Syntropy 未提供事件摘要。'}</p>
        {event.error_code && event.message && (
          <div className="feedback-page-reference">
            <span>错误码</span>
            <code>{event.error_code}</code>
          </div>
        )}
        {event.route && (
          <div className="feedback-page-reference">
            <span>路由 / 操作</span>
            <code>{event.route}</code>
          </div>
        )}
        {event.stack && (
          <pre className="syntropy-feedback-stack"><code>{event.stack}</code></pre>
        )}
      </section>

      <section className="detail-section">
        <h3>上报信息</h3>
        <dl className="detail-list detail-list--roomy">
          <div><dt>上报用户</dt><dd>{event.user_display_name || event.user_email}</dd></div>
          <div><dt>账号</dt><dd>{event.user_email} · {event.tenant_name || '个人空间'}</dd></div>
          <div><dt>访问密钥</dt><dd>{event.access_key_name || event.access_key_id}</dd></div>
          <div><dt>发生时间</dt><dd>{formatDate(event.occurred_at)}</dd></div>
          <div><dt>接收时间</dt><dd>{formatDate(event.received_at)}</dd></div>
          <div><dt>方式</dt><dd>{event.kind === 'feedback.test' ? 'Syntropy 设置页测试' : 'Syntropy 运行时自动上报'}</dd></div>
        </dl>
      </section>

      <section className="detail-section">
        <h3>版本与环境</h3>
        <dl className="detail-list detail-list--roomy">
          <div><dt>客户端版本</dt><dd className="mono">{versionLabel(event.app_version, event.build_version)}</dd></div>
          <div><dt>客户端平台</dt><dd>{environmentLabel(event.platform, event.architecture)}</dd></div>
          <div><dt>Master</dt><dd className="mono">{event.master_id || '—'}</dd></div>
          <div><dt>Master 版本</dt><dd className="mono">{event.master_app_version || '—'}</dd></div>
          <div><dt>Master 平台</dt><dd>{environmentLabel(event.master_platform, event.master_architecture)}</dd></div>
        </dl>
      </section>

      {identifiers.length > 0 && (
        <section className="detail-section">
          <h3>关联标识</h3>
          <dl className="detail-list detail-list--roomy">
            {identifiers.map(([label, value]) => (
              <div key={label}><dt>{label}</dt><dd className="mono">{value}</dd></div>
            ))}
          </dl>
        </section>
      )}

      <section className="detail-section">
        <h3>事件信封</h3>
        <dl className="detail-list detail-list--roomy">
          <div><dt>Report ID</dt><dd className="mono">{event.report_id}</dd></div>
          <div><dt>Event ID</dt><dd className="mono">{event.event_id}</dd></div>
          <div><dt>Fingerprint</dt><dd className="mono">{event.fingerprint}</dd></div>
          <div><dt>Schema</dt><dd className="mono">v{event.schema_version}</dd></div>
        </dl>
      </section>

      {attributes.length > 0 && (
        <section className="detail-section">
          <h3>技术属性</h3>
          <div className="syntropy-feedback-attributes">
            {attributes.map(([key, value]) => (
              <div key={key}>
                <span>{key}</span>
                <code>{value}</code>
              </div>
            ))}
          </div>
        </section>
      )}
    </div>
  )
}

function SeverityBadge({ severity }: { severity: SyntropyFeedbackEvent['severity'] }) {
  return (
    <span className={`feedback-severity feedback-severity--${severity}`}>
      <span aria-hidden="true" />
      {severityLabels[severity] ?? severity}
    </span>
  )
}

function DeliveryStatusBadge({ status }: { status: FeedbackDeliveryStatus }) {
  return (
    <span className={`feedback-status feedback-delivery--${status}`}>
      <span aria-hidden="true" />
      {deliveryLabels[status] ?? status}
    </span>
  )
}

function shortFeedbackId(id: string) {
  return id.length > 14 ? `${id.slice(0, 7)}…${id.slice(-4)}` : id
}

function formatDate(value: string) {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value || '—'
  return date.toLocaleString('zh-CN', { hour12: false })
}

function versionLabel(appVersion?: string, buildVersion?: string) {
  if (appVersion && buildVersion && appVersion !== buildVersion) return `${appVersion} · ${buildVersion}`
  return appVersion || buildVersion || '—'
}

function environmentLabel(platform?: string, architecture?: string) {
  return [platform, architecture].filter(Boolean).join(' / ') || '—'
}

function errorMessage(error: unknown) {
  return error instanceof Error ? error.message : '请稍后重试。'
}

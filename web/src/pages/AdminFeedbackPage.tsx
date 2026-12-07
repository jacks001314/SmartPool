import { ArrowClockwise, ArrowSquareOut, ChatCircleDots } from '@phosphor-icons/react'
import { useEffect, useMemo, useState } from 'react'
import {
  api,
  emptyAdminStats,
  type AdminStats,
  type FeedbackDeliveryStatus,
  type FeedbackItem,
  type FeedbackStatus,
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

export function AdminFeedbackPage({ notify }: { notify: Notify }) {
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
    try {
      const result = await api.adminFeedback()
      setItems(result.data)
      setStats(result.stats ?? emptyAdminStats)
    } catch (err) {
      notify('加载 Syntropy 问题失败', err instanceof Error ? err.message : '请稍后重试。', 'danger')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    void load()
  }, [])

  const filtered = useMemo(() => {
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
      notify('更新跟进状态失败', err instanceof Error ? err.message : '请稍后重试。', 'danger')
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
      notify('重新上报失败', err instanceof Error ? err.message : '请稍后重试。', 'danger')
    } finally {
      setRetrying(false)
    }
  }

  return (
    <div className="page-stack">
      <PageHeader
        title="Syntropy 问题"
        description="查看由控制台自动投递到 Syntropy GitHub Issues 的问题和投递状态。"
        actions={
          <Button
            variant="secondary"
            icon={ArrowClockwise}
            loading={loading}
            onClick={() => void load()}
          >
            刷新
          </Button>
        }
      />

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

        {filtered.length === 0 && !loading ? (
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
                {filtered.map((item) => (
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

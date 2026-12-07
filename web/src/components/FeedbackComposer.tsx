import { ChatCircleDots, PaperPlaneTilt } from '@phosphor-icons/react'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { api } from '../api'
import type { FeedbackCategory } from '../api'
import { Button, Field, Modal, Select } from './ui'

type Notify = (title: string, description?: string, tone?: 'success' | 'danger' | 'info') => void

const categoryOptions: Array<{ value: FeedbackCategory; label: string }> = [
  { value: 'bug', label: '功能异常' },
  { value: 'experience', label: '体验问题' },
  { value: 'feature', label: '功能建议' },
  { value: 'other', label: '其他问题' },
]

export function FeedbackComposer({
  open,
  onClose,
  notify,
}: {
  open: boolean
  onClose: () => void
  notify: Notify
}) {
  const [category, setCategory] = useState<FeedbackCategory>('bug')
  const [message, setMessage] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const formRef = useRef<HTMLFormElement>(null)

  useEffect(() => {
    if (open) setError('')
  }, [open])

  async function submit(event: FormEvent) {
    event.preventDefault()
    const content = message.trim()
    if (content.length < 10) {
      setError('请至少填写 10 个字符，便于 Syntropy 团队定位问题。')
      return
    }
    if (content.length > 4000) {
      setError('问题描述不能超过 4000 个字符。')
      return
    }
    setBusy(true)
    setError('')
    try {
      await api.submitFeedback({
        category,
        message: content,
        page_url: `${window.location.pathname}${window.location.search}`,
      })
      setMessage('')
      setCategory('bug')
      notify('已上报到 Syntropy', '问题已自动创建为 Syntropy GitHub Issue，团队会在那里跟进。')
      onClose()
    } catch {
      setError('问题尚未上报成功，请稍后重试。')
    } finally {
      setBusy(false)
    }
  }

  return (
    <Modal
      open={open}
      title="上报 Syntropy 问题"
      description="描述 Syntropy 桌面端、Agent 或模型连接中遇到的问题。提交后会直接发送到 Syntropy 团队的 GitHub Issue。"
      onClose={onClose}
      dismissible={!busy}
      footer={
        <>
          <Button onClick={onClose} disabled={busy}>取消</Button>
          <Button variant="primary" icon={PaperPlaneTilt} loading={busy} onClick={() => formRef.current?.requestSubmit()}>
            上报
          </Button>
        </>
      }
    >
      <form ref={formRef} id="feedback-form" className="modal-form" onSubmit={submit}>
        <Field label="问题类型" htmlFor="feedback-category">
          <Select id="feedback-category" value={category} onChange={(event) => setCategory(event.target.value as FeedbackCategory)}>
            {categoryOptions.map((option) => <option value={option.value} key={option.value}>{option.label}</option>)}
          </Select>
        </Field>
        <Field label="问题描述" htmlFor="feedback-message" error={error} hint={`${message.length} / 4000`}>
          <textarea
            id="feedback-message"
            className="text-input feedback-textarea"
            value={message}
            maxLength={4000}
            rows={7}
            placeholder="例如：在 Syntropy 中打开新会话后，模型列表一直显示加载中。请说明操作步骤、预期结果和实际结果。"
            onChange={(event) => { setMessage(event.target.value); setError('') }}
          />
        </Field>
        <div className="feedback-context">
          <ChatCircleDots size={17} weight="duotone" />
          <span>系统会自动附带当前控制台页面地址和报告编号，不会附带登录邮箱或模型密钥。</span>
        </div>
      </form>
    </Modal>
  )
}

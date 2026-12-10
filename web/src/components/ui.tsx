import {
  Check,
  CheckCircle,
  Copy,
  Info,
  SpinnerGap,
  Warning,
  X,
  XCircle,
} from '@phosphor-icons/react'
import type { IconProps } from '@phosphor-icons/react'
import {
  forwardRef,
  useEffect,
  useId,
  useRef,
  useState,
  type ButtonHTMLAttributes,
  type ComponentType,
  type HTMLAttributes,
  type InputHTMLAttributes,
  type ReactNode,
  type SelectHTMLAttributes,
} from 'react'
import type {
  AccessKeyStatus,
  ConnectionStatus,
  Provider,
  ToastMessage,
} from '../types'
import { providerLabel } from '../data'

export const cx = (...classes: Array<string | false | null | undefined>) =>
  classes.filter(Boolean).join(' ')

type IconComponent = ComponentType<IconProps>

export function Logo({ compact = false }: { compact?: boolean }) {
  return (
    <div className={cx('brand-lockup', compact && 'brand-lockup--compact')}>
      <span className="brand-mark" aria-hidden="true">
        <svg viewBox="0 0 32 32" fill="none">
          <path
            d="M8.75 9.75c0-.966.784-1.75 1.75-1.75h10.75a1.75 1.75 0 1 1 0 3.5h-7a1 1 0 0 0-1 1v.5a1 1 0 0 0 1 1h4a3.5 3.5 0 0 1 0 7h-8a1.75 1.75 0 1 1 0-3.5h7a1 1 0 0 0 1-1v-.5a1 1 0 0 0-1-1h-4a3.5 3.5 0 0 1-3.5-3.5v-.5a3.5 3.5 0 0 1 3.5-3.5h.25a1.75 1.75 0 0 1 1.75 1.75Z"
            fill="currentColor"
          />
        </svg>
      </span>
      {!compact && (
        <span className="brand-copy">
          <strong>Syntropy</strong>
          <span>Agent Workspace</span>
        </span>
      )}
    </div>
  )
}

export function ProviderMark({
  provider,
  size = 'md',
}: {
  provider: Provider
  size?: 'sm' | 'md' | 'lg'
}) {
  const visualProvider = provider === 'openai' || provider === 'deepseek' ? provider : 'custom'
  return (
    <span
      className={cx('provider-mark', `provider-mark--${visualProvider}`, `provider-mark--${size}`)}
      aria-hidden="true"
    >
      {providerLabel(provider).charAt(0).toUpperCase() || 'C'}
    </span>
  )
}

export const Button = forwardRef<
  HTMLButtonElement,
  ButtonHTMLAttributes<HTMLButtonElement> & {
    variant?: 'primary' | 'secondary' | 'ghost' | 'danger' | 'danger-soft'
    size?: 'sm' | 'md' | 'lg'
    icon?: IconComponent
    iconRight?: IconComponent
    loading?: boolean
  }
>(function Button(
  {
    className,
    variant = 'secondary',
    size = 'md',
    icon: Icon,
    iconRight: IconRight,
    loading,
    children,
    disabled,
    type = 'button',
    ...props
  },
  ref,
) {
  return (
    <button
      ref={ref}
      type={type}
      className={cx('button', `button--${variant}`, `button--${size}`, className)}
      disabled={disabled || loading}
      {...props}
    >
      {loading ? (
        <SpinnerGap className="spin" size={17} weight="bold" aria-hidden="true" />
      ) : (
        Icon && <Icon size={17} weight="bold" aria-hidden="true" />
      )}
      {children && <span>{children}</span>}
      {IconRight && <IconRight size={16} weight="bold" aria-hidden="true" />}
    </button>
  )
})

export const IconButton = forwardRef<
  HTMLButtonElement,
  ButtonHTMLAttributes<HTMLButtonElement> & {
    label: string
    icon: IconComponent
    size?: 'sm' | 'md'
    active?: boolean
  }
>(function IconButton(
  { className, label, icon: Icon, size = 'md', active, type = 'button', ...props },
  ref,
) {
  return (
    <button
      ref={ref}
      type={type}
      className={cx('icon-button', `icon-button--${size}`, active && 'is-active', className)}
      aria-label={label}
      title={label}
      {...props}
    >
      <Icon size={size === 'sm' ? 16 : 19} weight="regular" aria-hidden="true" />
    </button>
  )
})

const connectionStatusMap: Record<
  ConnectionStatus,
  { label: string; tone: string; icon: IconComponent }
> = {
  healthy: { label: '正常', tone: 'success', icon: CheckCircle },
  validating: { label: '验证中', tone: 'info', icon: SpinnerGap },
  'action-needed': { label: '需处理', tone: 'warning', icon: Warning },
  disabled: { label: '已停用', tone: 'neutral', icon: XCircle },
}

const accessKeyStatusMap: Record<
  AccessKeyStatus,
  { label: string; tone: string; icon: IconComponent }
> = {
  active: { label: '可用', tone: 'success', icon: CheckCircle },
  expiring: { label: '即将到期', tone: 'warning', icon: Warning },
  expired: { label: '已过期', tone: 'neutral', icon: XCircle },
  revoked: { label: '已撤销', tone: 'danger', icon: XCircle },
}

export function ConnectionStatusBadge({ status }: { status: ConnectionStatus }) {
  const meta = connectionStatusMap[status]
  const Icon = meta.icon
  return (
    <span className={cx('status-badge', `status-badge--${meta.tone}`)}>
      <Icon
        size={13}
        weight="bold"
        className={status === 'validating' ? 'spin' : undefined}
        aria-hidden="true"
      />
      {meta.label}
    </span>
  )
}

export function AccessKeyStatusBadge({ status }: { status: AccessKeyStatus }) {
  const meta = accessKeyStatusMap[status]
  const Icon = meta.icon
  return (
    <span className={cx('status-badge', `status-badge--${meta.tone}`)}>
      <Icon size={13} weight="bold" aria-hidden="true" />
      {meta.label}
    </span>
  )
}

export function StatusDot({
  tone,
  children,
}: {
  tone: 'success' | 'warning' | 'danger' | 'info' | 'neutral'
  children: ReactNode
}) {
  return (
    <span className={cx('status-dot', `status-dot--${tone}`)}>
      <span aria-hidden="true" />
      {children}
    </span>
  )
}

export function Card({
  className,
  children,
  ...props
}: HTMLAttributes<HTMLDivElement>) {
  return (
    <div className={cx('card', className)} {...props}>
      {children}
    </div>
  )
}

export function PageHeader({
  title,
  description,
  eyebrow,
  actions,
}: {
  title: string
  description?: string
  eyebrow?: string
  actions?: ReactNode
}) {
  return (
    <header className="page-header">
      <div>
        {eyebrow && <div className="page-eyebrow">{eyebrow}</div>}
        <h1>{title}</h1>
        {description && <p>{description}</p>}
      </div>
      {actions && <div className="page-actions">{actions}</div>}
    </header>
  )
}

export function Field({
  label,
  htmlFor,
  hint,
  error,
  optional,
  children,
}: {
  label: string
  htmlFor?: string
  hint?: string
  error?: string
  optional?: boolean
  children: ReactNode
}) {
  return (
    <div className={cx('field', error && 'field--error')}>
      <div className="field-label-row">
        <label htmlFor={htmlFor}>{label}</label>
        {optional && <span>可选</span>}
      </div>
      {children}
      {error ? (
        <p className="field-error" role="alert" id={htmlFor ? `${htmlFor}-error` : undefined}>
          <Warning size={14} weight="fill" aria-hidden="true" />
          {error}
        </p>
      ) : (
        hint && <p className="field-hint">{hint}</p>
      )}
    </div>
  )
}

export const TextInput = forwardRef<HTMLInputElement, InputHTMLAttributes<HTMLInputElement>>(
  function TextInput({ className, ...props }, ref) {
    return <input ref={ref} className={cx('text-input', className)} {...props} />
  },
)

export function Select({
  className,
  children,
  ...props
}: SelectHTMLAttributes<HTMLSelectElement>) {
  return (
    <select className={cx('select-input', className)} {...props}>
      {children}
    </select>
  )
}

export function SearchInput({
  value,
  onChange,
  placeholder = '搜索',
  label = '搜索',
}: {
  value: string
  onChange: (value: string) => void
  placeholder?: string
  label?: string
}) {
  const id = useId()
  return (
    <div className="search-input">
      <svg viewBox="0 0 20 20" fill="none" aria-hidden="true">
        <circle cx="9" cy="9" r="5.75" stroke="currentColor" strokeWidth="1.6" />
        <path d="m13.2 13.2 3.3 3.3" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" />
      </svg>
      <label className="sr-only" htmlFor={id}>
        {label}
      </label>
      <input
        id={id}
        type="search"
        autoComplete="off"
        value={value}
        onChange={(event) => onChange(event.target.value)}
        placeholder={placeholder}
      />
    </div>
  )
}

export function Switch({
  checked,
  onChange,
  label,
  disabled,
}: {
  checked: boolean
  onChange: (checked: boolean) => void
  label: string
  disabled?: boolean
}) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      className={cx('switch', checked && 'is-checked')}
      onClick={() => onChange(!checked)}
      disabled={disabled}
    >
      <span />
    </button>
  )
}

export function Modal({
  open,
  title,
  description,
  onClose,
  children,
  footer,
  width = 560,
  variant = 'modal',
  dismissible = true,
}: {
  open: boolean
  title: string
  description?: string
  onClose: () => void
  children: ReactNode
  footer?: ReactNode
  width?: number
  variant?: 'modal' | 'drawer'
  dismissible?: boolean
}) {
  const dialogRef = useRef<HTMLDialogElement>(null)
  const returnFocusRef = useRef<HTMLElement | null>(null)
  const titleId = useId()
  const descriptionId = useId()

  useEffect(() => {
    const dialog = dialogRef.current
    if (!dialog) return

    if (open && !dialog.open) {
      returnFocusRef.current = document.activeElement as HTMLElement | null
      dialog.showModal()
    } else if (!open && dialog.open) {
      dialog.close()
      returnFocusRef.current?.focus()
    }
  }, [open])

  function requestClose() {
    if (dismissible) onClose()
  }

  return (
    <dialog
      ref={dialogRef}
      className={cx('overlay', variant === 'drawer' && 'overlay--drawer')}
      aria-labelledby={titleId}
      aria-describedby={description ? descriptionId : undefined}
      onCancel={(event) => {
        event.preventDefault()
        requestClose()
      }}
      onMouseDown={(event) => {
        if (event.target === dialogRef.current) requestClose()
      }}
    >
      <div
        className={cx('modal-panel', variant === 'drawer' && 'drawer-panel')}
        style={{ '--modal-width': `${width}px` } as React.CSSProperties}
      >
        <div className="modal-header">
          <div>
            <h2 id={titleId}>{title}</h2>
            {description && <p id={descriptionId}>{description}</p>}
          </div>
          {dismissible && (
            <IconButton label="关闭" icon={X} onClick={requestClose} />
          )}
        </div>
        <div className="modal-body">{children}</div>
        {footer && <div className="modal-footer">{footer}</div>}
      </div>
    </dialog>
  )
}

export function CopyButton({
  value,
  label = '复制',
  onCopied,
  compact = false,
}: {
  value: string
  label?: string
  onCopied?: (message: string) => void
  compact?: boolean
}) {
  const [copied, setCopied] = useState(false)

  async function copy() {
    try {
      await navigator.clipboard.writeText(value)
    } catch {
      const textarea = document.createElement('textarea')
      textarea.value = value
      textarea.style.position = 'fixed'
      textarea.style.opacity = '0'
      document.body.appendChild(textarea)
      textarea.select()
      document.execCommand('copy')
      textarea.remove()
    }
    setCopied(true)
    onCopied?.('已复制到剪贴板')
    window.setTimeout(() => setCopied(false), 1800)
  }

  return (
    <button
      type="button"
      className={cx('copy-button', compact && 'copy-button--compact')}
      onClick={copy}
      aria-label={copied ? `${label}成功` : label}
    >
      {copied ? <Check size={15} weight="bold" /> : <Copy size={15} />}
      {!compact && <span>{copied ? '已复制' : label}</span>}
    </button>
  )
}

export function CodeBlock({
  code,
  language = 'shell',
  onCopied,
}: {
  code: string
  language?: string
  onCopied?: (message: string) => void
}) {
  return (
    <div className="code-block">
      <div className="code-block-bar">
        <span>{language}</span>
        <CopyButton value={code} onCopied={onCopied} compact />
      </div>
      <pre>
        <code>{code}</code>
      </pre>
    </div>
  )
}

export function ToastHost({
  toasts,
  onDismiss,
}: {
  toasts: ToastMessage[]
  onDismiss: (id: number) => void
}) {
  return (
    <div className="toast-region" aria-live="polite" aria-atomic="false">
      {toasts.map((toast) => {
        const Icon =
          toast.tone === 'danger'
            ? XCircle
            : toast.tone === 'info'
              ? Info
              : CheckCircle
        return (
          <div
            key={toast.id}
            className={cx('toast', `toast--${toast.tone ?? 'success'}`)}
            role="status"
          >
            <Icon size={20} weight="fill" aria-hidden="true" />
            <div>
              <strong>{toast.title}</strong>
              {toast.description && <p>{toast.description}</p>}
            </div>
            <IconButton
              label="关闭通知"
              icon={X}
              size="sm"
              onClick={() => onDismiss(toast.id)}
            />
          </div>
        )
      })}
    </div>
  )
}

export function EmptyState({
  icon: Icon,
  title,
  description,
  action,
}: {
  icon: IconComponent
  title: string
  description: string
  action?: ReactNode
}) {
  return (
    <div className="empty-state">
      <span className="empty-state-icon">
        <Icon size={24} weight="duotone" aria-hidden="true" />
      </span>
      <h3>{title}</h3>
      <p>{description}</p>
      {action && <div>{action}</div>}
    </div>
  )
}

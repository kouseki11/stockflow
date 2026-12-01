import { useEffect, useId, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { errorMessage } from '../lib/errors'

interface ModalProps {
  title: string
  onClose: () => void
  busy?: boolean
  children: ReactNode
  footer?: ReactNode
  width?: 'sm' | 'md' | 'lg'
}

export function Modal({ title, onClose, busy = false, children, footer, width = 'md' }: ModalProps) {
  const titleId = useId()

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && !busy) onClose()
    }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [busy, onClose])

  return createPortal(
    <div
      className="modal-backdrop"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget && !busy) onClose()
      }}
    >
      <div className={`modal modal--${width}`} role="dialog" aria-modal="true" aria-labelledby={titleId}>
        <header className="modal__header">
          <h2 id={titleId}>{title}</h2>
          <button type="button" className="icon-button" onClick={onClose} disabled={busy} aria-label="Close">
            ×
          </button>
        </header>
        <div className="modal__body">{children}</div>
        {footer && <footer className="modal__footer">{footer}</footer>}
      </div>
    </div>,
    document.body,
  )
}

interface ConfirmDialogProps {
  title: string
  message: ReactNode
  confirmLabel: string
  pendingLabel: string
  tone?: 'danger' | 'primary'
  pending: boolean
  error?: ReactNode
  extraActions?: ReactNode
  onConfirm: () => void
  onClose: () => void
}

export function ConfirmDialog(props: ConfirmDialogProps) {
  return (
    <Modal
      title={props.title}
      onClose={props.onClose}
      busy={props.pending}
      width="sm"
      footer={
        <>
          {props.extraActions}
          <button type="button" className="button" onClick={props.onClose} disabled={props.pending}>
            Keep
          </button>
          <button
            type="button"
            className={`button button--${props.tone ?? 'primary'}`}
            onClick={props.onConfirm}
            disabled={props.pending}
          >
            {props.pending ? props.pendingLabel : props.confirmLabel}
          </button>
        </>
      }
    >
      <p>{props.message}</p>
      {props.error && <Alert tone="error">{props.error}</Alert>}
    </Modal>
  )
}

export function Alert({ tone, title, children }: { tone: 'error' | 'success' | 'info'; title?: string; children: ReactNode }) {
  return (
    <div className={`alert alert--${tone}`} role={tone === 'error' ? 'alert' : 'status'}>
      {title && <strong className="alert__title">{title}</strong>}
      <div>{children}</div>
    </div>
  )
}

export function ErrorState({ error, onRetry, retrying }: { error: unknown; onRetry: () => void; retrying: boolean }) {
  return (
    <div className="state state--error" role="alert">
      <p className="state__title">Could not load data</p>
      <p className="state__text">{errorMessage(error)}</p>
      <button type="button" className="button" onClick={onRetry} disabled={retrying}>
        {retrying ? 'Retrying...' : 'Retry'}
      </button>
    </div>
  )
}

export function EmptyState({ title, text, action }: { title: string; text?: string; action?: ReactNode }) {
  return (
    <div className="state">
      <p className="state__title">{title}</p>
      {text && <p className="state__text">{text}</p>}
      {action}
    </div>
  )
}

export function SkeletonRows({ rows, columns }: { rows: number; columns: number }) {
  return (
    <>
      {Array.from({ length: rows }, (_, r) => (
        <tr key={r} className="skeleton-row" aria-hidden="true">
          {Array.from({ length: columns }, (_, c) => (
            <td key={c}>
              <span className="skeleton" />
            </td>
          ))}
        </tr>
      ))}
    </>
  )
}

interface FieldProps {
  label: string
  error?: string
  hint?: ReactNode
  children: (inputProps: { id: string; 'aria-invalid': boolean; 'aria-describedby'?: string }) => ReactNode
}

export function Field({ label, error, hint, children }: FieldProps) {
  const id = useId()
  const describedBy = error ? `${id}-error` : hint ? `${id}-hint` : undefined
  return (
    <div className={`field${error ? ' field--invalid' : ''}`}>
      <label htmlFor={id}>{label}</label>
      {children({ id, 'aria-invalid': Boolean(error), 'aria-describedby': describedBy })}
      {error ? (
        <span id={`${id}-error`} className="field__error">
          {error}
        </span>
      ) : (
        hint && (
          <span id={`${id}-hint`} className="field__hint">
            {hint}
          </span>
        )
      )}
    </div>
  )
}

interface PaginationProps {
  page: number
  limit: number
  total: number
  onPage: (page: number) => void
  disabled?: boolean
}

export function Pagination({ page, limit, total, onPage, disabled }: PaginationProps) {
  if (total === 0) return null
  const pages = Math.max(1, Math.ceil(total / limit))
  const from = (page - 1) * limit + 1
  const to = Math.min(page * limit, total)
  return (
    <nav className="pagination" aria-label="Pagination">
      <span>
        {from}-{to} of {total}
      </span>
      <div className="pagination__buttons">
        <button type="button" className="button button--small" onClick={() => onPage(page - 1)} disabled={disabled || page <= 1}>
          Previous
        </button>
        <span>
          Page {page} of {pages}
        </span>
        <button type="button" className="button button--small" onClick={() => onPage(page + 1)} disabled={disabled || page >= pages}>
          Next
        </button>
      </div>
    </nav>
  )
}

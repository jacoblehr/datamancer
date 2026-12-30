import { useEffect, useId, useRef, type ReactNode } from 'react'
import { isTabKey } from '../lib/keys'

const FOCUSABLE = 'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])'

/** The focusable elements inside a container, in tab order. */
function focusableIn(container: HTMLElement): HTMLElement[] {
  return [...container.querySelectorAll<HTMLElement>(FOCUSABLE)].filter((el) => !el.hasAttribute('data-focus-skip'))
}

interface DialogProps {
  open: boolean
  onClose: () => void
  /** Accessible name; rendered as the heading unless `hideTitle`. */
  title: string
  hideTitle?: boolean
  /** Heading classes, replacing the default title style. */
  titleClassName?: string
  description?: string
  children: ReactNode
  /** Panel classes (width, padding). */
  className?: string
  /** Align to the top of the screen (palettes), or dock as a right-side drawer, instead of the centre. */
  placement?: 'center' | 'top' | 'right'
  /** Checked when the dialog closes; returning false leaves focus where the close action put it (e.g. on a newly added step). Defaults to returning focus to the opener. */
  restoreFocus?: () => boolean
}

/**
 * Modal dialog: role="dialog" with aria-modal, traps Tab focus inside, closes
 * on Escape or a backdrop click, and returns focus to the opener on close.
 */
export function Dialog({ open, onClose, title, hideTitle, titleClassName, description, children, className = 'w-full max-w-md p-4', placement = 'center', restoreFocus }: DialogProps) {
  const panelRef = useRef<HTMLDivElement>(null)
  const titleId = useId()
  const descriptionId = useId()
  const onCloseRef = useRef(onClose)
  onCloseRef.current = onClose
  const restoreFocusRef = useRef(restoreFocus)
  restoreFocusRef.current = restoreFocus

  useEffect(() => {
    if (!open) return
    const opener = document.activeElement as HTMLElement | null
    const panel = panelRef.current
    // Focus the first field (or button) once the dialog is in the DOM.
    const timer = window.setTimeout(() => {
      if (!panel || panel.contains(document.activeElement)) return
      const first = focusableIn(panel)[0]
      ;(first ?? panel).focus()
    }, 0)
    function onKey(e: KeyboardEvent) {
      if (!panel) return
      if (e.key === 'Escape') {
        e.preventDefault()
        e.stopPropagation()
        onCloseRef.current()
        return
      }
      if (!isTabKey(e)) return
      const items = focusableIn(panel)
      if (items.length === 0) { e.preventDefault(); return }
      const first = items[0]
      const last = items[items.length - 1]
      // Focus on the panel itself, or outside every modal, has no edge to wrap from.
      const active = document.activeElement
      const stray = active === panel || !active?.closest('[aria-modal="true"]')
      if (e.shiftKey && (stray || active === first)) { e.preventDefault(); last.focus() }
      else if (!e.shiftKey && (stray || active === last)) { e.preventDefault(); first.focus() }
    }
    document.addEventListener('keydown', onKey, true)
    return () => {
      window.clearTimeout(timer)
      document.removeEventListener('keydown', onKey, true)
      if (restoreFocusRef.current?.() ?? true) opener?.focus?.()
    }
  }, [open])

  if (!open) return null
  return (
    // The backdrop closes on a click outside the panel; keyboard users close
    // with Escape (handled above).
    <div
      role="presentation"
      className={`fixed inset-0 z-50 flex bg-black/50 backdrop-blur-sm ${placement === 'right' ? 'items-stretch justify-end' : `justify-center px-4 ${placement === 'top' ? 'items-start pt-[12vh]' : 'items-center'}`}`}
      onMouseDown={(e) => { if (e.target === e.currentTarget) onClose() }}
    >
      <div
        ref={panelRef}
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        aria-describedby={description ? descriptionId : undefined}
        tabIndex={-1}
        className={`${placement === 'right' ? 'border-l' : 'rounded-lg border'} border-surface-border bg-surface-raised shadow-2xl shadow-black/50 outline-none ${className}`}
      >
        <h2 id={titleId} className={hideTitle ? 'sr-only' : titleClassName ?? 'text-sm font-semibold text-gray-100'}>{title}</h2>
        {description && <p id={descriptionId} className="mt-1 text-xs text-gray-400">{description}</p>}
        {children}
      </div>
    </div>
  )
}

interface ConfirmProps {
  title: string
  body: string
  confirmLabel: string
  confirmClassName?: string
  onConfirm: () => void
  onCancel: () => void
  danger?: boolean
}

/** A yes/no question in a modal dialog. */
export function ConfirmDialog({ title, body, confirmLabel, onConfirm, onCancel, danger = true, confirmClassName = '' }: ConfirmProps) {
  return (
    <Dialog open onClose={onCancel} title={title} description={body}>
      <div className="mt-4 flex justify-end gap-2">
        <button type="button" className="btn-ghost border border-surface-border px-3 py-1 text-xs" onClick={onCancel}>Cancel</button>
        <button type="button" className={`${danger ? 'btn-danger' : 'btn-primary'} px-3 py-1 text-xs ${confirmClassName}`} onClick={onConfirm}>{confirmLabel}</button>
      </div>
    </Dialog>
  )
}

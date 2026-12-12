import { createContext, useCallback, useContext, useRef, useState, type ReactNode } from 'react'
import { AlertTriangle, CheckCircle2, Info, X, XCircle } from 'lucide-react'

// ─── Types ────────────────────────────────────────────────────────────────────

type ToastVariant = 'success' | 'error' | 'warning' | 'info'

interface Toast {
  id: string
  variant: ToastVariant
  message: string
  /** Auto-dismiss after ms. Default 4000. Pass 0 to disable. */
  duration?: number
  action?: ToastAction
}

export interface ToastAction {
  label: string
  onClick: () => void
}

interface ToastContextValue {
  showToast: (message: string, variant?: ToastVariant, duration?: number, action?: ToastAction) => void
  /** A toast with one action button (e.g. Undo), shown a little longer. */
  withAction: (message: string, action: ToastAction, variant?: ToastVariant) => void
  success: (message: string) => void
  error: (message: string) => void
  warning: (message: string) => void
  info: (message: string) => void
}

// ─── Context ──────────────────────────────────────────────────────────────────

const ToastContext = createContext<ToastContextValue | null>(null)

export function useToast(): ToastContextValue {
  const ctx = useContext(ToastContext)
  if (!ctx) throw new Error('useToast must be used inside <ToastProvider>')
  return ctx
}

// ─── Provider ─────────────────────────────────────────────────────────────────

export function ToastProvider({ children }: { children: ReactNode }) {
  const [toasts, setToasts] = useState<Toast[]>([])
  const counterRef = useRef(0)

  const dismiss = useCallback((id: string) => {
    setToasts((prev) => prev.filter((t) => t.id !== id))
  }, [])

  const showToast = useCallback(
    (message: string, variant: ToastVariant = 'info', duration = 4000, action?: ToastAction) => {
      const id = `toast-${++counterRef.current}`
      setToasts((prev) => [...prev.slice(-4), { id, variant, message, duration, action }])
      if (duration > 0) setTimeout(() => dismiss(id), duration)
    },
    [dismiss],
  )

  const ctx: ToastContextValue = {
    showToast,
    withAction: (msg, action, variant = 'success') => showToast(msg, variant, 8000, action),
    success: (msg) => showToast(msg, 'success'),
    error: (msg) => showToast(msg, 'error', 6000),
    warning: (msg) => showToast(msg, 'warning'),
    info: (msg) => showToast(msg, 'info'),
  }

  return (
    <ToastContext.Provider value={ctx}>
      {children}
      <ToastContainer toasts={toasts} onDismiss={dismiss} />
    </ToastContext.Provider>
  )
}

// ─── Container ────────────────────────────────────────────────────────────────

const VARIANT_STYLES: Record<ToastVariant, string> = {
  // Opaque surface with a coloured border: text never mixes with what's behind.
  success: 'border-success/50 text-success',
  error:   'border-danger/50 text-danger',
  warning: 'border-warning/50 text-warning',
  info:    'border-info/50 text-info',
}
const VARIANT_ICONS: Record<ToastVariant, React.ElementType> = {
  success: CheckCircle2,
  error:   XCircle,
  warning: AlertTriangle,
  info:    Info,
}

function ToastContainer({ toasts, onDismiss }: { toasts: Toast[]; onDismiss: (id: string) => void }) {
  if (toasts.length === 0) return null
  return (
    <div
      role="region"
      aria-live="polite"
      aria-atomic="false"
      aria-label="Notifications"
      // Above the workflow's 44px run bar and the grid pager, so a toast never
      // covers the run summary or its Details button.
      className="fixed bottom-14 right-4 z-50 flex flex-col gap-2 max-w-sm w-full pointer-events-none"
    >
      {toasts.map((t) => {
        const Icon = VARIANT_ICONS[t.variant]
        return (
          <div
            key={t.id}
            role="status"
            className={`
              pointer-events-auto flex items-start gap-3 rounded-lg border bg-surface-raised px-3 py-2.5 text-xs shadow-lg shadow-black/30
              animate-in slide-in-from-right-4 fade-in duration-200
              ${VARIANT_STYLES[t.variant]}
            `}
          >
            <Icon size={14} className="flex-none mt-px" aria-hidden />
            <span className="flex-1 leading-relaxed">{t.message}</span>
            {t.action && (
              <button
                type="button"
                className="flex-none font-semibold underline underline-offset-2 hover:opacity-80"
                onClick={() => { onDismiss(t.id); t.action?.onClick() }}
              >
                {t.action.label}
              </button>
            )}
            <button
              type="button"
              className="flex-none opacity-60 hover:opacity-100 transition-opacity -mr-0.5"
              onClick={() => onDismiss(t.id)}
              aria-label="Dismiss notification"
            >
              <X size={12} aria-hidden />
            </button>
          </div>
        )
      })}
    </div>
  )
}

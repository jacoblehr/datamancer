import { useState } from 'react'
import { plainError } from '../lib/errors'

interface Props {
  /** A plainer sentence than the default rewrite of `raw`. */
  message?: string
  /** The backend's own message. */
  raw: string
  className?: string
  /** Clamp to one line (the full sentence stays in the tooltip). */
  truncate?: boolean
}

/**
 * A backend failure in plain words. When the wording differs from the
 * backend's own text, "Copy details" puts that text on the clipboard for a
 * bug report.
 */
export function ErrorText({ raw, message, className = '', truncate = false }: Props) {
  const [copied, setCopied] = useState(false)
  const plain = message ?? plainError(raw)
  async function copy() {
    try {
      await navigator.clipboard.writeText(raw)
      setCopied(true)
      window.setTimeout(() => setCopied(false), 1500)
    } catch {
      // The clipboard is unavailable; the details stay in the tooltip.
    }
  }
  return (
    <span className={`inline-flex min-w-0 items-baseline gap-2 ${className}`}>
      <span className={truncate ? 'truncate' : 'break-words'} title={plain}>{plain}</span>
      {plain !== raw && (
        <button type="button" className="flex-none text-xs text-gray-400 underline-offset-2 hover:text-gray-200 hover:underline"
          title={raw} onClick={() => void copy()}>
          {copied ? 'Copied' : 'Copy details'}
        </button>
      )}
    </span>
  )
}

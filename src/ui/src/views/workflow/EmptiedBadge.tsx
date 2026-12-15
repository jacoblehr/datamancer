import { AlertTriangle } from 'lucide-react'

/** "11 values emptied", or "11 values emptied in email": the one wording used everywhere. */
export function emptiedLabel(count: number, column?: string): string {
  return `${count.toLocaleString()} value${count === 1 ? '' : 's'} emptied${column ? ` in ${column}` : ''}`
}

/**
 * Values a step left empty, in one style wherever it shows (step list, run
 * bar, runs panel). A button when it leads somewhere, e.g. the run details.
 */
export function EmptiedBadge({ count, column, title, onClick }: {
  count: number
  column?: string
  title?: string
  onClick?: () => void
}) {
  const className = 'inline-flex items-center gap-1 whitespace-nowrap rounded bg-warning/15 px-1.5 text-xs text-warning'
  const body = <><AlertTriangle size={11} className="flex-none" aria-hidden /> {emptiedLabel(count, column)}</>
  if (onClick) {
    return <button type="button" className={`${className} hover:bg-warning/25`} title={title} onClick={onClick}>{body}</button>
  }
  return <span className={className} title={title}>{body}</span>
}

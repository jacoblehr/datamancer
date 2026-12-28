import { AlertTriangle } from 'lucide-react'
import type { StepMetrics } from '../../types'

/**
 * A step's emptied values per column, including those a compare's
 * reference_steps emptied, which are named as the reference's.
 */
export function emptiedColumns(metrics?: Pick<StepMetrics, 'newNulls' | 'referenceNewNulls'>): [string, number][] {
  return [
    ...Object.entries(metrics?.newNulls ?? {}),
    ...Object.entries(metrics?.referenceNewNulls ?? {}).map(([column, n]): [string, number] => [`reference ${column}`, n]),
  ]
}

export function emptiedCount(metrics?: Pick<StepMetrics, 'newNulls' | 'referenceNewNulls'>): number {
  return emptiedColumns(metrics).reduce((sum, [, n]) => sum + n, 0)
}

/** "11 values emptied", or "11 values emptied in email": the one wording used everywhere. */
function emptiedLabel(count: number, column?: string): string {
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
  // The light theme's warning tone falls below 4.5:1 on its own tint, so it is darkened there.
  const className = 'inline-flex items-center gap-1 whitespace-nowrap rounded bg-warning/15 px-1.5 text-xs text-warning [[data-theme=light]_&]:text-[rgb(146_64_14)]'
  const body = <><AlertTriangle size={11} className="flex-none" aria-hidden /> {emptiedLabel(count, column)}</>
  if (onClick) {
    return <button type="button" className={`${className} hover:bg-warning/25`} title={title} onClick={onClick}>{body}</button>
  }
  return <span className={className} title={title}>{body}</span>
}

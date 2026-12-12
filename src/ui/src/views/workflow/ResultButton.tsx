import clsx from 'clsx'
import { FlagTriangleRight } from 'lucide-react'

interface Props {
  selected: boolean
  disabled: boolean
  /** Row count of the shown result, when the result is what is on screen. */
  rowCount: number | null
  enabledSteps: number
  onClick: () => void
}

/** The "Result" entry at the bottom of the pipeline. */
export function ResultButton({ selected, disabled, rowCount, enabledSteps, onClick }: Props) {
  return (
    <button
      type="button"
      disabled={disabled}
      onClick={onClick}
      className={clsx(
        'flex w-full items-center gap-2 rounded-lg border px-2.5 py-2 text-left transition-colors disabled:opacity-50',
        selected ? 'border-brand/50 bg-brand/10' : 'border-surface-border bg-surface/40 hover:bg-surface-overlay/60',
      )}
    >
      <span className="flex h-8 w-8 flex-none items-center justify-center rounded-md bg-surface text-success">
        <FlagTriangleRight size={15} aria-hidden />
      </span>
      <span className="min-w-0">
        <span className="block text-xs font-semibold uppercase tracking-wider text-gray-400">Result</span>
        <span className="block truncate text-sm text-gray-100">
          {rowCount !== null
            ? `${rowCount.toLocaleString()} rows after ${enabledSteps} step${enabledSteps === 1 ? '' : 's'}`
            : enabledSteps === 1 ? 'After the step' : `After all ${enabledSteps} steps`}
        </span>
      </span>
    </button>
  )
}

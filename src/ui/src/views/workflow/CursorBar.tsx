import { AlertTriangle, Link2, Loader2 } from 'lucide-react'
import clsx from 'clsx'
import type { ReactNode } from 'react'
import type { Dataset, MaterializeResult, StepCursor } from '../../types'

interface Props {
  label: string
  cursor: StepCursor
  dataset: Dataset | null
  result: MaterializeResult | null
  loading: boolean
  error: string | null
  onShowInput: () => void
  onShowResult: () => void
  /** Actions on the data shown, e.g. Suggest steps; placed at the end. */
  actions?: ReactNode
  /** Receives the element the data view renders its search and controls into. */
  toolsRef?: (element: HTMLDivElement | null) => void
  /** A button shown when a step is selected but not being edited, or the editor's close. */
  stepAction?: ReactNode
}

/**
 * States which point of the workflow the data view shows, e.g.
 * "After step 4 · Trim names · 30 rows", with shortcuts to the input and the result.
 */
export function CursorBar({ label, cursor, dataset, result, loading, error, onShowInput, onShowResult, actions, toolsRef, stepAction }: Props) {
  return (
    // Secondary facts drop out as the pane narrows (container queries), so the
    // label naming the point in the workflow keeps its room.
    <div className="@container flex-none">
    <div className="flex min-h-10 flex-wrap items-center gap-x-3 gap-y-1 border-b border-surface-border bg-surface-raised/40 px-3 py-1 text-xs">
      {/* Input or Result is the first thing to know about the data shown, so
          it leads the bar; a step in between selects neither. */}
      <div className="tab-bar flex-none" role="group" aria-label="Jump to">
        {([['input', 'Input', onShowInput], ['end', 'Result', onShowResult]] as const).map(([kind, text, onClick]) => (
          <button
            key={kind}
            type="button"
            className={clsx(cursor.kind === kind ? 'tab-item bg-brand/15 text-brand-hover ring-1 ring-inset ring-brand/40' : 'tab-item-inactive', 'px-2.5 py-0.5')}
            onClick={onClick}
            aria-pressed={cursor.kind === kind}
          >
            {text}
          </button>
        ))}
      </div>
      <span className="min-w-[6rem] shrink truncate font-medium text-gray-100" title={label}>{label}</span>
      {stepAction}
      {dataset && !error && (
        <span className="hidden flex-none tabular-nums text-gray-400 whitespace-nowrap @2xl:inline">
          {dataset.rowCount.toLocaleString()} rows · {dataset.columns.length} columns
        </span>
      )}
      {result && result.total > 0 && cursor.kind !== 'input' && (
        <span className="hidden flex-none text-gray-400 whitespace-nowrap @5xl:inline">{result.applied} of {result.total} steps applied</span>
      )}
      {result?.bound && (
        <span className="hidden flex-none items-center gap-1 text-gray-400 whitespace-nowrap @6xl:inline-flex" title="Columns were matched to the workflow's input contract (renames and aliases) before the steps ran.">
          <Link2 size={12} aria-hidden /> mapped to contract
        </span>
      )}
      {loading && (
        <span className="inline-flex items-center gap-1 text-gray-400">
          <Loader2 size={12} className="animate-spin" aria-hidden /> Updating…
        </span>
      )}
      {error && (
        <span className="inline-flex min-w-0 items-center gap-1 text-danger" title={error}>
          <AlertTriangle size={12} className="flex-none" aria-hidden />
          <span className="truncate">{error}</span>
        </span>
      )}
      {/* The search and view controls take a second line rather than run under the actions. */}
      <div ref={toolsRef} className="ml-auto flex min-w-min flex-1 items-center justify-end empty:min-w-0" />
      {actions && <div className="ml-auto flex flex-none items-center">{actions}</div>}
    </div>
    </div>
  )
}

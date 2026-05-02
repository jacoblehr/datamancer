import clsx from 'clsx'
import type { WorkflowStep } from '../types'

interface Props {
  steps: WorkflowStep[]
  activeStepId: string | null
  onSelect: (step: WorkflowStep) => void
  onToggle: (stepId: string, enabled: boolean) => void
  onRemove: (stepId: string) => void
  onReorder: (stepId: string, direction: 'up' | 'down') => void
  onAdd?: () => void | Promise<void>
}

const STEP_TYPE_ICON: Record<string, string> = {
  import: '⬆',
  transform: '⚙',
  analysis: '🔍',
  visual: '📊',
  script: '{}',
  export: '⬇',
}

/**
 * Vertical step list shown in the left panel of the Workflow view.
 * Each step can be enabled/disabled, reordered, or removed.
 */
export function StepStack({ steps, activeStepId, onSelect, onToggle, onRemove, onReorder, onAdd }: Props) {
  const sorted = [...steps].sort((a, b) => a.position - b.position)

  return (
    <div className="p-2 flex flex-col gap-1">
      <div className="flex items-center justify-between px-2 mb-1">
        <p className="text-2xs font-semibold text-gray-500 uppercase tracking-wider">
          Steps
        </p>
        <span className="text-2xs text-gray-600">{sorted.length}</span>
      </div>
      {sorted.length === 0 && (
        <div className="rounded-md border border-dashed border-surface-border px-3 py-4 text-center">
          <p className="text-xs text-gray-400">No steps yet</p>
          <p className="text-2xs text-gray-600 mt-1">Add a transform to build the workflow.</p>
        </div>
      )}
      {sorted.map((step, idx) => (
        <div
          key={step.id}
          className={clsx(
            'group flex items-center gap-2 px-2 py-2 rounded-md cursor-pointer text-sm transition-colors focus-within:bg-surface-overlay',
            activeStepId === step.id
              ? 'bg-brand/15 text-brand-hover ring-1 ring-brand/40'
              : 'hover:bg-surface-overlay text-gray-300',
            !step.enabled && 'opacity-40',
          )}
          onClick={() => onSelect(step)}
        >
          <span className="text-base w-5 text-center flex-none">
            {STEP_TYPE_ICON[step.type] ?? '•'}
          </span>
          <span className="flex-1 truncate">{step.name}</span>

          {/* Controls (visible on hover) */}
          <span
            className={clsx(
              'items-center gap-0.5',
              activeStepId === step.id ? 'flex' : 'hidden group-hover:flex group-focus-within:flex',
            )}
          >
            <button
              className="h-5 w-5 rounded text-gray-500 hover:bg-surface-border hover:text-gray-200 text-xs disabled:opacity-30 disabled:hover:bg-transparent"
              disabled={idx === 0}
              onClick={(e) => { e.stopPropagation(); if (idx > 0) onReorder(step.id, 'up') }}
              title="Move up"
              aria-label="Move step up"
            >↑</button>
            <button
              className="h-5 w-5 rounded text-gray-500 hover:bg-surface-border hover:text-gray-200 text-xs disabled:opacity-30 disabled:hover:bg-transparent"
              disabled={idx === sorted.length - 1}
              onClick={(e) => { e.stopPropagation(); if (idx < sorted.length - 1) onReorder(step.id, 'down') }}
              title="Move down"
              aria-label="Move step down"
            >↓</button>
            <button
              className="h-5 w-5 rounded text-gray-500 hover:bg-surface-border hover:text-gray-200 text-xs"
              onClick={(e) => { e.stopPropagation(); onToggle(step.id, !step.enabled) }}
              title={step.enabled ? 'Disable' : 'Enable'}
              aria-label={step.enabled ? 'Disable step' : 'Enable step'}
            >{step.enabled ? '◉' : '○'}</button>
            <button
              className="h-5 w-5 rounded text-gray-500 hover:bg-danger/10 hover:text-danger text-xs"
              onClick={(e) => { e.stopPropagation(); onRemove(step.id) }}
              title="Remove step"
              aria-label="Remove step"
            >✕</button>
          </span>
        </div>
      ))}
      {onAdd && (
        <button
          className="btn-ghost text-xs w-full mt-1 py-1 justify-center border border-dashed border-surface-border hover:border-brand/50"
          onClick={onAdd}
        >
          + Add step
        </button>
      )}
    </div>
  )
}

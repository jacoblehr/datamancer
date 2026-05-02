import clsx from 'clsx'
import type { WorkflowStep } from '../types'

interface Props {
  steps: WorkflowStep[]
  activeStepId: string | null
  onSelect: (step: WorkflowStep) => void
  onToggle: (stepId: string, enabled: boolean) => void
  onRemove: (stepId: string) => void
  onReorder: (stepId: string, direction: 'up' | 'down') => void
  onAdd?: () => void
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
      <p className="text-2xs font-semibold text-gray-500 uppercase tracking-wider px-2 mb-1">
        Steps
      </p>
      {sorted.length === 0 && (
        <p className="text-xs text-gray-500 px-2 py-4 text-center">
          No steps yet.
        </p>
      )}
      {sorted.map((step, idx) => (
        <div
          key={step.id}
          className={clsx(
            'group flex items-center gap-2 px-2 py-2 rounded-md cursor-pointer text-sm transition-colors',
            activeStepId === step.id
              ? 'bg-brand/20 text-brand-hover'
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
          <span className="hidden group-hover:flex items-center gap-1">
            <button
              className="text-gray-500 hover:text-gray-200 text-xs"
              onClick={(e) => { e.stopPropagation(); if (idx > 0) onReorder(step.id, 'up') }}
              title="Move up"
            >↑</button>
            <button
              className="text-gray-500 hover:text-gray-200 text-xs"
              onClick={(e) => { e.stopPropagation(); if (idx < sorted.length - 1) onReorder(step.id, 'down') }}
              title="Move down"
            >↓</button>
            <button
              className="text-gray-500 hover:text-gray-200 text-xs"
              onClick={(e) => { e.stopPropagation(); onToggle(step.id, !step.enabled) }}
              title={step.enabled ? 'Disable' : 'Enable'}
            >{step.enabled ? '◉' : '○'}</button>
            <button
              className="text-gray-500 hover:text-danger text-xs"
              onClick={(e) => { e.stopPropagation(); onRemove(step.id) }}
              title="Remove step"
            >✕</button>
          </span>
        </div>
      ))}
      {onAdd && (
        <button
          className="btn-ghost text-xs w-full mt-1 py-1"
          onClick={onAdd}
        >
          + Add step
        </button>
      )}
    </div>
  )
}

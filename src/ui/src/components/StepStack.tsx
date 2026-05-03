import { useState } from 'react'
import clsx from 'clsx'
import {
  ArrowDown,
  ArrowUp,
  Braces,
  CheckCircle2,
  Circle,
  Eye,
  EyeOff,
  FileInput,
  FileOutput,
  Pencil,
  Plus,
  Settings2,
  Trash2,
} from 'lucide-react'
import type { WorkflowStep } from '../types'
import type { StepActivity } from '../hooks/useRunStream'

interface Props {
  steps: WorkflowStep[]
  activeStepId: string | null
  onSelect: (step: WorkflowStep) => void
  onToggle: (stepId: string, enabled: boolean) => void
  onRemove: (stepId: string) => void
  onReorder: (stepId: string, direction: 'up' | 'down') => void
  onAdd?: () => void | Promise<void>
  onRename?: (stepId: string, name: string) => void
  /** Per-step activity from an active run, keyed by step.id. */
  runActivity?: Record<string, StepActivity>
  /** Step currently executing in the active run. */
  activeRunStepId?: string | null
}

const STEP_TYPE_ICON: Record<string, typeof Settings2> = {
  import: FileInput,
  transform: Settings2,
  analysis: CheckCircle2,
  visual: Eye,
  script: Braces,
  export: FileOutput,
}

const STEP_TYPE_COLOR: Record<string, string> = {
  import: 'text-info',
  transform: 'text-brand',
  analysis: 'text-warning',
  visual: 'text-purple-300',
  script: 'text-gray-400',
  export: 'text-success',
}

/**
 * Vertical step list shown in the left panel of the Workflow view.
 * Each step can be enabled/disabled, reordered, or removed.
 * Accepts optional runActivity to show live execution state.
 */
export function StepStack({ steps, activeStepId, onSelect, onToggle, onRemove, onReorder, onAdd, onRename, runActivity, activeRunStepId }: Props) {
  const sorted = [...steps].sort((a, b) => a.position - b.position)
  const enabledCount = sorted.filter((step) => step.enabled).length
  const [renamingId, setRenamingId] = useState<string | null>(null)
  const [renameValue, setRenameValue] = useState('')
  const [confirmRemoveId, setConfirmRemoveId] = useState<string | null>(null)

  return (
    <div className="p-3 flex flex-col gap-1.5">
      <div className="flex items-center justify-between px-1 mb-1">
        <div>
          <p className="text-2xs font-semibold text-gray-500 uppercase tracking-wider">
            Steps
          </p>
          <p className="mt-0.5 text-2xs text-gray-600">
            {enabledCount} enabled of {sorted.length}
          </p>
        </div>
        {onAdd && (
          <button className="icon-btn" onClick={onAdd} title="Add step" aria-label="Add step">
            <Plus size={15} aria-hidden />
          </button>
        )}
      </div>
      {sorted.length === 0 && (
        <div className="rounded-lg border border-dashed border-surface-border bg-surface/50 px-3 py-6 text-center">
          <Settings2 size={22} className="mx-auto mb-2 text-gray-600" aria-hidden />
          <p className="text-xs font-medium text-gray-400">No steps yet</p>
          <p className="text-2xs text-gray-600 mt-1.5">Add a transform to build the workflow.</p>
          {onAdd && (
            <button className="btn-ghost mt-3 border border-surface-border text-xs" onClick={onAdd}>
              <Plus size={13} aria-hidden />
              Add step
            </button>
          )}
        </div>
      )}
      {sorted.length > 0 && (
        <div className="relative flex flex-col gap-1.5">
          {/* Vertical connector line aligned with step icons */}
          {sorted.length > 1 && (
            <div className="step-divider absolute top-5 bottom-5" aria-hidden />
          )}
          {sorted.map((step, idx) => (
            <StepRow
              key={step.id}
              step={step}
              index={idx}
              total={sorted.length}
              active={activeStepId === step.id}
              runActivity={runActivity?.[step.id]}
              isRunning={activeRunStepId === step.id}
              onSelect={onSelect}
              onToggle={onToggle}
              onRemove={(id) => { onRemove(id); setConfirmRemoveId(null) }}
              onReorder={onReorder}
              confirmRemoveId={confirmRemoveId}
              onRequestRemove={(id) => setConfirmRemoveId(id)}
              onCancelRemove={() => setConfirmRemoveId(null)}
              renamingId={renamingId}
              renameValue={renameValue}
              onBeginRename={(s) => { setRenamingId(s.id); setRenameValue(s.name) }}
              onCommitRename={() => {
                if (renamingId && renameValue.trim()) {
                  onRename?.(renamingId, renameValue.trim())
                }
                setRenamingId(null)
                setRenameValue('')
              }}
              onCancelRename={() => { setRenamingId(null); setRenameValue('') }}
              onRenameValueChange={setRenameValue}
            />
          ))}
        </div>
      )}
      {onAdd && (
        <button
          className="mt-2 w-full rounded-md border border-dashed border-surface-border py-1.5 text-xs text-gray-500 transition-colors hover:border-brand/40 hover:bg-surface-raised hover:text-gray-300"
          onClick={onAdd}
        >
          <span className="inline-flex items-center gap-1.5">
            <Plus size={13} aria-hidden />
            Add step
          </span>
        </button>
      )}
    </div>
  )
}

function StepRow({
  step,
  index,
  total,
  active,
  runActivity,
  isRunning,
  onSelect,
  onToggle,
  onRemove,
  onReorder,
  confirmRemoveId,
  onRequestRemove,
  onCancelRemove,
  renamingId,
  renameValue,
  onBeginRename,
  onCommitRename,
  onCancelRename,
  onRenameValueChange,
}: {
  step: WorkflowStep
  index: number
  total: number
  active: boolean
  runActivity?: StepActivity
  isRunning?: boolean
  onSelect: (step: WorkflowStep) => void
  onToggle: (stepId: string, enabled: boolean) => void
  onRemove: (stepId: string) => void
  onReorder: (stepId: string, direction: 'up' | 'down') => void
  confirmRemoveId: string | null
  onRequestRemove: (stepId: string) => void
  onCancelRemove: () => void
  renamingId: string | null
  renameValue: string
  onBeginRename: (step: WorkflowStep) => void
  onCommitRename: () => void
  onCancelRename: () => void
  onRenameValueChange: (value: string) => void
}) {
  const Icon = STEP_TYPE_ICON[step.type] ?? Circle
  const op = typeof step.config?.op === 'string' ? step.config.op : step.type
  const column = typeof step.config?.column === 'string' ? step.config.column : null
  const description = column ? `${op} / ${column}` : op

  const runBorderColor =
    runActivity?.status === 'done' ? 'border-success/40'
    : runActivity?.status === 'failed' ? 'border-danger/40'
    : isRunning ? 'border-brand/60'
    : undefined

  return (
    <div
      className={clsx(
        'relative group grid grid-cols-[1fr_auto] items-center gap-2 rounded-lg border px-2.5 py-2.5 text-sm transition-all focus-within:bg-surface-overlay',
        active
          ? 'border-brand/50 bg-brand/10 text-brand-hover shadow-sm shadow-brand/10'
          : runBorderColor
            ? `${runBorderColor} bg-surface-overlay/30`
            : 'border-transparent text-gray-300 hover:border-surface-border hover:bg-surface-overlay/70',
        !step.enabled && 'opacity-55',
      )}
    >
      {renamingId === step.id ? (
        <div className="flex min-w-0 items-center gap-2">
          <StepIcon
            Icon={Icon}
            colorClass={STEP_TYPE_COLOR[step.type] ?? 'text-gray-500'}
            index={index}
            isRunning={isRunning}
            runActivity={runActivity}
          />
          <input
            autoFocus
            className="field-input py-0 text-xs w-full"
            value={renameValue}
            onChange={(e) => onRenameValueChange(e.target.value)}
            onBlur={onCommitRename}
            onKeyDown={(e) => {
              if (e.key === 'Enter') { e.preventDefault(); onCommitRename() }
              if (e.key === 'Escape') { e.preventDefault(); onCancelRename() }
            }}
            onClick={(e) => e.stopPropagation()}
          />
        </div>
      ) : (
        <button
          type="button"
          className="flex min-w-0 items-center gap-2 text-left"
          onClick={() => onSelect(step)}
        >
          <StepIcon
            Icon={Icon}
            colorClass={STEP_TYPE_COLOR[step.type] ?? 'text-gray-500'}
            index={index}
            isRunning={isRunning}
            runActivity={runActivity}
          />
          <span className="min-w-0 flex-1">
            <span className="block truncate font-medium text-gray-100">{step.name}</span>
            <span className="mt-0.5 block truncate text-2xs text-gray-600">
              {isRunning ? (
                <span className="text-brand animate-pulse">
                  processing{runActivity?.rowsProcessed ? ` · ${runActivity.rowsProcessed.toLocaleString()} rows` : '…'}
                </span>
              ) : runActivity?.status === 'done' ? (
                <span className="text-success/80">
                  done{runActivity.durationMs ? ` · ${runActivity.durationMs}ms` : ''}
                </span>
              ) : runActivity?.status === 'failed' ? (
                <span className="text-danger/80">failed</span>
              ) : (
                description
              )}
            </span>
          </span>
        </button>
      )}

      <span
        className={clsx(
          'items-center gap-0.5',
          active ? 'flex' : 'hidden group-hover:flex group-focus-within:flex',
        )}
      >
        {renamingId !== step.id && (
          <button
            className="icon-btn h-6 w-6 flex-none"
            title="Rename step"
            aria-label="Rename step"
            onClick={(e) => { e.stopPropagation(); onBeginRename(step) }}
          >
            <Pencil size={11} aria-hidden />
          </button>
        )}
        <button
          className="icon-btn h-6 w-6 disabled:opacity-30"
          disabled={index === 0}
          onClick={(e) => { e.stopPropagation(); if (index > 0) onReorder(step.id, 'up') }}
          title="Move up"
          aria-label="Move step up"
        >
          <ArrowUp size={13} aria-hidden />
        </button>
        <button
          className="icon-btn h-6 w-6 disabled:opacity-30"
          disabled={index === total - 1}
          onClick={(e) => { e.stopPropagation(); if (index < total - 1) onReorder(step.id, 'down') }}
          title="Move down"
          aria-label="Move step down"
        >
          <ArrowDown size={13} aria-hidden />
        </button>
        <button
          className="icon-btn h-6 w-6"
          onClick={(e) => { e.stopPropagation(); onToggle(step.id, !step.enabled) }}
          title={step.enabled ? 'Disable' : 'Enable'}
          aria-label={step.enabled ? 'Disable step' : 'Enable step'}
        >
          {step.enabled ? <Eye size={13} aria-hidden /> : <EyeOff size={13} aria-hidden />}
        </button>
        <button
          className="icon-btn h-6 w-6 hover:bg-danger/10 hover:text-danger"
          onClick={(e) => {
            e.stopPropagation()
            onRequestRemove(step.id)
          }}
          title="Remove step"
          aria-label="Remove step"
        >
          <Trash2 size={13} aria-hidden />
        </button>
        {confirmRemoveId === step.id && (
          <span
            className="absolute right-2 top-full z-10 mt-1 flex items-center gap-1 rounded-md border border-surface-border bg-surface-raised px-2 py-1 shadow-lg"
            onClick={(e) => e.stopPropagation()}
          >
            <span className="text-2xs text-gray-300 mr-1">Remove?</span>
            <button
              className="rounded px-1.5 py-0.5 text-2xs font-medium bg-danger/90 text-white hover:bg-danger"
              onClick={(e) => { e.stopPropagation(); onRemove(step.id) }}
            >
              Remove
            </button>
            <button
              className="rounded px-1.5 py-0.5 text-2xs font-medium text-gray-400 hover:text-gray-200 hover:bg-surface-overlay"
              onClick={(e) => { e.stopPropagation(); onCancelRemove() }}
            >
              Cancel
            </button>
          </span>
        )}
      </span>
    </div>
  )
}

function StepIcon({
  Icon,
  colorClass,
  index,
  isRunning,
  runActivity,
}: {
  Icon: typeof Settings2
  colorClass: string
  index: number
  isRunning?: boolean
  runActivity?: StepActivity
}) {
  return (
    <span className={clsx('relative flex h-8 w-8 flex-none items-center justify-center rounded-md bg-surface', colorClass)}>
      <Icon size={15} aria-hidden />
      {!isRunning && !runActivity && (
        <span className="absolute -bottom-1 -right-1 flex h-3.5 w-3.5 items-center justify-center rounded-full bg-surface-overlay border border-surface-border text-[8px] font-bold text-gray-500 leading-none">
          {index + 1}
        </span>
      )}
      {isRunning && <span className="absolute -top-0.5 -right-0.5 live-dot" aria-hidden />}
      {runActivity?.status === 'done' && !isRunning && (
        <span className="absolute -top-0.5 -right-0.5 flex h-3 w-3 items-center justify-center rounded-full bg-success/90">
          <CheckCircle2 size={9} className="text-gray-950" aria-hidden />
        </span>
      )}
    </span>
  )
}

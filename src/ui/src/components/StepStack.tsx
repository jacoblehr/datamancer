import { useState } from 'react'
import clsx from 'clsx'
import {
  ArrowDown,
  ArrowUp,
  CheckCircle2,
  Eye,
  EyeOff,
  Pencil,
  Plus,
  Settings2,
  Trash2,
} from 'lucide-react'
import type { StepMetrics, WorkflowStep } from '../types'
import type { StepActivity } from '../hooks/useRunStream'
import { describeStep, opLabel } from '../views/workflow/stepText'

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
  /** What each step did in the latest run, keyed by step.id. */
  metrics?: Record<string, StepMetrics>
  /** Move a step to an index in the ordered list (drag and drop). */
  onMove?: (stepId: string, index: number) => void
  /** Add a new step right after this one. */
  onInsertAfter?: (stepId: string) => void
}

/** Backend index for dropping the step at `from` into the gap before `gap` (0…n). */
export function dropIndex(from: number, gap: number): number {
  return gap > from ? gap - 1 : gap
}

/**
 * Vertical step list shown in the left panel of the Workflow view.
 * Each step can be enabled/disabled, reordered, or removed.
 * Accepts optional runActivity to show live execution state.
 */
export function StepStack({ steps, activeStepId, onSelect, onToggle, onRemove, onReorder, onAdd, onRename, runActivity, activeRunStepId, metrics, onMove, onInsertAfter }: Props) {
  const sorted = [...steps].sort((a, b) => a.position - b.position)
  const enabledCount = sorted.filter((step) => step.enabled).length
  const [renamingId, setRenamingId] = useState<string | null>(null)
  const [renameValue, setRenameValue] = useState('')
  const [confirmRemoveId, setConfirmRemoveId] = useState<string | null>(null)
  const [dragFrom, setDragFrom] = useState<number | null>(null)
  const [dropGap, setDropGap] = useState<number | null>(null)

  function dragProps(idx: number) {
    if (!onMove || renamingId) return {}
    return {
      draggable: true,
      onDragStart: (e: React.DragEvent) => {
        setDragFrom(idx)
        e.dataTransfer.effectAllowed = 'move'
        e.dataTransfer.setData('text/plain', sorted[idx].id)
      },
      onDragOver: (e: React.DragEvent) => {
        if (dragFrom === null) return
        e.preventDefault()
        const rect = (e.currentTarget as HTMLElement).getBoundingClientRect()
        setDropGap(e.clientY < rect.top + rect.height / 2 ? idx : idx + 1)
      },
      onDrop: (e: React.DragEvent) => {
        e.preventDefault()
        if (dragFrom !== null && dropGap !== null && dropGap !== dragFrom && dropGap !== dragFrom + 1) {
          onMove(sorted[dragFrom].id, dropIndex(dragFrom, dropGap))
        }
        setDragFrom(null)
        setDropGap(null)
      },
      onDragEnd: () => { setDragFrom(null); setDropGap(null) },
    }
  }

  return (
    <div className="p-3 flex flex-col gap-1.5">
      <div className="flex items-center justify-between px-1 mb-1">
        <div>
          <p className="text-2xs font-semibold text-gray-500 uppercase tracking-wider">
            Steps
          </p>
          <p className="mt-0.5 text-2xs text-gray-500">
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
          <Settings2 size={22} className="mx-auto mb-2 text-gray-500" aria-hidden />
          <p className="text-xs font-medium text-gray-400">No steps yet</p>
          <p className="text-2xs text-gray-500 mt-1.5">Add a transform to build the workflow.</p>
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
            <div
              key={step.id}
              {...dragProps(idx)}
              className={clsx(
                'relative',
                dragFrom === idx && 'opacity-40',
                dropGap === idx && dragFrom !== null && 'before:absolute before:-top-1 before:inset-x-1 before:h-0.5 before:rounded before:bg-brand',
                dropGap === idx + 1 && idx === sorted.length - 1 && dragFrom !== null && 'after:absolute after:-bottom-1 after:inset-x-1 after:h-0.5 after:rounded after:bg-brand',
              )}
            >
            <StepRow
              step={step}
              index={idx}
              total={sorted.length}
              active={activeStepId === step.id}
              runActivity={runActivity?.[step.id]}
              metrics={metrics?.[step.id]}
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
              onInsertAfter={onInsertAfter}
            />
            </div>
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
  metrics,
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
  onInsertAfter,
}: {
  step: WorkflowStep
  index: number
  total: number
  active: boolean
  runActivity?: StepActivity
  metrics?: StepMetrics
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
  onInsertAfter?: (stepId: string) => void
}) {
  const Icon = Settings2
  const summary = describeStep(step)
  // A step named after its own summary shows the operation instead of repeating itself.
  const description = summary === step.name ? opLabel(String(step.config?.op ?? '')) : summary
  const removed = metrics ? metrics.rowsIn - metrics.rowsOut : 0
  const emptied = Object.entries(metrics?.newNulls ?? {})
  const emptiedTotal = emptied.reduce((sum, [, n]) => sum + n, 0)

  const runBorderColor =
    runActivity?.status === 'done' ? 'border-success/40'
    : runActivity?.status === 'failed' ? 'border-danger/40'
    : isRunning ? 'border-brand/60'
    : undefined

  return (
    <div
      className={clsx(
        'relative group rounded-lg border px-2.5 py-2 text-sm transition-all',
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
            colorClass="text-brand"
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
          className="flex w-full min-w-0 items-start gap-2 text-left"
          onClick={() => onSelect(step)}
          aria-current={active ? 'step' : undefined}
        >
          <StepIcon
            Icon={Icon}
            colorClass="text-brand"
            index={index}
            isRunning={isRunning}
            runActivity={runActivity}
          />
          <span className="min-w-0 flex-1">
            <span className="block truncate font-medium text-gray-100">{step.name}</span>
            <span className="mt-0.5 block truncate text-xs text-gray-400" title={description}>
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
            {metrics && !isRunning && (removed !== 0 || emptiedTotal > 0) && (
              <span className="mt-1 flex flex-wrap gap-1">
                {removed > 0 && (
                  <span className="rounded bg-surface-overlay px-1.5 text-xs text-gray-300" title={`Last run: ${metrics.rowsIn.toLocaleString()} rows in, ${metrics.rowsOut.toLocaleString()} out`}>
                    −{removed.toLocaleString()} rows
                  </span>
                )}
                {removed < 0 && (
                  <span className="rounded bg-surface-overlay px-1.5 text-xs text-gray-300">+{(-removed).toLocaleString()} rows</span>
                )}
                {emptiedTotal > 0 && (
                  <span className="rounded bg-warning/15 px-1.5 text-xs text-warning" title={`Last run left values empty: ${emptied.map(([c, n]) => `${c} ${n}`).join(', ')}`}>
                    {emptiedTotal.toLocaleString()} emptied
                  </span>
                )}
              </span>
            )}
          </span>
        </button>
      )}

      <span
        className={clsx(
          'items-center gap-0.5',
          // Actions belong to the selected step, so they never cover a title.
          active ? 'mt-1.5 flex justify-end border-t border-brand/20 pt-1.5' : 'hidden',
        )}
      >
        {onInsertAfter && (
          <button
            className="icon-btn mr-auto h-6 w-auto gap-1 px-1.5 text-xs"
            title="Insert a new step after this one"
            onClick={(e) => { e.stopPropagation(); onInsertAfter(step.id) }}
          >
            <Plus size={12} aria-hidden /> Insert after
          </button>
        )}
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

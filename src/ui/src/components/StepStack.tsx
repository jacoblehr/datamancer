import { useEffect, useRef, useState } from 'react'
import clsx from 'clsx'
import {
  ArrowDown,
  ArrowUp,
  Eye,
  EyeOff,
  Pencil,
  Plus,
  Settings2,
  Trash2,
} from 'lucide-react'
import type { Run, StepMetrics, WorkflowStep } from '../types'
import { hasCompareEvidence } from '../lib/verification'
import { EmptiedBadge, emptiedColumns } from '../views/workflow/EmptiedBadge'
import { stepSubtitle } from '../views/workflow/stepText'

interface Props {
  steps: WorkflowStep[]
  activeStepId: string | null
  onSelect: (step: WorkflowStep) => void
  onToggle: (stepId: string, enabled: boolean) => void
  onRemove: (stepId: string) => void
  onReorder: (stepId: string, direction: 'up' | 'down') => void
  onAdd?: () => void | Promise<void>
  onRename?: (stepId: string, name: string) => void
  /** What each step did in the latest run, keyed by step.id. */
  metrics?: Record<string, StepMetrics>
  /** Move a step to an index in the ordered list (drag and drop). */
  onMove?: (stepId: string, index: number) => void
  /** Add a new step right after this one. */
  onInsertAfter?: (stepId: string) => void
  /** The latest persisted run, used only to expose eligible compare findings. */
  compareRun?: Run | null
  onOpenFindings?: (run: Run, stepId: string) => void
}

/** Backend index for dropping the step at `from` into the gap before `gap` (0…n). */
export function dropIndex(from: number, gap: number): number {
  return gap > from ? gap - 1 : gap
}

/**
 * Vertical step list shown in the left panel of the Workflow view.
 * Each step can be enabled/disabled, reordered, or removed.
 */
export function StepStack({ steps, activeStepId, onSelect, onToggle, onRemove, onReorder, onAdd, onRename, metrics, onMove, onInsertAfter, compareRun, onOpenFindings }: Props) {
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
          <h2 className="section-label">Steps</h2>
          <p className="mt-0.5 text-2xs text-gray-400">
            {enabledCount} enabled of {sorted.length}
          </p>
        </div>
      </div>
      {sorted.length === 0 && (
        <div className="rounded-lg border border-dashed border-surface-border bg-surface/50 px-3 py-6 text-center">
          <Settings2 size={22} className="mx-auto mb-2 text-gray-500" aria-hidden />
          <p className="text-xs font-medium text-gray-400">No steps yet</p>
          <p className="text-2xs text-gray-500 mt-1.5">Add a transform to build the workflow.</p>
          {onAdd && (
            <button className="btn-ghost mt-3 border border-surface-border text-xs" onClick={onAdd} data-add-step>
              <Plus size={13} aria-hidden />
              Add step
            </button>
          )}
        </div>
      )}
      {sorted.length > 0 && (
        <div className="relative flex flex-col gap-0.5">
          {/* Vertical connector line aligned with step icons */}
          {sorted.length > 1 && (
            <div className="step-divider absolute top-4 bottom-4" aria-hidden />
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
              metrics={metrics?.[step.id]}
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
              compareEligible={hasCompareEvidence(compareRun, step.id)}
              onOpenFindings={compareRun && onOpenFindings ? () => onOpenFindings(compareRun, step.id) : undefined}
            />
            </div>
          ))}
        </div>
      )}
      {onAdd && sorted.length > 0 && (
        <button
          className="mt-2 w-full rounded-md border border-dashed border-surface-border py-1.5 text-xs text-gray-500 transition-colors hover:border-brand/40 hover:bg-surface-raised hover:text-gray-300"
          onClick={onAdd}
          data-add-step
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
  metrics,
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
  compareEligible,
  onOpenFindings,
}: {
  step: WorkflowStep
  index: number
  total: number
  active: boolean
  metrics?: StepMetrics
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
  compareEligible: boolean
  onOpenFindings?: () => void
}) {
  const description = stepSubtitle(step)
  const removed = metrics ? metrics.rowsIn - metrics.rowsOut : 0
  const emptied = emptiedColumns(metrics)
  const emptiedTotal = emptied.reduce((sum, [, n]) => sum + n, 0)
  // The selected step is kept in view, e.g. one just added below the fold.
  const rowRef = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (active) rowRef.current?.scrollIntoView?.({ block: 'nearest' })
  }, [active])

  return (
    <div
      ref={rowRef}
      className={clsx(
        'relative group rounded-lg border px-2 py-1.5 text-xs transition-all',
        active
          ? 'border-brand/50 bg-brand/10 text-brand-hover shadow-sm shadow-brand/10'
          : 'border-transparent text-gray-300 hover:border-surface-border hover:bg-surface-overlay/70',
        !step.enabled && 'opacity-55',
      )}
    >
      {renamingId === step.id ? (
        <div className="flex min-w-0 items-center gap-2">
          <StepNumber index={index} />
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
          data-step-row={step.id}
        >
          <StepNumber index={index} />
          <span className="min-w-0 flex-1">
            <span className="block truncate font-semibold leading-5 text-gray-100">{step.name}</span>
            {description && (
              <span className="block truncate text-xs text-gray-400" title={description}>
                {description}
              </span>
            )}
            {metrics && (removed !== 0 || emptiedTotal > 0) && (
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
                  <EmptiedBadge count={emptiedTotal} title={`Last run left values empty: ${emptied.map(([c, n]) => `${c} ${n}`).join(', ')}`} />
                )}
              </span>
            )}
          </span>
        </button>
      )}
      {compareEligible && onOpenFindings && (
        <button type="button" className="mt-1 ml-8 rounded px-1.5 py-0.5 text-2xs font-medium text-brand hover:bg-brand/10 focus-visible:outline focus-visible:outline-2 focus-visible:outline-brand" onClick={(e) => { e.stopPropagation(); onOpenFindings() }}>
          Open findings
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
          <span className="absolute right-2 top-full z-10 mt-1 flex items-center gap-1 rounded-md border border-surface-border bg-surface-raised px-2 py-1 shadow-lg">
            <span className="text-2xs text-gray-300 mr-1">Remove?</span>
            <button
              className="rounded px-1.5 py-0.5 text-2xs font-medium step-remove-confirm"
              onClick={(e) => { e.stopPropagation(); onRemove(step.id) }}
            >
              Remove
            </button>
            <button
              className="rounded px-1.5 py-0.5 text-2xs font-medium text-gray-400 hover:text-gray-200 hover:bg-surface-overlay"
              onClick={(e) => {
                e.stopPropagation()
                // Back to the control that asked; this one is about to be removed.
                const asker = e.currentTarget.parentElement?.previousElementSibling
                onCancelRemove()
                if (asker instanceof HTMLElement) asker.focus()
              }}
            >
              Cancel
            </button>
          </span>
        )}
      </span>
    </div>
  )
}

/** The step's position, on the connector line. Every step shared one icon, so the number is the marker. */
function StepNumber({ index }: { index: number }) {
  return (
    <span className="mt-0.5 flex h-6 w-6 flex-none items-center justify-center rounded-full border border-surface-border bg-surface text-2xs font-semibold tabular-nums text-brand">
      {index + 1}
    </span>
  )
}

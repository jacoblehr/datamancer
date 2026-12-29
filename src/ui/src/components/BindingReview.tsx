import { useEffect, useRef } from 'react'
import { RUN_TRACKING_DESCRIPTION_ID } from '../views/workflow/RunTracking'
import type { ColumnMapping, InputBinding } from '../types'
import { missingColumnsSentence } from '../lib/errors'
import { ErrorText } from './ErrorText'

const UNMAPPED_SHOWN_MAX = 20

/**
 * The backend's problems in plain words: missing columns become one short
 * message, anything else is kept as it is.
 */
function plainProblems(binding: InputBinding, availableColumns: string[]): string[] {
  const problems = binding.problems ?? []
  const notMapped = (mapping: ColumnMapping) => `required column ${JSON.stringify(mapping.expectedName)} is not mapped`
  const missing = binding.columnMappings.filter((m) => m.missing && problems.some((p) => p.startsWith(notMapped(m))))
  if (missing.length === 0) return problems
  const others = problems.filter((p) => !missing.some((m) => p.startsWith(notMapped(m))))
  const taken = new Set(binding.columnMappings.map((m) => m.actualName))
  const free = availableColumns.filter((name) => !taken.has(name))
  const more = free.length - UNMAPPED_SHOWN_MAX
  const one = missing.length === 1
  return [
    `${missingColumnsSentence(missing.map((m) => m.expectedName))} ${one ? 'Choose the matching column' : 'Choose matches'}, or choose another input.`,
    ...(free.length ? [
      `Columns not used yet: ${free.slice(0, UNMAPPED_SHOWN_MAX).join(', ')}${more > 0 ? `, and ${more} more` : ''}.`,
      `To remember a different name, add it under Contract → ${one ? missing[0]!.expectedName : 'the column'} → Aliases.`,
    ] : []),
    ...others,
  ]
}

interface Props {
  binding: InputBinding
  inputLabel?: string
  datasetName?: string
  availableColumns?: string[]
  busy?: boolean
  runLocked?: boolean
  onUpdateMapping: (expectedName: string, actualName: string) => void
  onConfirm: () => void
  onCancel?: () => void
  onChooseInput?: () => void
}

/** A mapping that needs a person: missing, the wrong type, or matched by a guess. */
export function needsAttention(mapping: ColumnMapping): boolean {
  if (mapping.unused && mapping.missing) return false
  return Boolean(mapping.missing || mapping.typeMismatch || mapping.confidence < 0.9)
}

/**
 * Column review, shown before a run on new data whose columns don't line up
 * with the workflow's expectations. It leads with the columns that need a
 * decision; columns that matched exactly are folded into one line.
 */
export function BindingReview({ binding, inputLabel, datasetName, availableColumns = [], busy = false, runLocked = false, onUpdateMapping, onConfirm, onCancel, onChooseInput }: Props) {
  const blocked = binding.status === 'blocked'
  const attention = binding.columnMappings.filter(needsAttention)
  const unused = binding.columnMappings.filter((mapping) => mapping.unused)
  const matched = binding.columnMappings.filter((mapping) => !mapping.unused && !needsAttention(mapping))
  const title = blocked ? 'Columns need attention' : 'Check the column mapping'
  const problems = plainProblems(binding, availableColumns)
  const raw = (binding.problems ?? []).join('\n')
  // The run stopped here, so reading starts here. The heading, not a button:
  // a held Enter from Run must not confirm the mapping.
  const headingRef = useRef<HTMLHeadingElement>(null)
  useEffect(() => { headingRef.current?.focus() }, [])

  return (
    <div className="flex max-w-3xl flex-col gap-4 p-4">
      <div>
        <h2 ref={headingRef} tabIndex={-1} data-next-action="review" className="text-base font-semibold focus-visible:outline focus-visible:outline-2 focus-visible:outline-brand">{title}{inputLabel ? ` · ${inputLabel}` : ''}</h2>
        {datasetName && <p className="mt-0.5 break-all text-sm text-gray-200">Input: {datasetName}</p>}
        <p className="mt-0.5 text-xs text-gray-400">
          {blocked
            ? 'This run did not start.'
            : "Some of the new file's columns were matched by a guess. Confirm them, or pick the right column."}
        </p>
      </div>

      {problems.length > 0 && (
        <div role="alert" className="space-y-1 rounded-md border border-danger/30 bg-danger/10 px-3 py-2 text-xs text-danger [overflow-wrap:anywhere]">
          {problems.slice(0, -1).map((problem, index) => <p key={index}>{problem}</p>)}
          <p>{problems.join('\n') === raw ? problems.at(-1) : <ErrorText raw={raw} message={problems.at(-1)} />}</p>
        </div>
      )}

      {binding.driftWarnings && binding.driftWarnings.length > 0 && (
        <div className="space-y-1 rounded-md border border-warning/30 bg-warning/10 px-3 py-2 text-xs text-warning">
          <p className="font-semibold">Changed since earlier runs</p>
          {binding.driftWarnings.map((w, i) => <p key={i}>{w.message} ({w.column})</p>)}
        </div>
      )}

      {attention.length > 0 && <MappingTable mappings={attention} availableColumns={availableColumns} disabled={busy} onUpdate={onUpdateMapping} />}

      {matched.length > 0 && (
        <details className="text-xs text-gray-400" open={attention.length === 0}>
          <summary className="cursor-pointer">
            {matched.length} column{matched.length === 1 ? '' : 's'} matched{attention.length === 0 ? '' : ' exactly'}
          </summary>
          <div className="mt-2"><MappingTable mappings={matched} availableColumns={availableColumns} disabled={busy} onUpdate={onUpdateMapping} /></div>
        </details>
      )}

      {unused.length > 0 && (
        <details className="text-xs text-gray-400">
          <summary className="cursor-pointer [overflow-wrap:anywhere]">
            Not used by this workflow: {unused.map((mapping) => mapping.expectedName).join(', ')}
          </summary>
          <div className="mt-2"><MappingTable mappings={unused} availableColumns={availableColumns} disabled={busy} onUpdate={onUpdateMapping} /></div>
        </details>
      )}

      <div className="flex flex-wrap justify-end gap-2 pt-2">
        {onChooseInput && blocked && (
          <button type="button" className="btn-primary mr-auto" onClick={onChooseInput} disabled={busy}>
            Choose another input
          </button>
        )}
        {onCancel && (
          <button type="button" className="btn-secondary" onClick={onCancel} disabled={busy}>
            Cancel
          </button>
        )}
        {/* A blocked binding has nothing to confirm: no disabled button posing as a message. */}
        {!blocked && (
          <button type="button" className="btn-primary aria-disabled:opacity-60" aria-disabled={busy || runLocked}
            aria-describedby={runLocked ? RUN_TRACKING_DESCRIPTION_ID : undefined} onClick={() => { if (!busy && !runLocked) onConfirm() }}>
            {busy ? 'Validating…' : inputLabel ? 'Confirm mapping' : 'Confirm and run'}
          </button>
        )}
      </div>
    </div>
  )
}

function MappingTable({ mappings, availableColumns, disabled, onUpdate }: {
  mappings: ColumnMapping[]
  availableColumns: string[]
  disabled: boolean
  onUpdate: (exp: string, act: string) => void
}) {
  return (
    <table className="w-full text-sm">
      <thead>
        <tr className="border-b border-surface-border text-xs text-gray-400">
          <th className="pb-2 text-left font-medium">Workflow expects</th>
          <th className="pb-2 text-left font-medium">Column in this file</th>
          <th className="pb-2 text-left font-medium">Status</th>
        </tr>
      </thead>
      <tbody>
        {mappings.map((m) => <MappingRow key={m.expectedName} mapping={m} availableColumns={availableColumns} disabled={disabled} onUpdate={onUpdate} />)}
      </tbody>
    </table>
  )
}

function MappingRow({ mapping, availableColumns, disabled, onUpdate }: {
  mapping: ColumnMapping
  availableColumns: string[]
  disabled: boolean
  onUpdate: (exp: string, act: string) => void
}) {
  return (
    <tr className="border-b border-surface-border/40">
      <td className="py-2 pr-4 font-mono text-xs text-gray-200 [overflow-wrap:anywhere]">
        {mapping.expectedName}
        {mapping.missing && !!mapping.usedBy?.length && <span className="block font-sans text-gray-400">used by {mapping.usedBy.join(', ')}</span>}
      </td>
      <td className="py-2 pr-4">
        <select
          className="field-input-mono"
          aria-label={`Source for ${mapping.expectedName}`}
          value={mapping.actualName}
          disabled={disabled}
          onChange={(e) => onUpdate(mapping.expectedName, e.target.value)}
        >
          <option value="">(not mapped)</option>
          {availableColumns.map((name) => <option key={name} value={name}>{name}</option>)}
        </select>
      </td>
      <td className="py-2 text-xs">
        <MappingStatus mapping={mapping} />
      </td>
    </tr>
  )
}

function MappingStatus({ mapping }: { mapping: ColumnMapping }) {
  if (mapping.unused && mapping.missing) return <span className="text-gray-400">Not in this file</span>
  if (mapping.missing) return <span className="badge-error">Not in this file</span>
  if (mapping.typeMismatch) return <span className="badge-warning">Different type</span>
  if (mapping.confidence < 0.9) return <span className="badge-warning">Guessed ({Math.round(mapping.confidence * 100)}% sure)</span>
  return <span className="text-success">Matched</span>
}

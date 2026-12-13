import clsx from 'clsx'
import type { ColumnMapping, InputBinding } from '../types'

interface Props {
  binding: InputBinding
  inputLabel?: string
  datasetName?: string
  availableColumns?: string[]
  busy?: boolean
  onUpdateMapping: (expectedName: string, actualName: string) => void
  onConfirm: () => void
  onCancel?: () => void
  onChooseInput?: () => void
}

/**
 * Binding review table — shown before re-running a workflow on new data.
 * Displays each expected column, its matched actual column, confidence, and any mismatch.
 */
export function BindingReview({ binding, inputLabel, datasetName, availableColumns = [], busy = false, onUpdateMapping, onConfirm, onCancel, onChooseInput }: Props) {
  const blocked = binding.status === 'blocked'
  const canConfirm = !blocked && !busy

  return (
    <div className="p-4 flex flex-col gap-4">
      <div className="flex items-center justify-between">
        <div>
          <h2 className="text-base font-semibold">Schema Binding{inputLabel ? ` · ${inputLabel}` : ''}</h2>
          {datasetName && <p className="mt-0.5 break-all text-sm text-gray-200">Input: {datasetName}</p>}
          <p className="mt-0.5 text-xs text-gray-400">
            {blocked
              ? 'This run did not start. Review the problems below. Map an equivalent column if one exists, or select or import a replacement input.'
              : "Review how the new file's columns map to this workflow's expected schema."}
          </p>
        </div>
        <BindingStatusBadge status={binding.status} confidence={binding.confidence} />
      </div>

      {binding.driftWarnings && binding.driftWarnings.length > 0 && (
        <div className="bg-warning/10 border border-warning/30 rounded-md px-3 py-2 text-xs text-warning space-y-1">
          <p className="font-semibold">Drift detected</p>
          {binding.driftWarnings.map((w, i) => (
            <p key={i}>• {w.message} ({w.column})</p>
          ))}
        </div>
      )}

      {binding.problems && binding.problems.length > 0 && (
        <div role="alert" className="bg-danger/10 border border-danger/30 rounded-md px-3 py-2 text-xs text-danger space-y-1">
          {binding.problems.map((problem, index) => <p key={index}>{problem}</p>)}
        </div>
      )}

      <table className="w-full text-sm">
        <thead>
          <tr className="text-xs text-gray-500 border-b border-surface-border">
            <th className="text-left pb-2 font-medium">Expected column</th>
            <th className="text-left pb-2 font-medium">Mapped to</th>
            <th className="text-left pb-2 font-medium">Confidence</th>
            <th className="text-left pb-2 font-medium">Status</th>
          </tr>
        </thead>
        <tbody>
          {binding.columnMappings.map((m) => (
            <MappingRow key={m.expectedName} mapping={m} availableColumns={availableColumns} disabled={busy} onUpdate={onUpdateMapping} />
          ))}
        </tbody>
      </table>

      <div className="flex flex-wrap justify-end gap-2 pt-2">
        {onChooseInput && blocked && (
          <button type="button" className="btn-secondary mr-auto" onClick={onChooseInput} disabled={busy}>
            Choose another input
          </button>
        )}
        {onCancel && (
          <button className="btn-secondary" onClick={onCancel} disabled={busy}>
            Cancel
          </button>
        )}
        <button
          className={`btn-primary ${!canConfirm ? 'opacity-50 cursor-not-allowed' : ''}`}
          disabled={!canConfirm}
          onClick={onConfirm}
        >
          {busy ? 'Validating…' : canConfirm ? (inputLabel ? 'Validate mapping' : 'Validate & Run') : 'Resolve schema problems first'}
        </button>
      </div>
    </div>
  )
}

function MappingRow({
  mapping,
  availableColumns,
  disabled,
  onUpdate,
}: {
  mapping: ColumnMapping
  availableColumns: string[]
  disabled: boolean
  onUpdate: (exp: string, act: string) => void
}) {
  return (
    <tr className="border-b border-surface-border/40">
      <td className="py-2 pr-4 font-mono text-xs text-gray-200">{mapping.expectedName}</td>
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
      <td className="py-2 pr-4">
        <ConfidenceBar value={mapping.confidence} />
      </td>
      <td className="py-2">
        {mapping.missing ? (
          <span className="badge-error">missing</span>
        ) : mapping.typeMismatch ? (
          <span className="badge-warning">type mismatch</span>
        ) : mapping.confidence >= 0.9 ? (
          <span className="badge-success">✓</span>
        ) : (
          <span className="badge-warning">review</span>
        )}
      </td>
    </tr>
  )
}

function ConfidenceBar({ value }: { value: number }) {
  const pct = Math.round(value * 100)
  const color =
    pct >= 90 ? 'bg-success' : pct >= 60 ? 'bg-warning' : 'bg-danger'
  return (
    <div className="flex items-center gap-2">
      <div className="flex-1 h-1.5 bg-surface-border rounded-full overflow-hidden">
        <div className={clsx('h-full rounded-full', color)} style={{ width: `${pct}%` }} />
      </div>
      <span className="text-2xs text-gray-400 w-8 text-right">{pct}%</span>
    </div>
  )
}

function BindingStatusBadge({
  status,
  confidence,
}: {
  status: InputBinding['status']
  confidence: number
}) {
  if (status === 'ready') return <span className="badge-success">Ready ({Math.round(confidence * 100)}%)</span>
  if (status === 'needs_review') return <span className="badge-warning">Needs review</span>
  return <span className="badge-error">Blocked</span>
}

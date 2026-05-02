import { useState } from 'react'
import { transformApi } from '../api/transform'
import { useDatasetStore } from '../store/datasetStore'
import type { WorkflowStep, TransformSpec, TransformOp, DiffResult } from '../types'

interface Props {
  datasetId: string
  step: WorkflowStep
}

const ALL_OPS: TransformOp[] = [
  'trim', 'lowercase', 'uppercase', 'titlecase', 'parse_date', 'parse_number',
  'parse_currency', 'parse_json', 'parse_boolean', 'extract_domain', 'extract_regex',
  'split', 'replace', 'map_enum', 'fill_null', 'validate_email', 'validate_url',
  'validate_regex', 'derived',
]

/**
 * Transform editor — column picker, op selector, params form, live preview, commit.
 */
export function TransformView({ datasetId, step }: Props) {
  const { registerDataset } = useDatasetStore()
  const [column, setColumn] = useState((step.config?.column as string) ?? '')
  const [op, setOp] = useState<TransformOp>((step.config?.op as TransformOp) ?? 'trim')
  const [params, setParams] = useState<Record<string, string>>({})
  const [outputColumn, setOutputColumn] = useState((step.config?.outputColumn as string) ?? '')
  const [preview, setPreview] = useState<DiffResult | null>(null)
  const [previewLoading, setPreviewLoading] = useState(false)
  const [committing, setCommitting] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [committed, setCommitted] = useState(false)

  const spec: TransformSpec = {
    column,
    op,
    params: buildParams(op, params),
    outputColumn: outputColumn || undefined,
  }
  const canPreview = op === 'derived'
    ? Boolean(params.expression?.trim() && outputColumn.trim())
    : Boolean(column.trim())

  function updateParam(key: string, value: string) {
    setParams((p) => ({ ...p, [key]: value }))
    setPreview(null)
    setCommitted(false)
  }

  async function handlePreview() {
    if (!canPreview) return
    setPreviewLoading(true)
    setError(null)
    try {
      const result = await transformApi.preview(datasetId, spec, 50)
      setPreview(result)
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err))
    } finally {
      setPreviewLoading(false)
    }
  }

  async function handleCommit() {
    if (!canPreview) return
    setCommitting(true)
    setError(null)
    try {
      const dataset = await transformApi.commit(datasetId, spec, step.id)
      registerDataset(dataset)
      setCommitted(true)
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err))
    } finally {
      setCommitting(false)
    }
  }

  return (
    <div className="flex h-full overflow-hidden">
      {/* Config panel */}
      <div className="w-72 flex-shrink-0 border-r border-surface-border overflow-y-auto p-4 space-y-4">
        <h2 className="text-sm font-semibold text-gray-100">Transform</h2>

        <Field label="Column">
          <input
            className="bg-surface-overlay border border-surface-border rounded px-2 py-1 text-xs text-gray-200 w-full font-mono"
            value={column}
            onChange={(e) => { setColumn(e.target.value); setPreview(null); setCommitted(false) }}
            placeholder={op === 'derived' ? 'optional for derived columns' : 'column name'}
          />
        </Field>

        <Field label="Operation">
          <select
            className="bg-surface-overlay border border-surface-border rounded px-2 py-1 text-xs text-gray-200 w-full"
            value={op}
            onChange={(e) => { setOp(e.target.value as TransformOp); setPreview(null); setCommitted(false) }}
          >
            {ALL_OPS.map((o) => (
              <option key={o} value={o}>{o}</option>
            ))}
          </select>
        </Field>

        {needsParam(op, 'pattern') && (
          <Field label="Pattern">
            <input
              className="bg-surface-overlay border border-surface-border rounded px-2 py-1 text-xs text-gray-200 w-full font-mono"
              value={params.pattern ?? ''}
              onChange={(e) => updateParam('pattern', e.target.value)}
            />
          </Field>
        )}

        {needsParam(op, 'format') && (
          <Field label="Format">
            <input
              className="bg-surface-overlay border border-surface-border rounded px-2 py-1 text-xs text-gray-200 w-full font-mono"
              value={params.format ?? ''}
              onChange={(e) => updateParam('format', e.target.value)}
              placeholder="e.g. 2006-01-02"
            />
          </Field>
        )}

        {op === 'replace' && <>
          <Field label="Find">
            <input
              className="bg-surface-overlay border border-surface-border rounded px-2 py-1 text-xs text-gray-200 w-full"
              value={params.from ?? ''}
              onChange={(e) => updateParam('from', e.target.value)}
            />
          </Field>
          <Field label="Replace with">
            <input
              className="bg-surface-overlay border border-surface-border rounded px-2 py-1 text-xs text-gray-200 w-full"
              value={params.to ?? ''}
              onChange={(e) => updateParam('to', e.target.value)}
            />
          </Field>
        </>}

        {op === 'split' && <>
          <Field label="Separator">
            <input
              className="bg-surface-overlay border border-surface-border rounded px-2 py-1 text-xs text-gray-200 w-full"
              value={params.sep ?? ''}
              onChange={(e) => updateParam('sep', e.target.value)}
              placeholder=","
            />
          </Field>
          <Field label="Index">
            <input
              className="bg-surface-overlay border border-surface-border rounded px-2 py-1 text-xs text-gray-200 w-full"
              value={params.index ?? ''}
              onChange={(e) => updateParam('index', e.target.value)}
              placeholder="0"
            />
          </Field>
        </>}

        {op === 'derived' && (
          <Field label="Expression">
            <input
              className="bg-surface-overlay border border-surface-border rounded px-2 py-1 text-xs text-gray-200 w-full font-mono"
              value={params.expression ?? ''}
              onChange={(e) => updateParam('expression', e.target.value)}
              placeholder="lower(email)"
            />
          </Field>
        )}

        {op === 'fill_null' && (
          <Field label="Fill value">
            <input
              className="bg-surface-overlay border border-surface-border rounded px-2 py-1 text-xs text-gray-200 w-full"
              value={params.value ?? ''}
              onChange={(e) => updateParam('value', e.target.value)}
            />
          </Field>
        )}

        <Field label="Output column (optional)">
          <input
            className="bg-surface-overlay border border-surface-border rounded px-2 py-1 text-xs text-gray-200 w-full font-mono"
            value={outputColumn}
            onChange={(e) => { setOutputColumn(e.target.value); setPreview(null); setCommitted(false) }}
            placeholder="leave blank to replace"
          />
        </Field>

        {error && <p className="text-danger text-xs">{error}</p>}

        <div className="flex gap-2 pt-2">
          <button
            className="btn-ghost text-xs flex-1"
            disabled={!canPreview || previewLoading}
            onClick={handlePreview}
          >
            {previewLoading ? 'Loading…' : 'Preview'}
          </button>
          <button
            className="btn-primary text-xs flex-1"
            disabled={!canPreview || !preview || committing || committed}
            onClick={handleCommit}
          >
            {committed ? '✓ Committed' : committing ? 'Committing…' : 'Commit'}
          </button>
        </div>
      </div>

      {/* Preview diff */}
      <div className="flex-1 overflow-y-auto p-4">
        {preview ? (
          <>
            <div className="flex gap-6 text-xs text-gray-400 mb-4">
              <span>Total: <strong className="text-gray-200">{preview.summary.totalRows}</strong></span>
              <span>Changed: <strong className="text-warning">{preview.summary.changedRows}</strong></span>
              <span>Added rows: <strong className="text-success">{preview.summary.addedRows}</strong></span>
            </div>
            <DiffTable diff={preview} column={column} outputCol={outputColumn || column} />
          </>
        ) : (
          <div className="flex items-center justify-center h-full text-gray-500 text-sm">
            Configure a transform and click Preview
          </div>
        )}
      </div>
    </div>
  )
}

function DiffTable({ diff, column, outputCol }: { diff: DiffResult; column: string; outputCol: string }) {
  const beforeRows = diff.before.rows ?? []
  const afterRows = diff.after.rows ?? []
  return (
    <table className="w-full text-xs font-mono">
      <thead>
        <tr className="border-b border-surface-border text-gray-400">
          <th className="text-left pb-2 pr-4">{column} (before)</th>
          <th className="text-left pb-2">{outputCol} (after)</th>
        </tr>
      </thead>
      <tbody>
        {beforeRows.map((beforeRow, i) => {
          const afterRow = afterRows[i] ?? {}
          const before = String(beforeRow[column] ?? '')
          const after = String(afterRow[outputCol] ?? '')
          const changed = before !== after
          return (
            <tr key={i} className={changed ? 'bg-warning/5' : ''}>
              <td className="py-1 pr-4 text-gray-400">{before || <em className="text-gray-600">null</em>}</td>
              <td className={`py-1 ${changed ? 'text-success' : 'text-gray-300'}`}>
                {after || <em className="text-gray-600">null</em>}
              </td>
            </tr>
          )
        })}
      </tbody>
    </table>
  )
}

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div>
      <label className="text-2xs text-gray-500 uppercase tracking-wide block mb-1">{label}</label>
      {children}
    </div>
  )
}

function needsParam(op: TransformOp, param: string): boolean {
  const paramMap: Record<string, string[]> = {
    extract_regex: ['pattern'],
    validate_regex: ['pattern'],
    parse_date: ['format'],
  }
  return paramMap[op]?.includes(param) ?? false
}

function buildParams(op: TransformOp, params: Record<string, string>): Record<string, unknown> | undefined {
  const out: Record<string, unknown> = {}
  for (const [key, value] of Object.entries(params)) {
    if (value !== '') out[key] = value
  }
  if (op === 'split' && typeof out.index === 'string') {
    const parsed = Number(out.index)
    if (Number.isFinite(parsed)) out.index = parsed
  }
  return Object.keys(out).length ? out : undefined
}

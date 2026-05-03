import { useRef, useState } from 'react'
import { Loader2, X } from 'lucide-react'
import type { NodeType, RuntimeKind } from '../types'
import { graphApi } from '../api/graph'

// ── Node type catalogue ───────────────────────────────────────────────────────

interface NodeTypeMeta {
  value: NodeType
  label: string
  runtime: RuntimeKind
  description: string
}

const NODE_TYPE_CATALOGUE: NodeTypeMeta[] = [
  { value: 'import', label: 'Import', runtime: 'dsl', description: 'Load data from a source' },
  { value: 'excel_import', label: 'Excel Import', runtime: 'excel', description: 'Read from an Excel workbook' },
  { value: 'transform', label: 'Transform', runtime: 'duckdb', description: 'SQL or column transforms' },
  { value: 'derived_column', label: 'Derived Column', runtime: 'duckdb', description: 'Compute a new column from existing ones' },
  { value: 'analysis', label: 'Analysis', runtime: 'duckdb', description: 'Aggregate, group, or analyse data' },
  { value: 'visual', label: 'Visual / Chart', runtime: 'chart', description: 'Render a chart for the output' },
  { value: 'diff', label: 'Diff', runtime: 'duckdb', description: 'Compare two datasets' },
  { value: 'script', label: 'Script (Deno)', runtime: 'deno', description: 'Run a custom Deno script' },
  { value: 'script_typescript', label: 'TypeScript Script', runtime: 'deno', description: 'Typed TypeScript transform with IDE support' },
  { value: 'http', label: 'HTTP Request', runtime: 'http', description: 'Fetch data or call a remote endpoint' },
  { value: 'export', label: 'Export', runtime: 'export', description: 'Write results to a file or destination' },
  { value: 'binding', label: 'Binding', runtime: 'dsl', description: 'Reconcile a schema to an input contract' },
]

// ── AddNodeDialog ─────────────────────────────────────────────────────────────

interface Props {
  open: boolean
  workflowId: string
  onClose: () => void
  onCreated: () => void
}

/**
 * Modal dialog for adding a new compute node to the workflow graph.
 */
export function AddNodeDialog({ open, workflowId, onClose, onCreated }: Props) {
  const [name, setName] = useState('')
  const [nodeType, setNodeType] = useState<NodeType>('transform')
  const [creating, setCreating] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const nameRef = useRef<HTMLInputElement>(null)

  if (!open) return null

  const selectedMeta = NODE_TYPE_CATALOGUE.find((t) => t.value === nodeType) ?? NODE_TYPE_CATALOGUE[0]
  const canCreate = name.trim().length > 0 && !creating

  async function handleCreate() {
    if (!canCreate) return
    setCreating(true)
    setError(null)
    try {
      await graphApi.createNode(workflowId, {
        type: nodeType,
        name: name.trim(),
        runtime: selectedMeta.runtime,
      })
      setName('')
      setNodeType('transform')
      onCreated()
      onClose()
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e))
    } finally {
      setCreating(false)
    }
  }

  function handleKeyDown(e: React.KeyboardEvent) {
    if (e.key === 'Enter') void handleCreate()
    if (e.key === 'Escape') onClose()
  }

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/55 px-4 backdrop-blur-sm"
      onClick={(e) => { if (e.target === e.currentTarget) onClose() }}
    >
      <div className="panel w-full max-w-sm shadow-2xl shadow-black/40 overflow-hidden">
        {/* Header */}
        <div className="flex items-center gap-3 border-b border-surface-border px-4 py-3">
          <div className="min-w-0 flex-1">
            <h2 className="text-sm font-semibold text-gray-100">Add node</h2>
            <p className="text-2xs text-gray-600">Create a new compute node in this workflow.</p>
          </div>
          <button
            type="button"
            className="icon-btn h-7 w-7 flex-none"
            onClick={onClose}
            aria-label="Close dialog"
          >
            <X size={14} aria-hidden />
          </button>
        </div>

        {/* Body */}
        <div className="px-4 py-4 space-y-4" onKeyDown={handleKeyDown}>
          {/* Name */}
          <div>
            <label className="mb-1.5 block text-2xs font-semibold uppercase text-gray-500">
              Name
            </label>
            <input
              ref={nameRef}
              type="text"
              value={name}
              onChange={(e) => setName(e.target.value)}
              className="w-full bg-black/40 border border-white/10 rounded px-2 py-1.5 text-sm text-gray-200 focus:outline-none focus:border-brand/60"
              placeholder="e.g. Normalize emails"
              autoFocus
            />
          </div>

          {/* Type selector */}
          <div>
            <label className="mb-1.5 block text-2xs font-semibold uppercase text-gray-500">
              Type
            </label>
            <select
              value={nodeType}
              onChange={(e) => setNodeType(e.target.value as NodeType)}
              className="w-full bg-black/40 border border-white/10 rounded px-2 py-1.5 text-sm text-gray-200 focus:outline-none focus:border-brand/60"
            >
              {NODE_TYPE_CATALOGUE.map((t) => (
                <option key={t.value} value={t.value}>
                  {t.label}
                </option>
              ))}
            </select>
            {selectedMeta.description && (
              <p className="mt-1 text-2xs text-gray-600">{selectedMeta.description}</p>
            )}
          </div>

          {/* Runtime (read-only, auto-determined) */}
          <div className="flex items-center gap-2">
            <span className="text-2xs text-gray-600">Runtime:</span>
            <span className="text-2xs font-mono text-gray-400 bg-white/5 border border-white/10 rounded px-1.5 py-0.5">
              {selectedMeta.runtime}
            </span>
          </div>

          {error && (
            <p className="text-2xs text-danger bg-danger/10 rounded px-2 py-1.5">{error}</p>
          )}

          {/* Actions */}
          <div className="flex gap-2 pt-1">
            <button
              type="button"
              onClick={onClose}
              className="btn-ghost flex-1 text-xs"
            >
              Cancel
            </button>
            <button
              type="button"
              onClick={handleCreate}
              disabled={!canCreate}
              className="btn-primary flex-1 text-xs"
            >
              {creating && <Loader2 className="w-3.5 h-3.5 animate-spin" />}
              Create node
            </button>
          </div>
        </div>
      </div>
    </div>
  )
}

import { useCallback, useEffect, useRef, useState } from 'react'
import clsx from 'clsx'
import {
  AlertCircle,
  CheckCircle2,
  Loader2,
  Play,
  Plus,
  Trash2,
  X,
} from 'lucide-react'
import type { ComputeNode, ExecutionResult, NodeState, ValidationResult, WorkflowGraph } from '../types'
import { graphApi } from '../api/graph'
import { ScriptNodeEditor } from './ScriptNodeEditor'
import { createRequestTracker } from './requestTracking'

// ── NodeDetailPanel ───────────────────────────────────────────────────────────

interface Props {
  node: ComputeNode
  graph: WorkflowGraph
  onGraphChange: () => void
  onDeleted?: () => void
}

/**
 * Full detail panel for a selected compute node. Shows state, actions
 * (validate/preview/execute/delete), spec editor, and edge management.
 */
export function NodeDetailPanel({ node, graph, onGraphChange, onDeleted }: Props) {
  const [validating, setValidating] = useState(false)
  const [validation, setValidation] = useState<ValidationResult | null>(null)
  const [previewing, setPreviewing] = useState(false)
  const [previewRows, setPreviewRows] = useState<unknown[] | null>(null)
  const [previewCols, setPreviewCols] = useState<string[]>([])
  const [executing, setExecuting] = useState(false)
  const [execResult, setExecResult] = useState<ExecutionResult | null>(null)
  const [specJson, setSpecJson] = useState<string>(() => safeStringify(node.specJson))
  const [specSaving, setSpecSaving] = useState(false)
  const [specError, setSpecError] = useState<string | null>(null)
  const [confirmDelete, setConfirmDelete] = useState(false)
  const [deleting, setDeleting] = useState(false)

  // Edge add form
  const [addEdgeMode, setAddEdgeMode] = useState<'upstream' | 'downstream' | null>(null)
  const [edgeTarget, setEdgeTarget] = useState('')
  const [edgeAdding, setEdgeAdding] = useState(false)
  const validationTrackerRef = useRef(createRequestTracker())
  const previewTrackerRef = useRef(createRequestTracker())
  const executionTrackerRef = useRef(createRequestTracker())

  // Reset per-node state when the selected node changes.
  useEffect(() => {
    validationTrackerRef.current.invalidate()
    previewTrackerRef.current.invalidate()
    executionTrackerRef.current.invalidate()
    setValidating(false)
    setValidation(null)
    setPreviewing(false)
    setExecResult(null)
    setExecuting(false)
    setPreviewRows(null)
    setPreviewCols([])
    setSpecJson(safeStringify(node.specJson))
    setSpecError(null)
    setConfirmDelete(false)
    setAddEdgeMode(null)
    setEdgeTarget('')
  }, [node.id])

  // Edge adjacency
  const upstreamIds = graph.edges.filter((e) => e.toNodeId === node.id).map((e) => e.fromNodeId)
  const downstreamIds = graph.edges.filter((e) => e.fromNodeId === node.id).map((e) => e.toNodeId)
  const nodeMap = new Map<string, ComputeNode>(graph.nodes.map((n) => [n.id, n]))

  const candidateUpstream = graph.nodes.filter(
    (n) => n.id !== node.id && !upstreamIds.includes(n.id),
  )
  const candidateDownstream = graph.nodes.filter(
    (n) => n.id !== node.id && !downstreamIds.includes(n.id),
  )

  // ── Actions ────────────────────────────────────────────────────────────────

  const handleValidate = useCallback(async () => {
    const requestToken = validationTrackerRef.current.begin()
    setValidating(true)
    setValidation(null)
    setExecResult(null)
    try {
      const r = await graphApi.validateNode(node.id)
      if (!validationTrackerRef.current.isCurrent(requestToken)) return
      setValidation(r)
    } catch (e) {
      if (!validationTrackerRef.current.isCurrent(requestToken)) return
      setValidation({ valid: false, errors: [String(e)] })
    } finally {
      if (validationTrackerRef.current.isCurrent(requestToken)) {
        setValidating(false)
      }
    }
  }, [node.id])

  const handlePreview = useCallback(async () => {
    const requestToken = previewTrackerRef.current.begin()
    setPreviewing(true)
    setPreviewRows(null)
    setExecResult(null)
    try {
      const r = await graphApi.previewNode(node.id)
      if (!previewTrackerRef.current.isCurrent(requestToken)) return
      setPreviewRows(r.rows)
      setPreviewCols(r.columns)
    } catch (e) {
      if (!previewTrackerRef.current.isCurrent(requestToken)) return
      setValidation({ valid: false, errors: [`Preview failed: ${String(e)}`] })
    } finally {
      if (previewTrackerRef.current.isCurrent(requestToken)) {
        setPreviewing(false)
      }
    }
  }, [node.id])

  const handleExecute = useCallback(async () => {
    const requestToken = executionTrackerRef.current.begin()
    setExecuting(true)
    setExecResult(null)
    setPreviewRows(null)
    try {
      const runId = crypto.randomUUID()
      const r = await graphApi.executeNode(node.id, runId)
      if (!executionTrackerRef.current.isCurrent(requestToken)) return
      setExecResult(r)
      onGraphChange()
    } catch (e) {
      if (!executionTrackerRef.current.isCurrent(requestToken)) return
      setExecResult({ success: false, error: { code: 'execute_error', message: String(e) } })
    } finally {
      if (executionTrackerRef.current.isCurrent(requestToken)) {
        setExecuting(false)
      }
    }
  }, [node.id, onGraphChange])

  const handleSaveSpec = useCallback(async () => {
    setSpecSaving(true)
    setSpecError(null)
    try {
      const parsed: unknown = JSON.parse(specJson)
      await graphApi.patchNode(node.id, { specJson: parsed })
      onGraphChange()
    } catch (e) {
      setSpecError(e instanceof Error ? e.message : String(e))
    } finally {
      setSpecSaving(false)
    }
  }, [node.id, specJson, onGraphChange])

  const handleDelete = useCallback(async () => {
    if (!confirmDelete) {
      setConfirmDelete(true)
      return
    }
    setDeleting(true)
    try {
      await graphApi.deleteNode(node.id)
      onDeleted?.()
      onGraphChange()
    } finally {
      setDeleting(false)
      setConfirmDelete(false)
    }
  }, [node.id, confirmDelete, onDeleted, onGraphChange])

  const handleRemoveEdge = useCallback(
    async (fromId: string, toId: string) => {
      await graphApi.deleteEdge(fromId, toId)
      onGraphChange()
    },
    [onGraphChange],
  )

  const handleAddEdge = useCallback(async () => {
    if (!edgeTarget) return
    setEdgeAdding(true)
    try {
      if (addEdgeMode === 'upstream') {
        await graphApi.createEdge(node.workflowId, { fromNodeId: edgeTarget, toNodeId: node.id })
      } else {
        await graphApi.createEdge(node.workflowId, { fromNodeId: node.id, toNodeId: edgeTarget })
      }
      onGraphChange()
      setAddEdgeMode(null)
      setEdgeTarget('')
    } finally {
      setEdgeAdding(false)
    }
  }, [node.id, node.workflowId, addEdgeMode, edgeTarget, onGraphChange])

  // ── Render ─────────────────────────────────────────────────────────────────

  return (
    <div className="flex flex-col h-full overflow-auto p-4 gap-4">
      {/* Node header */}
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <p className="text-sm font-semibold text-white truncate">{node.name}</p>
          <div className="flex gap-1.5 mt-1.5 flex-wrap">
            <span className="text-2xs bg-white/10 text-gray-300 rounded px-1.5 py-0.5 font-mono">
              {node.type}
            </span>
            <span className="text-2xs bg-white/10 text-gray-400 rounded px-1.5 py-0.5 font-mono">
              {node.runtime}
            </span>
            <span className={clsx('text-2xs rounded px-1.5 py-0.5 font-mono', stateClass(node.state))}>
              {node.state}
            </span>
          </div>
        </div>

        {/* Action toolbar */}
        <div className="flex items-center gap-1.5 shrink-0 flex-wrap justify-end">
          <ActionButton
            onClick={handleValidate}
            loading={validating}
            icon={<CheckCircle2 className="w-3.5 h-3.5" />}
            label="Validate"
          />
          <ActionButton
            onClick={handlePreview}
            loading={previewing}
            icon={<Play className="w-3.5 h-3.5" />}
            label="Preview"
          />
          <ActionButton
            onClick={handleExecute}
            loading={executing}
            icon={<Play className="w-3.5 h-3.5" />}
            label="Execute"
            variant="primary"
          />
          <button
            type="button"
            onClick={handleDelete}
            disabled={deleting}
            className="flex items-center gap-1 text-xs px-2.5 py-1 rounded bg-danger/20 text-danger hover:bg-danger/30 disabled:opacity-50 transition-colors"
          >
            {deleting ? (
              <Loader2 className="w-3.5 h-3.5 animate-spin" />
            ) : (
              <Trash2 className="w-3.5 h-3.5" />
            )}
            {confirmDelete ? 'Confirm?' : 'Delete'}
          </button>
        </div>
      </div>

      {/* Validation result banner */}
      {validation && (
        <StatusBanner
          success={validation.valid}
          messages={validation.valid ? ['Spec is valid.'] : (validation.errors ?? [])}
        />
      )}

      {/* Execution result banner */}
      {execResult && (
        <StatusBanner
          success={execResult.success}
          messages={
            execResult.success
              ? ['Node executed successfully.']
              : [execResult.error?.message ?? 'Execution failed.']
          }
        />
      )}

      {/* Preview results table */}
      {previewRows !== null && (
        <section>
          <p className="text-2xs font-semibold text-gray-500 uppercase tracking-wider mb-2">
            Preview
          </p>
          <PreviewTable cols={previewCols} rows={previewRows} />
        </section>
      )}

      {/* Spec editor */}
      <section>
        <p className="text-2xs font-semibold text-gray-500 uppercase tracking-wider mb-2">Spec</p>
        {node.type === 'script_typescript' ? (
          <ScriptNodeEditor node={node} onSave={onGraphChange} />
        ) : (
          <div className="flex flex-col gap-2">
            <textarea
              value={specJson}
              onChange={(e) => setSpecJson(e.target.value)}
              className="h-40 bg-black/40 border border-white/10 rounded p-3 text-sm text-gray-200 font-mono resize-y focus:outline-none focus:border-brand/60"
              spellCheck={false}
              placeholder="{}"
            />
            {specError && <p className="text-2xs text-danger">{specError}</p>}
            <div className="flex justify-end">
              <button
                type="button"
                onClick={handleSaveSpec}
                disabled={specSaving}
                className="flex items-center gap-1.5 text-xs px-2.5 py-1 rounded bg-brand text-gray-950 hover:bg-brand-hover disabled:opacity-50 transition-colors"
              >
                {specSaving && <Loader2 className="w-3 h-3 animate-spin" />}
                Save spec
              </button>
            </div>
          </div>
        )}
      </section>

      {/* Edge / dependency management */}
      <section>
        <p className="text-2xs font-semibold text-gray-500 uppercase tracking-wider mb-2">
          Dependencies
        </p>

        <EdgeSection
          label="Upstream (inputs)"
          nodeIds={upstreamIds}
          nodeMap={nodeMap}
          onRemove={(fromId) => handleRemoveEdge(fromId, node.id)}
          onAddClick={() => {
            setAddEdgeMode('upstream')
            setEdgeTarget('')
          }}
          showAddButton={addEdgeMode !== 'upstream' && candidateUpstream.length > 0}
        />

        <EdgeSection
          label="Downstream (outputs)"
          nodeIds={downstreamIds}
          nodeMap={nodeMap}
          onRemove={(toId) => handleRemoveEdge(node.id, toId)}
          onAddClick={() => {
            setAddEdgeMode('downstream')
            setEdgeTarget('')
          }}
          showAddButton={addEdgeMode !== 'downstream' && candidateDownstream.length > 0}
        />

        {addEdgeMode && (
          <div className="flex gap-2 mt-2 items-center">
            <select
              value={edgeTarget}
              onChange={(e) => setEdgeTarget(e.target.value)}
              className="flex-1 bg-black/40 border border-white/10 rounded px-2 py-1 text-sm text-gray-200 focus:outline-none focus:border-brand/60"
            >
              <option value="">
                Select {addEdgeMode === 'upstream' ? 'input' : 'output'} node…
              </option>
              {(addEdgeMode === 'upstream' ? candidateUpstream : candidateDownstream).map((n) => (
                <option key={n.id} value={n.id}>
                  {n.name} ({n.type})
                </option>
              ))}
            </select>
            <button
              type="button"
              onClick={handleAddEdge}
              disabled={!edgeTarget || edgeAdding}
              className="flex items-center gap-1 text-xs px-2.5 py-1 rounded bg-brand text-gray-950 hover:bg-brand-hover disabled:opacity-50 transition-colors"
            >
              {edgeAdding ? <Loader2 className="w-3 h-3 animate-spin" /> : <Plus className="w-3 h-3" />}
              Add
            </button>
            <button
              type="button"
              onClick={() => setAddEdgeMode(null)}
              className="icon-btn h-7 w-7 flex-none"
              aria-label="Cancel add edge"
            >
              <X className="w-3.5 h-3.5" />
            </button>
          </div>
        )}
      </section>
    </div>
  )
}

// ── Sub-components ────────────────────────────────────────────────────────────

interface ActionButtonProps {
  onClick: () => void
  loading: boolean
  icon: React.ReactNode
  label: string
  variant?: 'default' | 'primary'
}

function ActionButton({ onClick, loading, icon, label, variant = 'default' }: ActionButtonProps) {
  return (
    <button
      type="button"
      onClick={onClick}
      disabled={loading}
      className={clsx(
        'flex items-center gap-1 text-xs px-2.5 py-1 rounded disabled:opacity-50 transition-colors',
        variant === 'primary'
          ? 'bg-brand text-gray-950 hover:bg-brand-hover'
          : 'bg-white/10 text-gray-300 hover:bg-white/20',
      )}
    >
      {loading ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : icon}
      {label}
    </button>
  )
}

interface StatusBannerProps {
  success: boolean
  messages: string[]
}

function StatusBanner({ success, messages }: StatusBannerProps) {
  return (
    <div
      className={clsx(
        'flex items-start gap-2 text-xs p-2 rounded',
        success ? 'bg-success/15 text-success' : 'bg-danger/15 text-danger',
      )}
    >
      {success ? (
        <CheckCircle2 className="w-3.5 h-3.5 mt-0.5 shrink-0" />
      ) : (
        <AlertCircle className="w-3.5 h-3.5 mt-0.5 shrink-0" />
      )}
      <div>
        {messages.map((m, i) => (
          <p key={i}>{m}</p>
        ))}
      </div>
    </div>
  )
}

interface PreviewTableProps {
  cols: string[]
  rows: unknown[]
}

function PreviewTable({ cols, rows }: PreviewTableProps) {
  if (cols.length === 0) {
    return <p className="text-2xs text-gray-500 italic">No preview data returned.</p>
  }
  return (
    <div className="overflow-auto rounded border border-white/10 max-h-52">
      <table className="w-full text-xs text-gray-300 border-collapse">
        <thead>
          <tr>
            {cols.map((c) => (
              <th
                key={c}
                className="text-left px-2 py-1 bg-white/5 border-b border-white/10 font-medium whitespace-nowrap"
              >
                {c}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((row, i) => (
            <tr key={i} className="border-b border-white/5 last:border-0">
              {cols.map((c) => (
                <td key={c} className="px-2 py-1 text-gray-400 font-mono max-w-[180px] truncate">
                  {String((row as Record<string, unknown>)[c] ?? '')}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

interface EdgeSectionProps {
  label: string
  nodeIds: string[]
  nodeMap: Map<string, ComputeNode>
  onRemove: (nodeId: string) => void
  onAddClick: () => void
  showAddButton: boolean
}

function EdgeSection({ label, nodeIds, nodeMap, onRemove, onAddClick, showAddButton }: EdgeSectionProps) {
  return (
    <div className="mb-3">
      <div className="flex items-center justify-between mb-1">
        <p className="text-2xs text-gray-600">{label}</p>
        {showAddButton && (
          <button
            type="button"
            onClick={onAddClick}
            className="flex items-center gap-0.5 text-2xs text-gray-500 hover:text-gray-300 transition-colors"
          >
            <Plus className="w-3 h-3" />
            Add
          </button>
        )}
      </div>
      {nodeIds.length === 0 ? (
        <p className="text-2xs text-gray-700 italic">None</p>
      ) : (
        <div className="flex flex-wrap gap-1">
          {nodeIds.map((id) => {
            const n = nodeMap.get(id)
            return (
              <span
                key={id}
                className="inline-flex items-center gap-1 text-2xs bg-white/10 text-gray-300 rounded px-1.5 py-0.5"
              >
                {n?.name ?? id}
                <button
                  type="button"
                  onClick={() => onRemove(id)}
                  className="ml-0.5 text-gray-500 hover:text-danger transition-colors"
                  aria-label="Remove edge"
                >
                  <X className="w-2.5 h-2.5" />
                </button>
              </span>
            )
          })}
        </div>
      )}
    </div>
  )
}

// ── Helpers ───────────────────────────────────────────────────────────────────

function safeStringify(val: unknown): string {
  try {
    return JSON.stringify(val ?? {}, null, 2)
  } catch {
    return '{}'
  }
}

function stateClass(state: NodeState): string {
  const map: Record<NodeState, string> = {
    idle: 'bg-white/5 text-gray-500',
    draft: 'bg-white/5 text-gray-500',
    dirty: 'bg-warning/10 text-warning',
    stale: 'bg-white/5 text-gray-400',
    planned: 'bg-info/10 text-info',
    queued: 'bg-info/10 text-info',
    validated: 'bg-brand/10 text-brand',
    running: 'bg-brand/10 text-brand',
    done: 'bg-success/10 text-success',
    succeeded: 'bg-success/10 text-success',
    committed: 'bg-success/10 text-success',
    failed: 'bg-danger/10 text-danger',
    cancelled: 'bg-white/5 text-gray-500',
    skipped: 'bg-white/5 text-gray-400',
    cache_hit: 'bg-success/10 text-success',
  }
  return map[state] ?? 'bg-white/5 text-gray-400'
}

import clsx from 'clsx'
import {
  AlertCircle,
  Box,
  CheckCircle2,
  Circle,
  Clock,
  Loader2,
  MinusCircle,
  SkipForward,
  X,
} from 'lucide-react'
import type { ComputeNode, NodeState } from '../types'

// ── State badge ──────────────────────────────────────────────────────────────

const STATE_ICON: Record<NodeState, typeof Circle> = {
  idle: Circle,
  draft: Circle,
  dirty: AlertCircle,
  stale: Clock,
  planned: Clock,
  queued: Clock,
  validated: CheckCircle2,
  running: Loader2,
  done: CheckCircle2,
  succeeded: CheckCircle2,
  committed: CheckCircle2,
  failed: X,
  cancelled: MinusCircle,
  skipped: SkipForward,
  cache_hit: CheckCircle2,
}

const STATE_COLOR: Record<NodeState, string> = {
  idle: 'text-gray-500',
  draft: 'text-gray-500',
  dirty: 'text-warning',
  stale: 'text-gray-400',
  planned: 'text-info',
  queued: 'text-info',
  validated: 'text-brand',
  running: 'text-brand animate-spin',
  done: 'text-success',
  succeeded: 'text-success',
  committed: 'text-success',
  failed: 'text-danger',
  cancelled: 'text-gray-500',
  skipped: 'text-gray-400',
  cache_hit: 'text-success',
}

// ── NodeRow ──────────────────────────────────────────────────────────────────

interface NodeRowProps {
  node: ComputeNode
  isSelected: boolean
  depth?: number
  onSelect: (node: ComputeNode) => void
}

function NodeRow({ node, isSelected, depth = 0, onSelect }: NodeRowProps) {
  const Icon = STATE_ICON[node.state] ?? Circle
  const colorClass = STATE_COLOR[node.state] ?? 'text-gray-500'

  return (
    <button
      type="button"
      onClick={() => onSelect(node)}
      className={clsx(
        'w-full flex items-center gap-2 px-3 py-2 rounded text-left text-sm transition-colors',
        isSelected
          ? 'bg-brand/20 text-white'
          : 'text-gray-300 hover:bg-white/5',
      )}
      style={{ paddingLeft: `${12 + depth * 16}px` }}
    >
      <Icon className={clsx('w-3.5 h-3.5 shrink-0', colorClass)} />
      <Box className="w-3.5 h-3.5 shrink-0 text-gray-500" />
      <span className="flex-1 truncate">{node.name}</span>
      <span className="text-2xs text-gray-600 font-mono">{node.type}</span>
    </button>
  )
}

// ── WorkflowTreeView ─────────────────────────────────────────────────────────

interface Props {
  nodes: ComputeNode[]
  selectedNodeId?: string | null
  onSelectNode?: (node: ComputeNode) => void
}

/**
 * Flat tree list of all compute nodes in a workflow.
 * Sorted by creation time. Selecting a node calls `onSelectNode`.
 */
export function WorkflowTreeView({ nodes, selectedNodeId, onSelectNode }: Props) {
  const sorted = [...nodes].sort(
    (a, b) => new Date(a.createdAt).getTime() - new Date(b.createdAt).getTime(),
  )

  if (sorted.length === 0) {
    return (
      <div className="p-4 text-center text-sm text-gray-600">
        No nodes yet. Add a node to get started.
      </div>
    )
  }

  return (
    <div className="flex flex-col gap-0.5 p-2">
      {sorted.map((node) => (
        <NodeRow
          key={node.id}
          node={node}
          isSelected={node.id === selectedNodeId}
          onSelect={onSelectNode ?? (() => {})}
        />
      ))}
    </div>
  )
}

import clsx from 'clsx'
import { ArrowRight } from 'lucide-react'
import type { ComputeNode, WorkflowGraph } from '../types'

// ── DependencyView ────────────────────────────────────────────────────────────

interface Props {
  graph: WorkflowGraph
  selectedNodeId?: string | null
  onSelectNode?: (node: ComputeNode) => void
}

/**
 * Minimal dependency list: for each node, shows its upstream dependencies
 * and downstream dependents. This is a scaffold — a full canvas-based DAG
 * visual can be layered on top later.
 */
export function DependencyView({ graph, selectedNodeId, onSelectNode }: Props) {
  const nodeMap = new Map<string, ComputeNode>(graph.nodes.map((n) => [n.id, n]))

  // Build adjacency maps.
  const upstreamMap = new Map<string, string[]>()
  const downstreamMap = new Map<string, string[]>()
  for (const e of graph.edges) {
    if (!upstreamMap.has(e.toNodeId)) upstreamMap.set(e.toNodeId, [])
    upstreamMap.get(e.toNodeId)!.push(e.fromNodeId)

    if (!downstreamMap.has(e.fromNodeId)) downstreamMap.set(e.fromNodeId, [])
    downstreamMap.get(e.fromNodeId)!.push(e.toNodeId)
  }

  if (graph.nodes.length === 0) {
    return (
      <div className="p-4 text-center text-sm text-gray-600">
        No nodes in this workflow yet.
      </div>
    )
  }

  return (
    <div className="flex flex-col gap-4 p-4 overflow-auto">
      {graph.nodes.map((node) => (
        <NodeDependencyCard
          key={node.id}
          node={node}
          upstream={(upstreamMap.get(node.id) ?? []).map((id) => nodeMap.get(id)!).filter(Boolean)}
          downstream={(downstreamMap.get(node.id) ?? []).map((id) => nodeMap.get(id)!).filter(Boolean)}
          isSelected={node.id === selectedNodeId}
          onSelect={onSelectNode}
        />
      ))}
    </div>
  )
}

// ── NodeDependencyCard ────────────────────────────────────────────────────────

interface CardProps {
  node: ComputeNode
  upstream: ComputeNode[]
  downstream: ComputeNode[]
  isSelected: boolean
  onSelect?: (node: ComputeNode) => void
}

function NodeDependencyCard({ node, upstream, downstream, isSelected, onSelect }: CardProps) {
  return (
    <div
      className={clsx(
        'rounded-lg border p-3 transition-colors cursor-pointer',
        isSelected
          ? 'border-brand/60 bg-brand/10'
          : 'border-white/10 bg-white/5 hover:bg-white/[0.08]',
      )}
      onClick={() => onSelect?.(node)}
    >
      <p className="text-sm font-medium text-white mb-1">{node.name}</p>
      <p className="text-2xs text-gray-500 font-mono mb-2">{node.type} · {node.state}</p>

      {upstream.length > 0 && (
        <EdgeList label="Depends on" nodes={upstream} direction="up" />
      )}
      {downstream.length > 0 && (
        <EdgeList label="Required by" nodes={downstream} direction="down" />
      )}
      {upstream.length === 0 && downstream.length === 0 && (
        <p className="text-2xs text-gray-600">No dependencies</p>
      )}
    </div>
  )
}

// ── EdgeList ─────────────────────────────────────────────────────────────────

interface EdgeListProps {
  label: string
  nodes: ComputeNode[]
  direction: 'up' | 'down'
}

function EdgeList({ label, nodes, direction: _direction }: EdgeListProps) {
  return (
    <div className="mt-1">
      <p className="text-2xs font-semibold text-gray-500 uppercase tracking-wider mb-1">{label}</p>
      <div className="flex flex-wrap gap-1">
        {nodes.map((n) => (
          <span
            key={n.id}
            className="inline-flex items-center gap-1 text-2xs bg-white/10 text-gray-300 rounded px-1.5 py-0.5"
          >
            <ArrowRight className="w-2.5 h-2.5 text-gray-500" />
            {n.name}
          </span>
        ))}
      </div>
    </div>
  )
}

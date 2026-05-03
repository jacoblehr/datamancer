import { useCallback, useEffect, useState } from 'react'
import { graphApi } from '../api/graph'
import type {
  ComputeNode,
  EdgeKind,
  ExecutionPlan,
  NodeEdge,
  NodeState,
  NodeType,
  RuntimeKind,
  ValidationResult,
  WorkflowGraph,
} from '../types'

// ── useWorkflowGraph ─────────────────────────────────────────────────────────

/**
 * Loads and caches the full graph (nodes + edges) for a workflow.
 * Re-fetches whenever workflowId changes.
 */
export function useWorkflowGraph(workflowId: string | null) {
  const [graph, setGraph] = useState<WorkflowGraph | null>(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const refresh = useCallback(async () => {
    if (!workflowId) return
    setLoading(true)
    setError(null)
    try {
      const g = await graphApi.getGraph(workflowId)
      setGraph(g)
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e))
    } finally {
      setLoading(false)
    }
  }, [workflowId])

  useEffect(() => {
    refresh()
  }, [refresh])

  return { graph, loading, error, refresh }
}

// ── useExecutionPlan ─────────────────────────────────────────────────────────

/**
 * Fetches the topologically-sorted execution plan for a workflow.
 */
export function useExecutionPlan(workflowId: string | null) {
  const [plan, setPlan] = useState<ExecutionPlan | null>(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const fetch = useCallback(async () => {
    if (!workflowId) return
    setLoading(true)
    setError(null)
    try {
      const p = await graphApi.plan(workflowId)
      setPlan(p)
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e))
    } finally {
      setLoading(false)
    }
  }, [workflowId])

  useEffect(() => {
    fetch()
  }, [fetch])

  return { plan, loading, error, refetch: fetch }
}

// ── useNodeMutations ─────────────────────────────────────────────────────────

/**
 * Returns create / patch / delete helpers for compute nodes.
 * On success, calls the provided `onSuccess` callback so the parent can
 * refresh the graph.
 */
export function useNodeMutations(workflowId: string | null, onSuccess?: () => void) {
  const createNode = useCallback(
    async (opts: { type: NodeType; name: string; runtime: RuntimeKind; specJson?: unknown }) => {
      if (!workflowId) throw new Error('workflowId is required')
      const node = await graphApi.createNode(workflowId, opts)
      onSuccess?.()
      return node
    },
    [workflowId, onSuccess],
  )

  const patchNode = useCallback(
    async (
      nodeId: string,
      patch: { name?: string; state?: NodeState; specJson?: unknown },
    ): Promise<ComputeNode> => {
      const node = await graphApi.patchNode(nodeId, patch)
      onSuccess?.()
      return node
    },
    [onSuccess],
  )

  const deleteNode = useCallback(
    async (nodeId: string): Promise<void> => {
      await graphApi.deleteNode(nodeId)
      onSuccess?.()
    },
    [onSuccess],
  )

  return { createNode, patchNode, deleteNode }
}

// ── useEdgeMutations ─────────────────────────────────────────────────────────

/**
 * Returns create / delete helpers for graph edges.
 */
export function useEdgeMutations(workflowId: string | null, onSuccess?: () => void) {
  const createEdge = useCallback(
    async (edge: { fromNodeId: string; toNodeId: string; kind?: EdgeKind }): Promise<NodeEdge> => {
      if (!workflowId) throw new Error('workflowId is required')
      const e = await graphApi.createEdge(workflowId, edge)
      onSuccess?.()
      return e
    },
    [workflowId, onSuccess],
  )

  const deleteEdge = useCallback(
    async (fromNodeId: string, toNodeId: string): Promise<void> => {
      await graphApi.deleteEdge(fromNodeId, toNodeId)
      onSuccess?.()
    },
    [onSuccess],
  )

  return { createEdge, deleteEdge }
}

// ── useNodeValidation ─────────────────────────────────────────────────────────

/**
 * Validates a single node's spec via the backend runtime adapter.
 */
export function useNodeValidation(nodeId: string | null) {
  const [result, setResult] = useState<ValidationResult | null>(null)
  const [loading, setLoading] = useState(false)

  const validate = useCallback(async () => {
    if (!nodeId) return
    setLoading(true)
    try {
      const r = await graphApi.validateNode(nodeId)
      setResult(r)
    } catch {
      setResult({ valid: false, errors: ['Validation request failed'] })
    } finally {
      setLoading(false)
    }
  }, [nodeId])

  return { result, loading, validate }
}

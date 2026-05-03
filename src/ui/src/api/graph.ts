import { api } from './index'
import type {
  ComputeNode,
  EdgeKind,
  ExecutionEvent,
  ExecutionPlan,
  ExecutionResult,
  NodeEdge,
  NodeState,
  NodeType,
  RuntimeKind,
  ValidationResult,
  WorkflowGraph,
} from '../types'

export const graphApi = {
  // ── Workflow-level ──────────────────────────────────────────────────────────

  getGraph(workflowId: string): Promise<WorkflowGraph> {
    return api('GET', `/workflows/${workflowId}/graph`)
  },

  plan(workflowId: string): Promise<ExecutionPlan> {
    return api('GET', `/workflows/${workflowId}/graph/plan`)
  },

  // ── Node CRUD ───────────────────────────────────────────────────────────────

  createNode(
    workflowId: string,
    node: { type: NodeType; name: string; runtime: RuntimeKind; specJson?: unknown },
  ): Promise<ComputeNode> {
    return api('POST', `/workflows/${workflowId}/nodes`, node)
  },

  getNode(nodeId: string): Promise<ComputeNode> {
    return api('GET', `/nodes/${nodeId}`)
  },

  patchNode(
    nodeId: string,
    patch: { name?: string; state?: NodeState; specJson?: unknown },
  ): Promise<ComputeNode> {
    return api('PATCH', `/nodes/${nodeId}`, patch)
  },

  deleteNode(nodeId: string): Promise<void> {
    return api('DELETE', `/nodes/${nodeId}`)
  },

  // ── Edge CRUD ───────────────────────────────────────────────────────────────

  createEdge(
    workflowId: string,
    edge: { fromNodeId: string; toNodeId: string; kind?: EdgeKind },
  ): Promise<NodeEdge> {
    return api('POST', `/workflows/${workflowId}/edges`, edge)
  },

  deleteEdge(fromNodeId: string, toNodeId: string): Promise<void> {
    return api('DELETE', `/edges`, { fromNodeId, toNodeId })
  },

  // ── Runtime operations ──────────────────────────────────────────────────────

  validateNode(nodeId: string): Promise<ValidationResult> {
    return api('POST', `/nodes/${nodeId}/validate`, {})
  },

  previewNode(nodeId: string): Promise<{ rows: unknown[]; columns: string[]; total: number }> {
    return api('POST', `/nodes/${nodeId}/preview`, {})
  },

  executeNode(
    nodeId: string,
    runId: string,
    inputs?: Record<string, string>,
  ): Promise<ExecutionResult> {
    return api('POST', `/nodes/${nodeId}/execute`, { runId, inputs: inputs ?? {} })
  },

  // ── Execution events ────────────────────────────────────────────────────────

  listRunEvents(runId: string): Promise<ExecutionEvent[]> {
    return api('GET', `/runs/${runId}/events`)
  },
}

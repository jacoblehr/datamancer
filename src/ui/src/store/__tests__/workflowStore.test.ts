import { beforeEach, describe, expect, it, vi } from 'vitest'
import { workflowApi } from '../../api/workflow'
import type { Workflow, WorkflowStep } from '../../types'
import { useWorkflowStore } from '../workflowStore'

vi.mock('../../api/workflow', () => ({ workflowApi: { get: vi.fn(), addStep: vi.fn() } }))

function wf(id: string, version = 1, updatedAt = '2025-01-01T00:00:00Z'): Workflow {
  return { id, version, name: id, steps: [], inputContracts: [], outputContracts: [], updatedAt, createdAt: updatedAt }
}

beforeEach(() => {
  vi.resetAllMocks()
  useWorkflowStore.setState({ byId: {} })
})

describe('workflow cache', () => {
  it('does not replace a newer edited recipe with a late refresh', async () => {
    let complete!: (value: Workflow) => void
    vi.mocked(workflowApi.get).mockReturnValueOnce(new Promise((resolve) => { complete = resolve }))
    const { loadWorkflow, acceptWorkflow } = useWorkflowStore.getState()
    const refreshing = loadWorkflow('orders')
    acceptWorkflow(wf('orders', 2))
    acceptWorkflow(wf('contacts'))
    complete(wf('orders', 1))
    await refreshing
    expect(useWorkflowStore.getState().byId).toEqual({ orders: wf('orders', 2), contacts: wf('contacts') })
  })

  it('keeps newer selections at the same recipe version', () => {
    const { acceptWorkflow } = useWorkflowStore.getState()
    const newer = { ...wf('orders', 1, '2025-01-01T00:00:01Z'), selectedInputs: { _primary: 'new' } }
    acceptWorkflow(newer)
    acceptWorkflow(wf('orders'))
    expect(useWorkflowStore.getState().byId.orders).toBe(newer)
  })

  it('refreshes the authoritative recipe after adding a step', async () => {
    const added: WorkflowStep = { id: 'step', name: 'Trim', type: 'transform', enabled: true, position: 0, config: {} }
    const persisted = { ...wf('orders', 3), name: 'Renamed during add', steps: [added] }
    vi.mocked(workflowApi.addStep).mockResolvedValueOnce(added)
    vi.mocked(workflowApi.get).mockResolvedValueOnce(persisted)
    const { acceptWorkflow, addStep } = useWorkflowStore.getState()
    acceptWorkflow(wf('orders'))
    expect(await addStep('orders', added)).toBe(added)
    expect(useWorkflowStore.getState().byId.orders).toBe(persisted)
  })
})

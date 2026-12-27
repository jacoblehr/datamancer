import { create } from 'zustand'
import { workflowApi, type DraftRecipe } from '../api/workflow'
import type { Workflow, WorkflowStep } from '../types'

interface WorkflowState {
  byId: Record<string, Workflow>
  acceptWorkflow: (wf: Workflow) => void
  loadWorkflow: (id: string) => Promise<void>
  addStep: (id: string, step: Partial<WorkflowStep>, insertAt?: number, expectedRecipe?: DraftRecipe) => Promise<WorkflowStep>
  removeStep: (id: string, stepId: string) => Promise<void>
  reorderStep: (id: string, stepId: string, position: number) => Promise<void>
  updateStep: (id: string, stepId: string, patch: Partial<WorkflowStep>) => Promise<void>
}

export const useWorkflowStore = create<WorkflowState>((set, get) => ({
  byId: {},

  acceptWorkflow: (wf) => set((state) => {
    const current = state.byId[wf.id]
    // Input selection can change without a new recipe version.
    if (current && (wf.version < current.version ||
      (wf.version === current.version && Date.parse(wf.updatedAt) < Date.parse(current.updatedAt)))) {
      return state
    }
    return { byId: { ...state.byId, [wf.id]: wf } }
  }),

  loadWorkflow: async (id) => {
    try {
      get().acceptWorkflow(await workflowApi.get(id))
    } catch {
      // A background refresh failure should not discard a loaded workflow.
    }
  },

  addStep: async (id, step, insertAt, expectedRecipe) => {
    const added = await workflowApi.addStep(id, step, insertAt, expectedRecipe)
    await get().loadWorkflow(id)
    return added
  },

  removeStep: async (id, stepId) => {
    await workflowApi.removeStep(id, stepId)
    await get().loadWorkflow(id)
  },

  updateStep: async (id, stepId, patch) => {
    get().acceptWorkflow(await workflowApi.updateStep(id, stepId, patch))
  },

  reorderStep: async (id, stepId, position) => {
    get().acceptWorkflow(await workflowApi.reorderStep(id, stepId, position))
  },
}))

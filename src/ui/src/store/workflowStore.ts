import { create } from 'zustand'
import { workflowApi } from '../api/workflow'
import type { InputBinding, Run, Workflow, WorkflowStep } from '../types'

interface WorkflowState {
  workflows: Workflow[]
  /** Workflows cached by ID — allows instant tab switching without re-fetching. */
  loadedWorkflows: Record<string, Workflow>
  activeWorkflow: Workflow | null
  activeBinding: InputBinding | null
  isLoading: boolean
  error: string | null

  // Actions
  loadWorkflows: () => Promise<void>
  loadWorkflow: (id: string) => Promise<void>
  createWorkflow: (name: string) => Promise<Workflow>
  updateWorkflow: (id: string, patch: Partial<Workflow>) => Promise<void>
  deleteWorkflow: (id: string) => Promise<void>
  setActiveWorkflow: (wf: Workflow | null) => void

  addStep: (step: Partial<WorkflowStep>) => Promise<WorkflowStep>
  removeStep: (stepId: string) => Promise<void>
  reorderStep: (stepId: string, position: number) => Promise<void>
  updateStep: (stepId: string, patch: Partial<WorkflowStep>) => Promise<void>

  computeBinding: (datasetId: string) => Promise<InputBinding>
  setBinding: (binding: InputBinding | null) => void

  startRun: (workflowId: string, inputFiles: Record<string, string>) => Promise<Run>
  pollRun: (runId: string) => Promise<Run>
}

export const useWorkflowStore = create<WorkflowState>((set, get) => ({
  workflows: [],
  loadedWorkflows: {},
  activeWorkflow: null,
  activeBinding: null,
  isLoading: false,
  error: null,

  loadWorkflows: async () => {
    set({ isLoading: true, error: null })
    try {
      const workflows = await workflowApi.list()
      set({ workflows, isLoading: false })
    } catch (e) {
      set({ error: String(e), isLoading: false })
    }
  },

  loadWorkflow: async (id) => {
    // Serve from cache immediately; refresh in background.
    const cached = get().loadedWorkflows[id]
    if (cached) set({ activeWorkflow: cached })
    try {
      const wf = await workflowApi.get(id)
      set((s) => ({
        activeWorkflow: wf,
        loadedWorkflows: { ...s.loadedWorkflows, [wf.id]: wf },
        isLoading: false,
      }))
    } catch (e) {
      set({ error: String(e), isLoading: false })
    }
  },

  createWorkflow: async (name) => {
    const wf = await workflowApi.create({
      name,
      steps: [],
      inputContracts: [],
      outputContracts: [],
    })
    set((s) => ({
      workflows: [wf, ...s.workflows],
      activeWorkflow: wf,
      loadedWorkflows: { ...s.loadedWorkflows, [wf.id]: wf },
    }))
    return wf
  },

  updateWorkflow: async (id, patch) => {
    const updated = await workflowApi.update(id, patch)
    set((s) => ({
      workflows: s.workflows.map((w) => (w.id === id ? updated : w)),
      activeWorkflow: s.activeWorkflow?.id === id ? updated : s.activeWorkflow,
      loadedWorkflows: { ...s.loadedWorkflows, [id]: updated },
    }))
  },

  deleteWorkflow: async (id) => {
    await workflowApi.delete(id)
    set((s) => {
      const { [id]: _, ...rest } = s.loadedWorkflows
      return {
        workflows: s.workflows.filter((w) => w.id !== id),
        activeWorkflow: s.activeWorkflow?.id === id ? null : s.activeWorkflow,
        loadedWorkflows: rest,
      }
    })
  },

  setActiveWorkflow: (wf) => set({ activeWorkflow: wf, activeBinding: null }),

  addStep: async (step) => {
    const wf = get().activeWorkflow
    if (!wf) throw new Error('No active workflow')
    const newStep = await workflowApi.addStep(wf.id, step)
    const updated = { ...wf, steps: [...wf.steps, newStep] }
    set((s) => ({
      activeWorkflow: updated,
      loadedWorkflows: { ...s.loadedWorkflows, [wf.id]: updated },
    }))
    return newStep
  },

  updateStep: async (stepId, patch) => {
    const wf = get().activeWorkflow
    if (!wf) return
    const updated = await workflowApi.updateStep(wf.id, stepId, patch)
    set((s) => ({
      activeWorkflow: updated,
      loadedWorkflows: { ...s.loadedWorkflows, [wf.id]: updated },
    }))
  },

  removeStep: async (stepId) => {
    const wf = get().activeWorkflow
    if (!wf) return
    await workflowApi.removeStep(wf.id, stepId)
    const updated = { ...wf, steps: wf.steps.filter((s) => s.id !== stepId) }
    set((s) => ({
      activeWorkflow: updated,
      loadedWorkflows: { ...s.loadedWorkflows, [wf.id]: updated },
    }))
  },

  reorderStep: async (stepId, position) => {
    const wf = get().activeWorkflow
    if (!wf) return
    const updated = await workflowApi.reorderStep(wf.id, stepId, position)
    set((s) => ({
      activeWorkflow: updated,
      loadedWorkflows: { ...s.loadedWorkflows, [wf.id]: updated },
    }))
  },

  computeBinding: async (datasetId) => {
    const wf = get().activeWorkflow
    if (!wf) throw new Error('No active workflow')
    const binding = await workflowApi.bind(wf.id, datasetId)
    set({ activeBinding: binding })
    return binding
  },

  setBinding: (binding) => set({ activeBinding: binding }),

  startRun: async (workflowId, inputFiles) => {
    return workflowApi.run(workflowId, inputFiles)
  },

  pollRun: (runId) => workflowApi.getRun(runId),
}))


export const useWorkflowStore = create<WorkflowState>((set, get) => ({
  workflows: [],
  activeWorkflow: null,
  activeBinding: null,
  isLoading: false,
  error: null,

  loadWorkflows: async () => {
    set({ isLoading: true, error: null })
    try {
      const workflows = await workflowApi.list()
      set({ workflows, isLoading: false })
    } catch (e) {
      set({ error: String(e), isLoading: false })
    }
  },

  loadWorkflow: async (id) => {
    set({ isLoading: true, error: null })
    try {
      const wf = await workflowApi.get(id)
      set({ activeWorkflow: wf, isLoading: false })
    } catch (e) {
      set({ error: String(e), isLoading: false })
    }
  },

  createWorkflow: async (name) => {
    const wf = await workflowApi.create({
      name,
      steps: [],
      inputContracts: [],
      outputContracts: [],
    })
    set((s) => ({ workflows: [wf, ...s.workflows], activeWorkflow: wf }))
    return wf
  },

  updateWorkflow: async (id, patch) => {
    const updated = await workflowApi.update(id, patch)
    set((s) => ({
      workflows: s.workflows.map((w) => (w.id === id ? updated : w)),
      activeWorkflow: s.activeWorkflow?.id === id ? updated : s.activeWorkflow,
    }))
  },

  deleteWorkflow: async (id) => {
    await workflowApi.delete(id)
    set((s) => ({
      workflows: s.workflows.filter((w) => w.id !== id),
      activeWorkflow: s.activeWorkflow?.id === id ? null : s.activeWorkflow,
    }))
  },

  setActiveWorkflow: (wf) => set({ activeWorkflow: wf, activeBinding: null }),

  addStep: async (step) => {
    const wf = get().activeWorkflow
    if (!wf) throw new Error('No active workflow')
    const newStep = await workflowApi.addStep(wf.id, step)
    const updated = { ...wf, steps: [...wf.steps, newStep] }
    set({ activeWorkflow: updated })
    return newStep
  },

  updateStep: async (stepId, patch) => {
    const wf = get().activeWorkflow
    if (!wf) return
    const updated = await workflowApi.updateStep(wf.id, stepId, patch)
    set({ activeWorkflow: updated })
  },

  removeStep: async (stepId) => {
    const wf = get().activeWorkflow
    if (!wf) return
    await workflowApi.removeStep(wf.id, stepId)
    const updated = { ...wf, steps: wf.steps.filter((s) => s.id !== stepId) }
    set({ activeWorkflow: updated })
  },

  reorderStep: async (stepId, position) => {
    const wf = get().activeWorkflow
    if (!wf) return
    const updated = await workflowApi.reorderStep(wf.id, stepId, position)
    set({ activeWorkflow: updated })
  },

  computeBinding: async (datasetId) => {
    const wf = get().activeWorkflow
    if (!wf) throw new Error('No active workflow')
    const binding = await workflowApi.bind(wf.id, datasetId)
    set({ activeBinding: binding })
    return binding
  },

  setBinding: (binding) => set({ activeBinding: binding }),

  startRun: async (inputFiles) => {
    const wf = get().activeWorkflow
    if (!wf) throw new Error('No active workflow')
    return workflowApi.run(wf.id, inputFiles)
  },

  pollRun: (runId) => workflowApi.getRun(runId),
}))

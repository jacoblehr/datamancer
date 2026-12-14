import { create } from 'zustand'
import { importApi } from '../api/import'
import { projectApi } from '../api/project'
import { workflowApi } from '../api/workflow'
import type { Dataset, Project, SampleProject, Workflow } from '../types'

interface ProjectState {
  projects: Project[]
  activeProject: Project | null
  projectWorkflows: Workflow[]
  projectDatasets: Dataset[]
  isLoading: boolean
  error: string | null

  loadProjects: () => Promise<void>
  loadProject: (id: string, signal?: AbortSignal) => Promise<void>
  createProject: (name: string, directory?: string) => Promise<Project>
  /** Install a built-in sample pack as a new project. */
  installSample: (id: string) => Promise<SampleProject>
  updateProject: (id: string, patch: Partial<Pick<Project, 'name' | 'directory'>>) => Promise<void>
  deleteProject: (id: string) => Promise<void>

  loadProjectWorkflows: (projectId: string, signal?: AbortSignal) => Promise<Workflow[] | undefined>
  createWorkflowInProject: (projectId: string, name: string) => Promise<Workflow>
  deleteWorkflowFromProject: (workflowId: string) => Promise<void>
  loadProjectDatasets: (projectId: string, signal?: AbortSignal) => Promise<void>
  addProjectDataset: (dataset: Dataset) => void
  deleteProjectDataset: (datasetId: string) => Promise<void>
}

export const useProjectStore = create<ProjectState>((set) => ({
  projects: [],
  activeProject: null,
  projectWorkflows: [],
  projectDatasets: [],
  isLoading: false,
  error: null,

  loadProjects: async () => {
    set({ isLoading: true, error: null })
    try {
      const projects = await projectApi.list()
      set({ projects: projects ?? [], isLoading: false })
    } catch (e) {
      set({ error: String(e), isLoading: false })
    }
  },

  loadProject: async (id, signal) => {
    set((s) => s.activeProject?.id === id
      ? { isLoading: true, error: null }
      : { isLoading: true, error: null, activeProject: null, projectWorkflows: [], projectDatasets: [] })
    try {
      const p = await projectApi.get(id)
      if (!signal?.aborted) set({ activeProject: p, isLoading: false })
    } catch (e) {
      if (!signal?.aborted) set({ error: String(e), isLoading: false })
    }
  },

  createProject: async (name, directory) => {
    const p = await projectApi.create(name, directory)
    set((s) => ({ projects: [p, ...s.projects] }))
    return p
  },

  installSample: async (id) => {
    const sample = await projectApi.installSample(id)
    set((s) => ({ projects: [sample.project, ...s.projects] }))
    return sample
  },

  updateProject: async (id, patch) => {
    const updated = await projectApi.update(id, patch)
    set((s) => ({
      projects: s.projects.map((p) => (p.id === id ? updated : p)),
      activeProject: s.activeProject?.id === id ? updated : s.activeProject,
    }))
  },

  deleteProject: async (id) => {
    await projectApi.delete(id)
    set((s) => ({
      projects: s.projects.filter((p) => p.id !== id),
      activeProject: s.activeProject?.id === id ? null : s.activeProject,
    }))
  },

  loadProjectWorkflows: async (projectId, signal) => {
    try {
      const workflows = await projectApi.listWorkflows(projectId)
      if (signal?.aborted) return
      set({ projectWorkflows: workflows })
      return workflows
    } catch (e) {
      if (!signal?.aborted) set({ error: String(e) })
    }
  },

  createWorkflowInProject: async (projectId, name) => {
    const wf = await workflowApi.create({
      name,
      projectId,
      steps: [],
      inputContracts: [],
      outputContracts: [],
    })
    set((s) => ({ projectWorkflows: [wf, ...s.projectWorkflows] }))
    return wf
  },

  deleteWorkflowFromProject: async (workflowId) => {
    await workflowApi.delete(workflowId)
    set((s) => ({
      projectWorkflows: s.projectWorkflows.filter((w) => w.id !== workflowId),
    }))
  },

  loadProjectDatasets: async (projectId, signal) => {
    try {
      const datasets = await projectApi.listDatasets(projectId)
      if (!signal?.aborted) set({ projectDatasets: datasets })
    } catch (e) {
      // Keep the last successful list for this project on refresh failure.
      if (!signal?.aborted) set({ error: String(e) })
    }
  },

  addProjectDataset: (dataset) =>
    set((s) => ({
      projectDatasets: s.projectDatasets.some((d) => d.id === dataset.id)
        ? s.projectDatasets
        : [dataset, ...s.projectDatasets],
    })),

  deleteProjectDataset: async (datasetId) => {
    await importApi.deleteDataset(datasetId)
    set((s) => ({
      projectDatasets: s.projectDatasets.filter((d) => d.id !== datasetId),
    }))
  },
}))


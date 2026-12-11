import { create } from 'zustand'
import { importApi } from '../api/import'
import { projectApi } from '../api/project'
import { profilerApi } from '../api/profiler'
import type { Dataset, DatasetSource, PagedRows, Profile } from '../types'

interface DatasetState {
  datasets: Record<string, Dataset>
  profiles: Record<string, Profile>
  activeDatasetId: string | null
  activeColumnName: string | null
  rows: PagedRows | null
  isLoadingRows: boolean
  isProfileLoading: boolean
  error: string | null

  importFile: (filePath: string, projectId?: string) => Promise<Dataset>
  importSource: (source: DatasetSource, projectId?: string) => Promise<Dataset>
  loadDataset: (id: string) => Promise<Dataset>
  loadRows: (id: string, offset?: number, limit?: number) => Promise<void>
  loadProjectDatasets: (projectId: string) => Promise<Dataset[]>
  registerDataset: (dataset: Dataset) => void
  /** Cache dataset metadata without changing the active dataset. */
  rememberDataset: (dataset: Dataset) => void
  updateDatasetMetadata: (dataset: Dataset) => void
  setActiveDataset: (id: string | null) => void
  setActiveColumn: (name: string | null) => void

  profileDataset: (id: string) => Promise<Profile>
  getProfile: (id: string) => Promise<Profile>
}

export const useDatasetStore = create<DatasetState>((set, get) => ({
  datasets: {},
  profiles: {},
  activeDatasetId: null,
  activeColumnName: null,
  rows: null,
  isLoadingRows: false,
  isProfileLoading: false,
  error: null,

  importFile: async (filePath, projectId) => {
    set({ error: null })
    try {
      const ds = await importApi.importFile(filePath, projectId)
      set((s) => ({
        datasets: { ...s.datasets, [ds.id]: ds },
        activeDatasetId: ds.id,
      }))
      return ds
    } catch (e) {
      set({ error: String(e) })
      throw e
    }
  },

  importSource: async (source, projectId) => {
    set({ error: null })
    try {
      const ds = await importApi.importSource(source, projectId)
      set((s) => ({
        datasets: { ...s.datasets, [ds.id]: ds },
        activeDatasetId: ds.id,
      }))
      return ds
    } catch (e) {
      set({ error: String(e) })
      throw e
    }
  },

  loadDataset: async (id) => {
    const cached = get().datasets[id]
    if (cached) return cached
    const ds = await importApi.getDataset(id)
    set((s) => ({ datasets: { ...s.datasets, [id]: ds } }))
    return ds
  },

  loadRows: async (id, offset = 0, limit = 100) => {
    set({ isLoadingRows: true, error: null })
    try {
      const paged = await importApi.getRows(id, offset, limit)
      set({ rows: paged, isLoadingRows: false })
    } catch (e) {
      set({ error: String(e), isLoadingRows: false })
    }
  },

  loadProjectDatasets: async (projectId) => {
    try {
      const datasets = await projectApi.listDatasets(projectId)
      const byId = Object.fromEntries(datasets.map((ds) => [ds.id, ds]))
      set((s) => ({ datasets: { ...s.datasets, ...byId } }))
      return datasets
    } catch {
      return []
    }
  },

  registerDataset: (dataset) => set((s) => ({
    datasets: { ...s.datasets, [dataset.id]: dataset },
    activeDatasetId: dataset.id,
    rows: null,
  })),

  rememberDataset: (dataset) => set((s) => ({ datasets: { ...s.datasets, [dataset.id]: dataset } })),

  updateDatasetMetadata: (dataset) => set((s) => ({
    datasets: { ...s.datasets, [dataset.id]: dataset },
    profiles: Object.fromEntries(Object.entries(s.profiles).filter(([id]) => id !== dataset.id)),
  })),

  setActiveDataset: (id) => set({ activeDatasetId: id, rows: null }),
  setActiveColumn: (name) => set({ activeColumnName: name }),

  profileDataset: async (id) => {
    set({ isProfileLoading: true, error: null })
    try {
      const profile = await profilerApi.profile(id)
      set((s) => ({
        profiles: { ...s.profiles, [id]: profile },
        isProfileLoading: false,
      }))
      return profile
    } catch (e) {
      set({ error: String(e), isProfileLoading: false })
      throw e
    }
  },

  getProfile: async (id) => {
    const cached = get().profiles[id]
    if (cached) return cached
    const profile = await profilerApi.getProfile(id)
    set((s) => ({ profiles: { ...s.profiles, [id]: profile } }))
    return profile
  },
}))

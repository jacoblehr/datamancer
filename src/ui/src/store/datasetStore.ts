import { create } from 'zustand'
import { importApi } from '../api/import'
import { profilerApi } from '../api/profiler'
import type { Dataset, Profile } from '../types'

interface DatasetState {
  datasets: Record<string, Dataset>
  profiles: Partial<Record<string, Profile>>
  inspectedColumn: { datasetId: string; name: string } | null
  /** The column of the grid's selected cell, which palette commands act on. */
  focusedColumn: { datasetId: string; name: string } | null
  importFile: (filePath: string, projectId?: string) => Promise<Dataset>
  importSource: typeof importApi.importSource
  loadDataset: (id: string) => Promise<Dataset>
  rememberDataset: (dataset: Dataset) => void
  loadProfile: (id: string) => Promise<Profile>
  inspectColumn: (datasetId: string, name: string | null) => void
  focusColumn: (datasetId: string, name: string | null) => void
}

export const useDatasetStore = create<DatasetState>((set, get) => {
  const profiling = new Map<string, Promise<Profile>>()
  const rememberDataset = (dataset: Dataset) => {
    set((state) => ({ datasets: { ...state.datasets, [dataset.id]: dataset } }))
  }
  return {
    datasets: {},
    profiles: {},
    inspectedColumn: null,
    focusedColumn: null,
    rememberDataset,
    importFile: async (path, projectId) => {
      const dataset = await importApi.importFile(path, projectId)
      rememberDataset(dataset)
      return dataset
    },
    importSource: async (source, projectId) => {
      const dataset = await importApi.importSource(source, projectId)
      rememberDataset(dataset)
      return dataset
    },
    loadDataset: async (id) => {
      const cached = get().datasets[id]
      if (cached) return cached
      const dataset = await importApi.getDataset(id)
      rememberDataset(dataset)
      return dataset
    },
    loadProfile: (id) => {
      const cached = get().profiles[id]
      if (cached) return Promise.resolve(cached)
      const pending = profiling.get(id)
      if (pending) return pending
      const request = profilerApi.profile(id).then((profile) => {
        set((state) => ({ profiles: { ...state.profiles, [id]: profile } }))
        return profile
      }).finally(() => profiling.delete(id))
      profiling.set(id, request)
      return request
    },
    inspectColumn: (datasetId, name) => set({ inspectedColumn: name === null ? null : { datasetId, name } }),
    focusColumn: (datasetId, name) => set({ focusedColumn: name === null ? null : { datasetId, name } }),
  }
})

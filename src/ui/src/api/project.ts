import { api } from './index'
import type { Dataset, Project, Workflow } from '../types'

export const projectApi = {
  list(): Promise<Project[]> {
    return api('GET', '/projects')
  },

  get(id: string): Promise<Project> {
    return api('GET', `/projects/${id}`)
  },

  create(name: string, directory?: string): Promise<Project> {
    return api('POST', '/projects', { name, directory: directory ?? '' })
  },

  update(id: string, patch: Partial<Pick<Project, 'name' | 'directory'>>): Promise<Project> {
    return api('PUT', `/projects/${id}`, patch)
  },

  delete(id: string): Promise<void> {
    return api('DELETE', `/projects/${id}`)
  },

  listWorkflows(projectId: string): Promise<Workflow[]> {
    return api('GET', `/projects/${projectId}/workflows`)
  },

  listDatasets(projectId: string): Promise<Dataset[]> {
    return api('GET', `/projects/${projectId}/datasets`)
  },
}

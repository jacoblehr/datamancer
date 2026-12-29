import { api } from './index'
import type { Dataset, Project, ProjectOverview, SamplePack, SampleProject, Workflow } from '../types'

export const projectApi = {
  list(): Promise<Project[]> {
    return api('GET', '/projects')
  },

  get(id: string): Promise<Project> {
    return api('GET', `/projects/${id}`)
  },

  /** A project rooted at directory (named after it), or a new folder named name under ~/Datamancer. */
  create(name: string, directory?: string): Promise<Project> {
    return api('POST', '/projects', { name, directory: directory ?? '' })
  },

  update(id: string, patch: Partial<Pick<Project, 'name'>>): Promise<Project> {
    return api('PUT', `/projects/${id}`, patch)
  },

  /** discard also removes the empty folders of a project whose first import failed. */
  delete(id: string, discard = false): Promise<void> {
    return api('DELETE', `/projects/${id}${discard ? '?discard=true' : ''}`)
  },

  listWorkflows(projectId: string): Promise<Workflow[]> {
    return api('GET', `/projects/${projectId}/workflows`)
  },

  /** Imported datasets of a project (derived step/run results are hidden). */
  listDatasets(projectId: string): Promise<Dataset[]> {
    return api('GET', `/projects/${projectId}/datasets`)
  },

  /** Every project's workflows and their latest runs. */
  overviews(): Promise<ProjectOverview[]> {
    return api('GET', '/projects/overview')
  },

  overview(id: string): Promise<ProjectOverview> {
    return api('GET', `/projects/${id}/overview`)
  },

  /** The built-in sample packs. */
  listSamples(): Promise<SamplePack[]> {
    return api('GET', '/samples')
  },

  /** Create a project from a built-in sample pack (e.g. 'orders'). */
  installSample(id: string): Promise<SampleProject> {
    return api('POST', `/samples/${id}`)
  },
}

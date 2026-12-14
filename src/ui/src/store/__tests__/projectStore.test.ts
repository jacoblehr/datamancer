import { afterEach, expect, it, vi } from 'vitest'
import { projectApi } from '../../api/project'
import type { Dataset, Project, Workflow } from '../../types'
import { useProjectStore } from '../projectStore'

const time = '2025-01-01T00:00:00Z'
const project = (id: string): Project => ({ id, name: id, directory: '', createdAt: time, updatedAt: time })
const workflow = (id: string): Workflow => ({
  id, name: id, version: 1, inputContracts: [], outputContracts: [], steps: [], createdAt: time, updatedAt: time,
})
const dataset = (id: string): Dataset => ({ id, name: id, columns: [], rowCount: 0, createdAt: time })

afterEach(() => {
  vi.restoreAllMocks()
  useProjectStore.setState(useProjectStore.getInitialState())
})

it('ignores project metadata and resources that arrive after leaving a workspace', async () => {
  const old = new AbortController()
  let completeOld!: () => void
  const pending = new Promise<void>((resolve) => { completeOld = resolve })
  vi.spyOn(projectApi, 'get').mockReturnValueOnce(pending.then(() => project('old'))).mockResolvedValueOnce(project('current'))
  vi.spyOn(projectApi, 'listWorkflows').mockReturnValueOnce(pending.then(() => [workflow('old-wf')])).mockResolvedValueOnce([workflow('current-wf')])
  vi.spyOn(projectApi, 'listDatasets').mockReturnValueOnce(pending.then(() => [dataset('old-ds')])).mockResolvedValueOnce([dataset('current-ds')])
  const { loadProject, loadProjectWorkflows, loadProjectDatasets } = useProjectStore.getState()
  const oldProject = loadProject('old', old.signal)
  const oldWorkflows = loadProjectWorkflows('old', old.signal)
  const oldDatasets = loadProjectDatasets('old', old.signal)

  old.abort()
  const results = await Promise.all([loadProject('current'), loadProjectWorkflows('current'), loadProjectDatasets('current')])
  expect(results[1]).toEqual([workflow('current-wf')])

  completeOld()
  const [, abandonedWorkflows] = await Promise.all([oldProject, oldWorkflows, oldDatasets])
  expect(abandonedWorkflows).toBeUndefined()
  expect(useProjectStore.getState()).toMatchObject({
    activeProject: project('current'),
    projectWorkflows: [workflow('current-wf')],
    projectDatasets: [dataset('current-ds')],
  })
})

it('keeps the last good resource lists when a refresh fails', async () => {
  const saved = { projectWorkflows: [workflow('saved-wf')], projectDatasets: [dataset('saved-ds')] }
  useProjectStore.setState(saved)
  vi.spyOn(projectApi, 'listWorkflows').mockRejectedValueOnce(new Error('not available'))
  vi.spyOn(projectApi, 'listDatasets').mockRejectedValueOnce(new Error('not available'))
  const { loadProjectWorkflows, loadProjectDatasets } = useProjectStore.getState()

  expect(await loadProjectWorkflows('current')).toBeUndefined()
  await loadProjectDatasets('current')
  expect(useProjectStore.getState()).toMatchObject(saved)
})

import { afterEach, expect, it, vi } from 'vitest'
import { profilerApi } from '../../api/profiler'
import type { Profile } from '../../types'
import { useDatasetStore } from '../datasetStore'

const profile = (datasetId: string): Profile => ({ datasetId, columnProfiles: [], issues: [], duplicateRows: 0 })

afterEach(() => {
  vi.restoreAllMocks()
  useDatasetStore.setState(useDatasetStore.getInitialState())
})

it('shares concurrent profiling for the same dataset without blocking or replacing another profile', async () => {
  let finish!: (result: Profile) => void
  const request = vi.spyOn(profilerApi, 'profile')
    .mockReturnValueOnce(new Promise((resolve) => { finish = resolve }))
    .mockResolvedValueOnce(profile('second'))
  const { loadProfile } = useDatasetStore.getState()
  const first = loadProfile('first')
  expect(loadProfile('first')).toBe(first)
  expect(await loadProfile('second')).toEqual(profile('second'))
  finish(profile('first'))
  expect(await first).toEqual(profile('first'))
  expect(await loadProfile('second')).toEqual(profile('second'))
  expect(useDatasetStore.getState().profiles).toEqual({ first: profile('first'), second: profile('second') })
  expect(request.mock.calls).toEqual([['first'], ['second']])
})

it('retries a failed request instead of caching the rejection', async () => {
  const request = vi.spyOn(profilerApi, 'profile')
    .mockRejectedValueOnce(new Error('not available'))
    .mockResolvedValueOnce(profile('dataset'))
  const { loadProfile } = useDatasetStore.getState()
  await expect(loadProfile('dataset')).rejects.toThrow('not available')
  expect(useDatasetStore.getState().profiles.dataset).toBeUndefined()
  expect(await loadProfile('dataset')).toEqual(profile('dataset'))
  expect(request).toHaveBeenCalledTimes(2)
})

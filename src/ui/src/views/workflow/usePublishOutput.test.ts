import { describe, expect, it } from 'vitest'
import { keptFailure } from './publishText'

describe('publish failure', () => {
  const fresh = { message: 'Couldn’t publish.', stateKey: null as string | null }

  it('takes the state it is first shown under and stays while that holds', () => {
    const shown = keptFailure(fresh, 'ready')
    expect(shown).toEqual({ ...fresh, stateKey: 'ready' })
    expect(keptFailure(shown, 'ready')).toBe(shown)
  })

  it('goes once the state changes and does not come back', () => {
    const gone = keptFailure(keptFailure(fresh, 'ready'), 'stale')
    expect(gone).toBeNull()
    expect(keptFailure(gone, 'ready')).toBeNull()
  })
})

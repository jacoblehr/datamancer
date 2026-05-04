import { afterEach, describe, expect, it, vi } from 'vitest'
import { createRequestTracker, getAutoSelectedTable, withTimeout } from '../requestTracking'

afterEach(() => {
  vi.useRealTimers()
})

describe('createRequestTracker', () => {
  it('marks only the latest token as current', () => {
    const tracker = createRequestTracker()

    const first = tracker.begin()
    const second = tracker.begin()

    expect(tracker.isCurrent(first)).toBe(false)
    expect(tracker.isCurrent(second)).toBe(true)
  })

  it('invalidates in-flight tokens when reset', () => {
    const tracker = createRequestTracker()

    const token = tracker.begin()
    tracker.invalidate()

    expect(tracker.isCurrent(token)).toBe(false)
  })
})

describe('getAutoSelectedTable', () => {
  it('chooses the first detected table when table mode has no selection', () => {
    expect(getAutoSelectedTable('table', '', ['orders', 'customers'])).toBe('orders')
  })

  it('preserves the current table selection when one already exists', () => {
    expect(getAutoSelectedTable('table', 'customers', ['orders', 'customers'])).toBe('customers')
  })

  it('does not auto-select while query mode is active', () => {
    expect(getAutoSelectedTable('query', '', ['orders', 'customers'])).toBe('')
  })
})

describe('withTimeout', () => {
  it('resolves when the source promise wins the race', async () => {
    vi.useFakeTimers()

    await expect(withTimeout(Promise.resolve('ok'), 1000, 'timed out')).resolves.toBe('ok')

    expect(vi.getTimerCount()).toBe(0)
  })

  it('rejects when the timeout elapses first', async () => {
    vi.useFakeTimers()

    const result = withTimeout(new Promise<string>(() => {}), 1000, 'timed out')
    const expectation = expect(result).rejects.toThrow('timed out')
    await vi.advanceTimersByTimeAsync(1000)

    await expectation
    expect(vi.getTimerCount()).toBe(0)
  })
})

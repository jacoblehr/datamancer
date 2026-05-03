import { describe, expect, it } from 'vitest'
import { createRequestTracker, getAutoSelectedTable } from '../requestTracking'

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
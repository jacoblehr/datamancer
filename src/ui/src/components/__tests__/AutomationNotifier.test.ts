import { describe, expect, it } from 'vitest'
import { automationMessage } from '../AutomationNotifier'

describe('automationMessage', () => {
  const base = { workflowId: 'w', workflowName: 'Orders' }
  it('summarises successes and failures', () => {
    expect(automationMessage({ ...base, event: { at: '', status: 'succeeded', file: 'feb.csv', message: '3 rows in → 2 rows out' } }))
      .toBe('Orders: ran (feb.csv) — 3 rows in → 2 rows out')
    expect(automationMessage({ ...base, event: { at: '', status: 'drift', file: 'feb.csv' } })).toContain('drift')
    expect(automationMessage({ ...base, event: { at: '', status: 'check_failed', message: 'check failed: x' } })).toBe('Orders failed: check failed: x')
  })
  it('stays quiet when nothing was new', () => {
    expect(automationMessage({ ...base, event: { at: '', status: 'skipped' } })).toBeNull()
  })
})

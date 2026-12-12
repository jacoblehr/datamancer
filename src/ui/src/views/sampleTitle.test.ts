import { describe, expect, it } from 'vitest'
import { sampleTitle } from './HomeView'

describe('sampleTitle', () => {
  it('drops the project prefix and capitalises the card title', () => {
    expect(sampleTitle('Sample: contact list cleanup')).toBe('Contact list cleanup')
    expect(sampleTitle('Sample: statement reconciliation')).toBe('Statement reconciliation')
    expect(sampleTitle('Orders')).toBe('Orders')
  })
})

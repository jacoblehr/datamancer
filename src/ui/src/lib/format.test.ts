import { describe, expect, it } from 'vitest'
import { stripDataExtension } from './format'

describe('stripDataExtension', () => {
  it('removes a known data extension', () => {
    expect(stripDataExtension('Clean members-january.csv')).toBe('Clean members-january')
    expect(stripDataExtension('Members.XLSX')).toBe('Members')
  })

  it('keeps other dots', () => {
    expect(stripDataExtension('report v1.2')).toBe('report v1.2')
    expect(stripDataExtension('csv exports')).toBe('csv exports')
  })
})

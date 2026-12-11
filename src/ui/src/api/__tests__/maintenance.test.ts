import { describe, expect, it } from 'vitest'
import { formatBytes } from '../maintenance'

describe('formatBytes', () => {
  it('formats sizes', () => {
    expect(formatBytes(0)).toBe('0 B')
    expect(formatBytes(1536)).toBe('1.5 KB')
    expect(formatBytes(5 * 1024 ** 3)).toBe('5.0 GB')
    expect(formatBytes(250 * 1024 ** 2)).toBe('250 MB')
  })
})

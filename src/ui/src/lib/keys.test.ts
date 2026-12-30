import { describe, expect, it } from 'vitest'
import { isTabKey } from './keys'

// WebKitGTK's Shift+Tab has no key name; only the physical key identifies it.
const event = (key: string, code = '', keyCode = 0) => ({ key, code, keyCode }) as KeyboardEvent

describe('isTabKey', () => {
  it('accepts Tab and the unnamed Tab that WebKitGTK sends with Shift', () => {
    expect(isTabKey(event('Tab'))).toBe(true)
    expect(isTabKey(event('Unidentified', 'Tab'))).toBe(true)
    expect(isTabKey(event('Unidentified', '', 9))).toBe(true)
  })
  it('refuses other keys, including other unnamed ones', () => {
    expect(isTabKey(event('Enter', 'Enter', 13))).toBe(false)
    expect(isTabKey(event('Unidentified', 'KeyA', 65))).toBe(false)
    expect(isTabKey(event('Unidentified'))).toBe(false)
  })
})

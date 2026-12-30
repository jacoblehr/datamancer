import { describe, expect, it } from 'vitest'
import { spokenText, visibleWhitespace } from './whitespace'

describe('visibleWhitespace', () => {
  it('leaves single spaces between words plain', () => {
    expect(visibleWhitespace('Grace Kim')).toEqual([{ text: 'Grace Kim' }])
    expect(visibleWhitespace('')).toEqual([])
  })

  it('marks leading and trailing spaces', () => {
    expect(visibleWhitespace('  Grace Kim ')).toEqual([
      { text: '··', whitespace: '2 spaces' },
      { text: 'Grace Kim' },
      { text: '·', whitespace: '1 space' },
    ])
  })

  it('marks runs of spaces, tabs, line breaks and non-breaking spaces', () => {
    expect(visibleWhitespace('a  b\tc\nd\u00a0e')).toEqual([
      { text: 'a' }, { text: '··', whitespace: '2 spaces' },
      { text: 'b' }, { text: '⇥', whitespace: '1 tab' },
      { text: 'c' }, { text: '↵', whitespace: '1 line break' },
      { text: 'd' }, { text: '⍽', whitespace: '1 non-breaking space' },
      { text: 'e' },
    ])
  })

  it('marks a value that is only whitespace', () => {
    expect(visibleWhitespace(' ')).toEqual([{ text: '·', whitespace: '1 space' }])
  })

  it('marks and names a zero-width space, a word joiner and a lone carriage return', () => {
    expect(visibleWhitespace('\u200b')).toEqual([{ text: '⟨ZWSP⟩', whitespace: '1 zero-width space' }])
    expect(visibleWhitespace('a\u2060b')).toEqual([{ text: 'a' }, { text: '⟨WJ⟩', whitespace: '1 word joiner' }, { text: 'b' }])
    expect(visibleWhitespace('\r')).toEqual([{ text: '␍', whitespace: '1 carriage return' }])
    expect(spokenText('\u2003\u2003x\u0001')).toBe('[2 spaces U+2003]x[1 control character U+0001]')
    expect(spokenText('Grace Kim')).toBe('Grace Kim')
  })

  // The class mirrors profiler.BlankPattern: nothing it counts as blank may draw as nothing.
  it('draws a named, visible mark for every character a blank value can hold', () => {
    const blank = /[\s\p{Z}\p{Cc}\u200B\u2060\uFEFF]/u
    let checked = 0
    for (let code = 0; code <= 0xffff; code++) {
      const ch = String.fromCharCode(code)
      if (!blank.test(ch)) continue
      checked++
      const [part, ...rest] = visibleWhitespace(ch)
      expect(rest).toEqual([])
      expect(part.text, `U+${code.toString(16)}`).toMatch(/^[^\s\p{Z}\p{Cc}\p{Cf}]+$/u)
      expect(part.whitespace).toMatch(/^1 [a-z]/)
    }
    expect(checked).toBeGreaterThan(80)
  })
})

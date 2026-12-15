import { describe, expect, it } from 'vitest'
import { visibleWhitespace } from './whitespace'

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
})

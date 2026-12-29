import { renderToStaticMarkup } from 'react-dom/server'
import { expect, test } from 'vitest'
import { blankText } from '../views/profile/blankText'
import { CellText } from './VisibleWhitespace'

// Null, empty text and spaces must differ by text or marks, not only by colour.
test('null, empty and spaces are told apart without colour', () => {
  const text = (value: unknown) => renderToStaticMarkup(<CellText value={value} />).replace(/<[^>]*>/g, '')
  expect(text(null)).toBe('null')
  expect(text('')).toBe('empty')
  expect(text('   ')).toBe('···')
  expect(text(' Ada ')).toBe('·Ada·')
  expect(renderToStaticMarkup(<CellText value="empty" />)).not.toContain('<em')
})

test('a blank count says what it is made of', () => {
  expect(blankText({ blankCount: 0, nullCount: 0 })).toBe('0 blank')
  expect(blankText({ blankCount: 3, nullCount: 1 })).toBe('3 blank (2 empty or spaces, 1 null)')
})

test('invisible characters are drawn as marks with accessible names', () => {
  for (const [value, mark, name] of [['\u200b', '⟨ZWSP⟩', '1 zero-width space'], ['\u2060', '⟨WJ⟩', '1 word joiner'], ['\r', '␍', '1 carriage return']]) {
    const html = renderToStaticMarkup(<CellText value={value} />)
    expect(html).toContain(`role="img" title="${name}" aria-label="${name}">${mark}</span>`)
  }
})

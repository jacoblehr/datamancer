import { renderToStaticMarkup } from 'react-dom/server'
import { expect, test } from 'vitest'
import { blankText } from '../views/profile/blankText'
import { CellText } from './VisibleWhitespace'

const html = (value: unknown) => renderToStaticMarkup(<CellText value={value} />)
const marked = (name: string, mark: string) =>
  `<span class="whitespace-mark rounded-sm bg-warning/15 text-warning" role="img" title="${name}" aria-label="${name}">${mark}</span>`

// Null, empty text and spaces must differ by text or marks, not only by colour.
test('null, empty and spaces are told apart without colour', () => {
  expect(html(null)).toBe('<em class="text-gray-500">null</em>')
  expect(html('')).toBe('<em class="text-gray-500">empty</em>')
  expect(html('   ')).toBe(marked('3 spaces', '···'))
  expect(html(' Ada ')).toBe(`${marked('1 space', '·')}<span>Ada</span>${marked('1 space', '·')}`)
  // The word "empty" in the data is plain text, not the marker.
  expect(html('empty')).toBe('<span>empty</span>')
})

test('a blank count says what it is made of', () => {
  expect(blankText({ blankCount: 0, nullCount: 0 })).toBe('0 blank')
  expect(blankText({ blankCount: 3, nullCount: 1 })).toBe('3 blank (2 empty or spaces, 1 null)')
})

test('invisible characters are drawn as marks with accessible names', () => {
  expect(html('\u200b')).toBe(marked('1 zero-width space', '⟨ZWSP⟩'))
  expect(html('\u2060')).toBe(marked('1 word joiner', '⟨WJ⟩'))
  expect(html('\r')).toBe(marked('1 carriage return', '␍'))
})

/** A piece of a cell value: plain text, or whitespace drawn with visible marks. */
export interface ValuePart {
  text: string
  /** Set for whitespace the user could not otherwise see; text holds the marks. */
  whitespace?: string
}

const MARKS: Record<string, string> = { ' ': '·', '\t': '⇥', '\n': '↵', '\r': '', '\u00a0': '⍽' }

function describe(run: string): string {
  const counts = new Map<string, number>()
  for (const ch of run) {
    const name = ch === ' ' ? 'space' : ch === '\t' ? 'tab' : ch === '\n' || ch === '\r' ? 'line break' : ch === '\u00a0' ? 'non-breaking space' : 'whitespace'
    counts.set(name, (counts.get(name) ?? 0) + 1)
  }
  return [...counts].map(([name, n]) => `${n} ${name}${n === 1 ? '' : 's'}`).join(', ')
}

/**
 * Splits a value so whitespace that cannot be seen is marked: leading or
 * trailing whitespace, runs of spaces, and any tab, line break or
 * non-breaking space. A single space between words stays plain, so a
 * before/after diff of a trim or replace shows what actually changed.
 */
export function visibleWhitespace(value: string): ValuePart[] {
  const parts: ValuePart[] = []
  let last = 0
  for (const match of value.matchAll(/\s+/g)) {
    const run = match[0]
    const start = match.index
    const end = start + run.length
    if (start > 0 && end < value.length && run === ' ') continue
    if (start > last) parts.push({ text: value.slice(last, start) })
    parts.push({ text: [...run].map((ch) => MARKS[ch] ?? '␣').join(''), whitespace: describe(run) })
    last = end
  }
  if (last < value.length) parts.push({ text: value.slice(last) })
  return parts
}

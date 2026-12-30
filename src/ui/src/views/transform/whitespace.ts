/** A piece of a cell value: plain text, or whitespace drawn with visible marks. */
export interface ValuePart {
  text: string
  /** Set for whitespace the user could not otherwise see; text holds the marks. */
  whitespace?: string
}

/**
 * Every character a blank value can be made of (the backend's
 * profiler.BlankPattern): whitespace, separators, controls and the invisible
 * zero-width space, word joiner and byte order mark. Each one must be drawn.
 */
const HIDDEN_RUN = /[\s\p{Z}\p{Cc}\u200B\u2060\uFEFF]+/gu

/** Characters with their own mark and name. */
const KNOWN: Record<string, [mark: string, name: string]> = {
  ' ': ['·', 'space'],
  '\t': ['⇥', 'tab'],
  '\n': ['↵', 'line break'],
  '\v': ['␋', 'vertical tab'],
  '\f': ['␌', 'form feed'],
  '\r': ['␍', 'carriage return'],
  '\u00a0': ['⍽', 'non-breaking space'],
  '\u2028': ['⟨LS⟩', 'line separator'],
  '\u2029': ['⟨PS⟩', 'paragraph separator'],
  '\u200b': ['⟨ZWSP⟩', 'zero-width space'],
  '\u2060': ['⟨WJ⟩', 'word joiner'],
  '\ufeff': ['⟨BOM⟩', 'byte order mark'],
}

/** The mark drawn for a hidden character and the words that name it. */
function mark(ch: string): [mark: string, name: string] {
  if (KNOWN[ch]) return KNOWN[ch]
  const code = `U+${ch.codePointAt(0)!.toString(16).toUpperCase().padStart(4, '0')}`
  return /\p{Cc}/u.test(ch) ? [`⟨${code}⟩`, `control character ${code}`] : ['␣', `space ${code}`]
}

/** "space U+2003" pluralises its noun, not its code. */
const plural = (name: string) => name.replace(/^([^U]*?)( U\+[0-9A-F]+)?$/, '$1s$2')

function describe(run: string): string {
  const counts = new Map<string, number>()
  for (const ch of run) {
    const name = mark(ch)[1]
    counts.set(name, (counts.get(name) ?? 0) + 1)
  }
  return [...counts].map(([name, n]) => `${n} ${n === 1 ? name : plural(name)}`).join(', ')
}

/**
 * Splits a value so characters that cannot be seen are marked: leading or
 * trailing whitespace, runs of spaces, and any tab, line break, other space,
 * control or zero-width character. A single space between words stays plain,
 * so a before/after diff of a trim or replace shows what actually changed.
 */
export function visibleWhitespace(value: string): ValuePart[] {
  const parts: ValuePart[] = []
  let last = 0
  for (const match of value.matchAll(HIDDEN_RUN)) {
    const run = match[0]
    const start = match.index
    const end = start + run.length
    if (start > 0 && end < value.length && run === ' ') continue
    if (start > last) parts.push({ text: value.slice(last, start) })
    parts.push({ text: [...run].map((ch) => mark(ch)[0]).join(''), whitespace: describe(run) })
    last = end
  }
  if (last < value.length) parts.push({ text: value.slice(last) })
  return parts
}

/** A value as words, for a label read aloud: marked runs are named in brackets. */
export function spokenText(value: string): string {
  return visibleWhitespace(value).map((part) => part.whitespace ? `[${part.whitespace}]` : part.text).join('')
}

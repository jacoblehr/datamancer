import { visibleWhitespace } from '../views/transform/whitespace'

/**
 * Text with whitespace people could not otherwise see (leading or trailing
 * spaces, runs, tabs, line breaks) drawn as marks, so `NORTH` and `NORTH `
 * never look like the same value.
 */
export function VisibleWhitespace({ value }: { value: string }) {
  return <>{visibleWhitespace(value).map((part, i) => part.whitespace
    ? <span key={i} className="whitespace-mark rounded-sm bg-warning/15 text-warning" role="img" title={part.whitespace} aria-label={part.whitespace}>{part.text}</span>
    : <span key={i}>{part.text}</span>)}</>
}

/**
 * A table cell's value, so that null, empty text and spaces never look alike:
 * null and empty are words in italics, spaces are drawn as marks.
 */
export function CellText({ value }: { value: unknown }) {
  if (value === null || value === undefined) return <em className="text-gray-500">null</em>
  if (value === '') return <em className="text-gray-500">empty</em>
  return <VisibleWhitespace value={typeof value === 'object' ? JSON.stringify(value) : String(value)} />
}

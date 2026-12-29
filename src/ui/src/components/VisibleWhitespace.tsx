import { visibleWhitespace } from '../views/transform/whitespace'

/**
 * Text with whitespace people could not otherwise see (leading or trailing
 * spaces, runs, tabs, line breaks) drawn as marks, so `NORTH` and `NORTH `
 * never look like the same value.
 */
export function VisibleWhitespace({ value }: { value: string }) {
  return <>{visibleWhitespace(value).map((part, i) => part.whitespace
    ? <span key={i} className="whitespace-mark rounded-sm bg-warning/15 text-warning" title={part.whitespace} aria-label={part.whitespace}>{part.text}</span>
    : <span key={i}>{part.text}</span>)}</>
}

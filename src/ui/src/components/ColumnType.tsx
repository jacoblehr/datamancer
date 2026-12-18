import clsx from 'clsx'
import { Braces, Calendar, Hash, HelpCircle, ToggleLeft, Type, type LucideIcon } from 'lucide-react'

/**
 * Column types are told apart by glyph and icon, not colour: status colours
 * (success, warning, danger, info) keep their meaning, and a date column is
 * not a warning.
 */
const COLUMN_TYPES: Record<string, { label: string; glyph: string; Icon: LucideIcon }> = {
  string: { label: 'String', glyph: 'T', Icon: Type },
  integer: { label: 'Integer', glyph: '#', Icon: Hash },
  float: { label: 'Float', glyph: '~', Icon: Hash },
  boolean: { label: 'Boolean', glyph: '⊞', Icon: ToggleLeft },
  date: { label: 'Date', glyph: 'D', Icon: Calendar },
  json: { label: 'JSON', glyph: '{}', Icon: Braces },
  unknown: { label: 'Unknown', glyph: '?', Icon: HelpCircle },
}

/** Every glyph and its meaning, for the glyph tooltip. */
export const TYPE_LEGEND = Object.entries(COLUMN_TYPES)
  .filter(([type]) => type !== 'unknown')
  .map(([, meta]) => `${meta.glyph} ${meta.label.toLowerCase()}`)
  .join(' · ')

export function columnTypeMeta(type: string) {
  return COLUMN_TYPES[type] ?? COLUMN_TYPES.unknown
}

/**
 * Explains a column whose stored type differs from what its values look like,
 * e.g. text that holds dates. Null when the two agree or one is unknown.
 */
export function typeMismatch(stored: string | undefined, inferred: string | undefined): string | null {
  if (!stored || !inferred || stored === inferred) return null
  if (stored === 'integer' && inferred === 'float') return null
  return `Stored as ${columnTypeMeta(stored).label.toLowerCase()}; values look like ${columnTypeMeta(inferred).label.toLowerCase()}`
}

/** The one-character type marker in grid headers and column lists. */
export function TypeGlyph({ type, inferred, className }: { type: string; inferred?: string; className?: string }) {
  const meta = columnTypeMeta(type)
  const mismatch = typeMismatch(type, inferred)
  return (
    <span
      className={clsx('w-4 flex-shrink-0 text-center font-mono text-2xs font-bold leading-none text-gray-400',
        mismatch && 'underline decoration-dotted decoration-warning underline-offset-2', className)}
      title={`${mismatch ?? `${meta.label} column`}\nTypes: ${TYPE_LEGEND}`}
      aria-label={mismatch ?? `${meta.label} column`}
    >
      {meta.glyph}
    </span>
  )
}

/** A neutral type badge; notes when the stored type differs. */
export function TypeBadge({ type, stored }: { type: string; stored?: string }) {
  const meta = columnTypeMeta(type)
  const mismatch = typeMismatch(stored, type)
  return (
    <span
      className="badge flex-none gap-1 border border-surface-border bg-surface-overlay font-medium text-gray-300"
      title={mismatch ?? meta.label}
    >
      <meta.Icon size={10} aria-hidden />
      {type}
      {mismatch && <span className="font-normal text-gray-400">· stored as {stored}</span>}
    </span>
  )
}

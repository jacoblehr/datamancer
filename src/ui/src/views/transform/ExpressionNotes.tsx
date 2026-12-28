import { useEffect, useState } from 'react'
import { catalogApi, type CookbookItem } from '../../api/catalog'
import { Field } from './Field'
import { exampleForColumn } from '../../lib/compareParse'

export const expressionPlaceholder = { derived: 'round(quantity * unit_price, 2)', filter: "status IN ('paid', 'shipped') AND amount > 0" }

/** SQL syntax and behavior shown under every expression field. */
function ExpressionNotes({ filter }: { filter?: boolean }) {
  return (
    <>
      <p className="mt-1 text-2xs text-gray-500">
        {filter
          ? 'SQL. Rows where this is true. An empty result counts as not true: keep drops those rows and remove keeps them. '
          : 'SQL. '}
        Text goes in single quotes ('paid'); double quotes name a column. Columns keep their types, and an empty value stays empty: empty × 2 is empty, so use coalesce(x, 0). No subqueries, aggregates, or functions that change between runs (random, now, today).
      </p>
    </>
  )
}

export function ExpressionField({ label, params, placeholder, onChange, filter, column, strict }: {
  label: string
  params: Record<string, string>
  placeholder: string
  onChange: (value: string) => void
  filter?: boolean
  /** The column an inserted example should read, in place of its stand-in name. */
  column?: string
  /** Leave out examples that turn unreadable text into empty. */
  strict?: boolean
}) {
  return (
    <Field label={label}>
      <input className="field-input-mono" value={params.expression ?? ''} onChange={(event) => onChange(event.target.value)} placeholder={placeholder} />
      <ExampleChooser filter={Boolean(filter)} strict={strict} onPick={(expression) => onChange(exampleForColumn(expression, column))} />
      <ExpressionNotes filter={filter} />
    </Field>
  )
}

/** The cookbook entries that fit a step: conditions for a filter, values for a derived column. */
export function examplesFor(items: CookbookItem[], filter: boolean, strict = false): CookbookItem[] {
  // In a comparison, two unreadable values that both become empty would match.
  return items.filter((item) => Boolean(item.filter) === filter && !(strict && /\btry_/i.test(item.expression)))
}

/**
 * Picks a tested example into the expression field. It is optional help: if the
 * cookbook cannot be loaded, nothing is shown.
 */
export function ExampleChooser({ filter, onPick, items, strict }: { filter: boolean; onPick: (expression: string) => void; items?: CookbookItem[]; strict?: boolean }) {
  const [loaded, setLoaded] = useState<CookbookItem[]>(items ?? [])
  useEffect(() => {
    if (items) return
    let live = true
    catalogApi.cookbook().then((next) => { if (live) setLoaded(next) }).catch(() => undefined)
    return () => { live = false }
  }, [items])
  const choices = examplesFor(items ?? loaded, filter, strict)
  if (choices.length === 0) return null
  return (
    <label className="mt-1 block text-2xs text-gray-500">
      Insert an example
      <select
        className="field-input text-xs"
        value=""
        onChange={(event) => {
          const picked = choices.find((item) => item.task === event.target.value)
          if (picked) onPick(picked.expression)
        }}
      >
        <option value="">Choose a task…</option>
        {choices.map((item) => <option key={item.task} value={item.task}>{item.task}</option>)}
      </select>
    </label>
  )
}

import { useEffect, useState } from 'react'
import { catalogApi, type CookbookItem } from '../../api/catalog'
import { Field } from './Field'

export const expressionPlaceholder = { derived: 'round(quantity * unit_price, 2)', filter: "status IN ('paid', 'shipped') AND amount > 0" }

/**
 * A step saved before classic expressions were removed has no `lang`. It will
 * not run until its expression is rewritten in SQL; editing the expression
 * marks it as SQL.
 */
export function savedInRemovedLanguage(params: Record<string, string>): boolean {
  return params.lang !== 'sql' && Boolean(params.expression?.trim())
}

/** Help shown under every expression field: what the expression language is, and what changed for older steps. */
export function ExpressionNotes({ params, filter }: { params: Record<string, string>; filter?: boolean }) {
  return (
    <>
      {savedInRemovedLanguage(params) && (
        <p role="alert" className="text-2xs text-warning">
          This step was written for the removed classic expression language and will not run as it is. Rewrite the expression in SQL: text in single quotes, <code>=</code> for equality, so <code>status == "paid"</code> becomes <code>status = 'paid'</code>. Then preview and save.
        </p>
      )}
      <p className="mt-1 text-2xs text-gray-500">
        {filter
          ? 'SQL. Rows where this is true. An empty result counts as not true: keep drops those rows and remove keeps them. '
          : 'SQL. '}
        Text goes in single quotes ('paid'); double quotes name a column. Columns keep their types, and an empty value stays empty: empty × 2 is empty, so use coalesce(x, 0). No subqueries, aggregates, or functions that change between runs (random, now, today).
      </p>
    </>
  )
}

export function ExpressionField({ label, params, placeholder, onChange, filter }: {
  label: string
  params: Record<string, string>
  placeholder: string
  onChange: (value: string) => void
  filter?: boolean
}) {
  return (
    <Field label={label}>
      <input className="field-input-mono" value={params.expression ?? ''} onChange={(event) => onChange(event.target.value)} placeholder={placeholder} />
      <ExampleChooser filter={Boolean(filter)} onPick={onChange} />
      <ExpressionNotes params={params} filter={filter} />
    </Field>
  )
}

/** The cookbook entries that fit a step: conditions for a filter, values for a derived column. */
export function examplesFor(items: CookbookItem[], filter: boolean): CookbookItem[] {
  return items.filter((item) => Boolean(item.filter) === filter)
}

/**
 * Picks a tested example into the expression field. It is optional help: if the
 * cookbook cannot be loaded, nothing is shown.
 */
export function ExampleChooser({ filter, onPick, items }: { filter: boolean; onPick: (expression: string) => void; items?: CookbookItem[] }) {
  const [loaded, setLoaded] = useState<CookbookItem[]>(items ?? [])
  useEffect(() => {
    if (items) return
    let live = true
    catalogApi.cookbook().then((next) => { if (live) setLoaded(next) }).catch(() => undefined)
    return () => { live = false }
  }, [items])
  const choices = examplesFor(items ?? loaded, filter)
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

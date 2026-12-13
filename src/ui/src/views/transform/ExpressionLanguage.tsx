import { Field } from './Field'

/** Which expression language a step uses. The classic language is the default and never changes. */
export function ExpressionLanguage({ params, updateParam }: { params: Record<string, string>; updateParam: (key: string, value: string) => void }) {
  const sql = params.lang === 'sql'
  return (
    <Field label="Expression language">
      <select className="field-input text-xs" value={sql ? 'sql' : ''} onChange={(event) => updateParam('lang', event.target.value)}>
        <option value="">Classic (text rules)</option>
        <option value="sql">SQL (typed: arithmetic, and/or, CASE)</option>
      </select>
      <p className="mt-1 text-2xs text-gray-500">
        {sql
          ? 'Columns keep their types, and an empty value stays empty: empty × 2 is empty. Use coalesce(x, 0) to replace it. No subqueries, aggregates, or functions that change between runs (random, now, today).'
          : 'Classic expressions compare as text and have no arithmetic or and/or. Choose SQL for those.'}
      </p>
    </Field>
  )
}

export const classicPlaceholder = { derived: 'lower(email)', filter: 'status == "active"' }
export const sqlPlaceholder = { derived: 'round(quantity * unit_price, 2)', filter: "status IN ('paid', 'shipped') AND amount > 0" }

import { Field } from './Field'

/**
 * Which expression language a step uses. SQL is for new steps. The classic
 * language is legacy and frozen: it stays selectable so existing steps keep
 * their meaning, and an existing step always shows the language it was saved with.
 */
export function ExpressionLanguage({ params, updateParam }: { params: Record<string, string>; updateParam: (key: string, value: string) => void }) {
  const sql = params.lang === 'sql'
  return (
    <Field label="Expression language">
      <select className="field-input text-xs" value={sql ? 'sql' : ''} onChange={(event) => updateParam('lang', event.target.value)}>
        <option value="sql">SQL (typed: arithmetic, and/or, CASE)</option>
        <option value="">Classic (legacy)</option>
      </select>
      <p className="mt-1 text-2xs text-gray-500">
        {sql
          ? "Text goes in single quotes ('paid'); double quotes name a column. Columns keep their types, and an empty value stays empty: empty × 2 is empty, so use coalesce(x, 0). No subqueries, aggregates, or functions that change between runs (random, now, today)."
          : 'Legacy: kept exactly as it was so saved steps give the same results. Values compare as text, with no arithmetic or and/or. Choose SQL for new steps.'}
      </p>
    </Field>
  )
}

export const classicPlaceholder = { derived: 'lower(email)', filter: 'status == "active"' }
export const sqlPlaceholder = { derived: 'round(quantity * unit_price, 2)', filter: "status IN ('paid', 'shipped') AND amount > 0" }

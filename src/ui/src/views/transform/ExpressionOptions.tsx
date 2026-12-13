import type { TransformOp } from '../../types'
import { Field } from './Field'
import { classicPlaceholder, ExpressionLanguage, sqlPlaceholder } from './ExpressionLanguage'

export function ExpressionOptions({ op, params, updateParam }: { op: TransformOp; params: Record<string, string>; updateParam: (key: string, value: string) => void }) {
  return (
    <>
    {op === 'sql' && (
      <Field label="SQL query">
        <textarea
          className="field-input-mono min-h-28"
          value={params.query ?? ''}
          onChange={(e) => updateParam('query', e.target.value)}
          placeholder={'SELECT name, lower(email) AS email\nFROM input\nWHERE email IS NOT NULL'}
          spellCheck={false}
        />
        <p className="mt-1 text-2xs text-gray-500">One SELECT over the table <code>input</code>. Runs in an isolated sandbox with no file or network access.</p>
      </Field>
    )}

    {op === 'derived' && (
      <>
        <ExpressionLanguage params={params} updateParam={updateParam} />
        <Field label="Expression">
          <input
            className="field-input-mono"
            value={params.expression ?? ''}
            onChange={(e) => updateParam('expression', e.target.value)}
            placeholder={params.lang === 'sql' ? sqlPlaceholder.derived : classicPlaceholder.derived}
          />
        </Field>
      </>
    )}
    </>
  )
}

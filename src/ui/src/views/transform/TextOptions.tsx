import type { TransformOp } from '../../types'
import { needsParam } from './spec'
import { Field } from './Field'

export function TextOptions({ op, params, updateParam }: { op: TransformOp; params: Record<string, string>; updateParam: (key: string, value: string) => void }) {
  return (
    <>
    {needsParam(op, 'pattern') && (
      <Field label="Pattern (regex)">
        <input
          className="field-input-mono"
          value={params.pattern ?? ''}
          onChange={(e) => updateParam('pattern', e.target.value)}
          placeholder="e.g. \d+"
        />
      </Field>
    )}

    {needsParam(op, 'format') && (
      <Field label="Date format">
        <input
          className="field-input-mono"
          value={params.format ?? ''}
          onChange={(e) => updateParam('format', e.target.value)}
          placeholder="e.g. %d/%m/%Y"
        />
        <p className="mt-1 text-2xs text-gray-500">%d day, %m month, %Y year (%b for Jan). Year-first and written-month dates are always read; set a format for day/month dates, whose order is never guessed.</p>
      </Field>
    )}

    {op === 'replace' && (
      <>
        <Field label="Match mode">
          <select className="field-input" value={params.mode || 'substring'} onChange={(e) => updateParam('mode', e.target.value)}>
            <option value="substring">Anywhere in the cell</option>
            <option value="exact">Whole cell only</option>
          </select>
        </Field>
        <Field label="Find">
          <input className="field-input" value={params.from ?? ''} onChange={(e) => updateParam('from', e.target.value)} />
        </Field>
        <Field label="Replace with">
          <input className="field-input" value={params.to ?? ''} onChange={(e) => updateParam('to', e.target.value)} />
        </Field>
      </>
    )}

    {op === 'split' && (
      <>
        <Field label="Separator">
          <input
            className="field-input"
            value={params.sep ?? ''}
            onChange={(e) => updateParam('sep', e.target.value)}
            placeholder=","
          />
        </Field>
        <Field label="Index (0-based)">
          <input
            className="field-input"
            value={params.index ?? ''}
            onChange={(e) => updateParam('index', e.target.value)}
            placeholder="0"
            inputMode="numeric"
          />
        </Field>
      </>
    )}

    {op === 'fill_null' && (
      <Field label="Fill value">
        <input className="field-input" value={params.value ?? ''} onChange={(e) => updateParam('value', e.target.value)} />
      </Field>
    )}

    {op === 'parse_json' && (
      <Field label="Key path (optional)">
        <input
          className="field-input-mono"
          value={params.key ?? ''}
          onChange={(e) => updateParam('key', e.target.value)}
          placeholder="e.g. name"
        />
        <p className="mt-1 text-2xs text-gray-500">Extract a top-level key from each JSON object.</p>
      </Field>
    )}
    </>
  )
}

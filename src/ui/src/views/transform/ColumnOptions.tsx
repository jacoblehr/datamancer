import { Minus, Plus } from 'lucide-react'
import type { TransformOp, Column } from '../../types'
import type { EnumPair } from './spec'
import { Field } from './Field'

export function ColumnOptions({ op, params, updateParam, allCols, enumPairs, updateEnumPair, addEnumPair, removeEnumPair }: { op: TransformOp; params: Record<string, string>; updateParam: (key: string, value: string) => void; allCols: Column[]; enumPairs: EnumPair[]; updateEnumPair: (index: number, field: 'from' | 'to', value: string) => void; addEnumPair: () => void; removeEnumPair: (index: number) => void }) {
  return (
    <>
    {op === 'select_columns' && (
      <Field label="Mode">
        <select className="field-input text-xs" value={params.mode ?? 'keep'} onChange={(e) => updateParam('mode', e.target.value)}>
          <option value="keep">Keep only the selected columns</option>
          <option value="drop">Drop the selected columns</option>
        </select>
      </Field>
    )}

    {op === 'assert' && (
      <>
        <Field label="Check">
          <select className="field-input text-xs" value={params.check ?? ''} onChange={(e) => updateParam('check', e.target.value)}>
            <option value="">Choose a check…</option>
            <option value="unique">Values are unique (no duplicate keys)</option>
            <option value="not_null">Share of values that are not null</option>
            <option value="nonblank">Values are not blank (empty, spaces or null)</option>
            <option value="row_count">Row count is within a range</option>
          </select>
        </Field>
        {params.check === 'unique' && (
          <Field label="Key columns">
            <div className="max-h-40 space-y-0.5 overflow-y-auto rounded border border-surface-border p-1.5">
              {allCols.map((c) => {
                const keys = (params.columns ?? '').split(',').filter(Boolean)
                return (
                  <label key={c.name} className="flex items-center gap-2 text-xs text-gray-200">
                    <input
                      type="checkbox"
                      checked={keys.includes(c.name)}
                      onChange={(e) => updateParam('columns', (e.target.checked ? [...keys, c.name] : keys.filter((k) => k !== c.name)).join(','))}
                    />
                    <span className="font-mono">{c.name}</span>
                  </label>
                )
              })}
            </div>
          </Field>
        )}
        {params.check === 'nonblank' && (
          <Field label="Column">
            <select className="field-input text-xs" value={params.column ?? ''} onChange={(e) => updateParam('column', e.target.value)}>
              <option value="">Select column…</option>
              {allCols.map((c) => <option key={c.name} value={c.name}>{c.name}</option>)}
            </select>
          </Field>
        )}
        {params.check === 'not_null' && (
          <>
            <Field label="Column">
              <select className="field-input text-xs" value={params.column ?? ''} onChange={(e) => updateParam('column', e.target.value)}>
                <option value="">Select column…</option>
                {allCols.map((c) => <option key={c.name} value={c.name}>{c.name}</option>)}
              </select>
            </Field>
            <Field label="Not null at least (%)">
              <input className="field-input" inputMode="decimal" placeholder="100" value={params.minPercent ?? ''} onChange={(e) => updateParam('minPercent', e.target.value)} />
            </Field>
            <p className="text-xs text-gray-400">Empty text and spaces count as filled. To stop them, use Values are not blank.</p>
          </>
        )}
        {params.check === 'row_count' && (
          <div className="grid grid-cols-2 gap-2">
            <Field label="At least">
              <input className="field-input" inputMode="numeric" value={params.min ?? ''} onChange={(e) => updateParam('min', e.target.value)} />
            </Field>
            <Field label="At most">
              <input className="field-input" inputMode="numeric" value={params.max ?? ''} onChange={(e) => updateParam('max', e.target.value)} />
            </Field>
          </div>
        )}
      </>
    )}

    {op === 'cast' && (
      <Field label="New type">
        <select className="field-input text-xs" value={params.type ?? ''} onChange={(e) => updateParam('type', e.target.value)}>
          <option value="">Select a type…</option>
          <option value="integer">Integer (whole numbers)</option>
          <option value="float">Decimal number</option>
          <option value="boolean">True / false</option>
          <option value="date">Date (YYYY-MM-DD)</option>
          <option value="string">Text</option>
        </select>
        <p className="mt-1 text-xs text-gray-400">Values that can't be converted become empty, and runs report how many. Use Parse dates for other date formats.</p>
      </Field>
    )}

    {op === 'rename_columns' && (
      <Field label="Renames">
        <div className="space-y-1.5">
          {enumPairs.map((pair, i) => (
            <div key={i} className="grid grid-cols-[1fr_auto_1fr_auto] items-center gap-1">
              <select className="field-input py-1 text-xs" value={pair.from} aria-label={`Column to rename ${i + 1}`} onChange={(e) => updateEnumPair(i, 'from', e.target.value)}>
                <option value="">Column…</option>
                {allCols.map((c) => <option key={c.name} value={c.name}>{c.name}</option>)}
              </select>
              <span className="text-gray-500" aria-hidden>→</span>
              <input className="field-input-mono py-1 text-xs" placeholder="new name" aria-label={`New name ${i + 1}`} value={pair.to} onChange={(e) => updateEnumPair(i, 'to', e.target.value)} />
              <button className="icon-btn h-6 w-6 text-gray-500 hover:text-danger" onClick={() => removeEnumPair(i)} aria-label="Remove rename">
                <Minus size={12} />
              </button>
            </div>
          ))}
          <button className="flex items-center gap-1 text-xs text-brand hover:text-brand-hover" onClick={addEnumPair}>
            <Plus size={11} aria-hidden /> Add rename
          </button>
        </div>
      </Field>
    )}
    </>
  )
}

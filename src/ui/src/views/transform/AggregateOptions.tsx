import { Minus, Plus } from 'lucide-react'
import type { Column } from '../../types'
import type { Aggregation } from './spec'
import { Field } from './Field'

const AGGREGATE_FUNCTIONS: ReadonlyArray<readonly [string, string]> = [
  ['count', 'Count rows'],
  ['count_distinct', 'Count distinct'],
  ['sum', 'Sum'],
  ['avg', 'Average'],
  ['min', 'Minimum'],
  ['max', 'Maximum'],
]

export function AggregateOptions({ allCols, params, updateParam, aggregations, updateAggregation, addAggregation, removeAggregation }: {
  allCols: Column[]
  params: Record<string, string>
  updateParam: (key: string, value: string) => void
  aggregations: Aggregation[]
  updateAggregation: (index: number, patch: Partial<Aggregation>) => void
  addAggregation: () => void
  removeAggregation: (index: number) => void
}) {
  return (
    <Field label="Values">
      <div className="space-y-1.5">
        <label className="block space-y-1 text-gray-300">
          Pivot by
          <select className="field-input text-xs" value={params.pivotBy ?? ''} onChange={(e) => updateParam('pivotBy', e.target.value)}>
            <option value="">No pivot</option>
            {allCols.map((c) => <option key={c.name} value={c.name}>{c.name}</option>)}
          </select>
        </label>
        {params.pivotBy && <p className="text-xs text-gray-400">Add one value for each category to turn into a column. Give each output a name.</p>}
        {aggregations.map((agg, i) => (
          <div key={i} className="space-y-1 rounded border border-surface-border p-1.5">
            <div className="grid grid-cols-[1fr_1fr_auto] gap-1">
              <select className="field-input py-1 text-xs" value={agg.fn} aria-label={`Function ${i + 1}`} onChange={(e) => updateAggregation(i, { fn: e.target.value })}>
                {AGGREGATE_FUNCTIONS.map(([fn, label]) => <option key={fn} value={fn}>{label}</option>)}
              </select>
              <select className="field-input py-1 text-xs" value={agg.column} aria-label={`Column ${i + 1}`} onChange={(e) => updateAggregation(i, { column: e.target.value })}>
                <option value="">{agg.fn === 'count' ? 'All rows' : 'Column…'}</option>
                {allCols.map((c) => <option key={c.name} value={c.name}>{c.name}</option>)}
              </select>
              <button
                className="icon-btn h-6 w-6 text-gray-500 hover:text-danger"
                onClick={() => removeAggregation(i)}
                aria-label="Remove value"
              >
                <Minus size={12} />
              </button>
            </div>
            {params.pivotBy && <input className="field-input-mono py-1 text-xs" placeholder="Exact category to match"
              aria-label={`Pivot value ${i + 1}`} value={agg.equals ?? ''} onChange={(e) => updateAggregation(i, { equals: e.target.value })} />}
            <input className="field-input-mono py-1 text-xs" placeholder={params.pivotBy ? 'Output name (required)' : `name (default ${agg.column ? `${agg.fn}_${agg.column}` : agg.fn})`} aria-label={`Output name ${i + 1}`} value={agg.as} onChange={(e) => updateAggregation(i, { as: e.target.value })} />
          </div>
        ))}
        <button className="flex items-center gap-1 text-xs text-brand/80 hover:text-brand" onClick={addAggregation}>
          <Plus size={11} aria-hidden /> Add value
        </button>
        <p className="text-xs text-gray-400">One row per group, ordered by the group columns. With no group columns, one row for the whole table.</p>
      </div>
    </Field>
  )
}

import type { TransformOp, Column, Dataset } from '../../types'
import { Field } from './Field'
import { ExpressionField, expressionPlaceholder } from './ExpressionNotes'

export function RowOptions({ op, params, updateParam, allCols, datasets, datasetId, newJoin }: { op: TransformOp; params: Record<string, string>; updateParam: (key: string, value: string) => void; allCols: Column[]; datasets: Record<string, Dataset>; datasetId: string; newJoin?: boolean }) {
  return (
    <>
    {op === 'filter_rows' && (
      <>
        <ExpressionField
          label="Filter expression"
          params={params}
          placeholder={expressionPlaceholder.filter}
          filter
          onChange={(value) => updateParam('expression', value)}
        />
        <Field label="Mode">
          <select
            className="field-input text-xs"
            value={params.mode ?? 'keep'}
            onChange={(e) => updateParam('mode', e.target.value)}
          >
            <option value="keep">Keep matching rows</option>
            <option value="remove">Remove matching rows</option>
          </select>
        </Field>
      </>
    )}

    {op === 'dedup_rows' && (
      <Field label="Keep">
        <select
          className="field-input text-xs"
          value={params.keep ?? 'first'}
          onChange={(e) => updateParam('keep', e.target.value)}
        >
          <option value="first">First occurrence</option>
          <option value="last">Last occurrence</option>
        </select>
        <p className="mt-1 text-2xs text-gray-500">Deduplicates across all columns by default. Select specific columns above to scope deduplication.</p>
      </Field>
    )}

    {op === 'sort_rows' && (
      <>
        <Field label="Sort by column">
          <select
            className="field-input text-xs"
            value={params.column ?? ''}
            onChange={(e) => updateParam('column', e.target.value)}
          >
            <option value="">Select column…</option>
            {allCols.map((c) => (
              <option key={c.name} value={c.name}>{c.name}</option>
            ))}
          </select>
        </Field>
        <Field label="Direction">
          <select
            className="field-input text-xs"
            value={params.direction ?? 'asc'}
            onChange={(e) => updateParam('direction', e.target.value)}
          >
            <option value="asc">Ascending (A → Z, 0 → 9)</option>
            <option value="desc">Descending (Z → A, 9 → 0)</option>
          </select>
        </Field>
      </>
    )}

    {(op === 'join' || op === 'union') && (
      <>
        <Field label={op === 'join' ? 'Join with dataset' : 'Append rows from dataset'}>
          <select
            className="field-input text-xs"
            value={params.dataset ?? ''}
            onChange={(e) => updateParam('dataset', e.target.value)}
          >
            <option value="">Select dataset…</option>
            {Object.values(datasets).filter((d) => d.id !== datasetId).map((d) => (
              <option key={d.id} value={d.id}>{d.name}</option>
            ))}
          </select>
        </Field>
        <Field label="Or: a new file on every run">
          <input
            className="field-input-mono"
            value={params.input ?? ''}
            onChange={(e) => updateParam('input', e.target.value.trim())}
            placeholder="input name, e.g. prices"
          />
          <p className="mt-1 text-2xs text-gray-500">
            Save a named step, then select a file under Reference inputs before each run.
            The dataset above is optional and used for preview only when a name is set.
          </p>
        </Field>
        {op === 'join' && (
          <>
            <Field label="Key column">
              <select
                className="field-input text-xs"
                value={params.on ?? ''}
                onChange={(e) => updateParam('on', e.target.value)}
              >
                <option value="">Select column…</option>
                {allCols.filter((c) => datasets[params.dataset ?? '']?.columns.some((r) => r.name === c.name)).map((c) => (
                  <option key={c.name} value={c.name}>{c.name}</option>
                ))}
              </select>
              <p className="mt-1 text-2xs text-gray-500">Columns present in both datasets. Null keys never match.</p>
            </Field>
            <Field label="Rows without a match">
              <select
                className="field-input text-xs"
                value={params.how ?? (newJoin ? '' : 'inner')}
                onChange={(e) => updateParam('how', e.target.value)}
              >
                {newJoin && <option value="">Choose…</option>}
                <option value="inner">Drop them (inner join)</option>
                <option value="left">Keep them with empty values (left join)</option>
              </select>
            </Field>
            <Field label="Keys repeated in the reference">
              <select
                className="field-input text-xs"
                value={params.matches ?? 'one'}
                onChange={(e) => updateParam('matches', e.target.value)}
              >
                <option value="one">Stop the run (each key must be unique)</option>
                <option value="many">Keep every match (adds a row per extra match)</option>
              </select>
            </Field>
          </>
        )}
        {op === 'union' && (
          <p className="text-2xs text-gray-500">Columns are matched by name; a column missing on one side is empty there.</p>
        )}
      </>
    )}

    {op === 'slice_rows' && (
      <>
        <Field label="Start row (0-based)">
          <input
            className="field-input"
            inputMode="numeric"
            value={params.start ?? ''}
            onChange={(e) => updateParam('start', e.target.value)}
            placeholder="0"
          />
        </Field>
        <Field label="Count (rows to keep)">
          <input
            className="field-input"
            inputMode="numeric"
            value={params.count ?? ''}
            onChange={(e) => updateParam('count', e.target.value)}
            placeholder="e.g. 1000"
          />
          <p className="mt-1 text-2xs text-gray-500">Leave blank to keep all rows from start.</p>
        </Field>
      </>
    )}
    </>
  )
}

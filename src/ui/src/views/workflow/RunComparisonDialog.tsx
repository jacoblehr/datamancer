import { useState } from 'react'
import clsx from 'clsx'
import { Dialog } from '../../components/Dialog'
import { compareRuns, nullRate, type ColumnChange } from './compareRuns'
import type { Run } from '../../types'

interface Props {
  older: Run
  newer: Run
  onClose: () => void
}

function pct(value: number | undefined) {
  return value === undefined ? '—' : `${(value * 100).toFixed(value < 0.1 && value > 0 ? 1 : 0)}%`
}

function num(value: number | undefined) {
  return value === undefined ? '—' : value.toLocaleString()
}

function Delta({ before, after }: { before?: number; after?: number }) {
  if (before === undefined || after === undefined || before === after) return <span className="tabular-nums text-gray-200">{num(after ?? before)}</span>
  return (
    <span className="tabular-nums">
      <span className="text-gray-400">{num(before)}</span> → <span className="text-gray-100">{num(after)}</span>
    </span>
  )
}

function ColumnRow({ column, rows }: { column: ColumnChange; rows: [number | undefined, number | undefined] }) {
  const rateBefore = nullRate(column.before, rows[0])
  const rateAfter = nullRate(column.after, rows[1])
  return (
    <tr className={clsx('border-t border-surface-border/60 align-top', column.changed && 'bg-warning/[0.04]')}>
      <td className="py-1 pr-2 font-mono text-gray-200">{column.name}</td>
      <td className="py-1 pr-2">
        {column.status === 'added' && <span className="text-warning">new column</span>}
        {column.status === 'removed' && <span className="text-danger">removed</span>}
        {column.status === 'kept' && column.before?.type !== column.after?.type && (
          <span className="text-warning">{column.before?.type} → {column.after?.type}</span>
        )}
      </td>
      <td className="py-1 pr-2 tabular-nums">
        {rateBefore === rateAfter || rateBefore === undefined || rateAfter === undefined
          ? <span className="text-gray-300">{pct(rateAfter ?? rateBefore)}</span>
          : <span className={Math.abs(rateAfter - rateBefore) >= 0.05 ? 'text-warning' : 'text-gray-300'}>{pct(rateBefore)} → {pct(rateAfter)}</span>}
      </td>
      <td className="py-1 pr-2"><Delta before={column.before?.distinct} after={column.after?.distinct} /></td>
      <td className="py-1 text-gray-300">
        {column.newValues.length > 0 && <span className="text-warning">+ {column.newValues.join(', ')}</span>}
        {column.newValues.length > 0 && column.goneValues.length > 0 && ' · '}
        {column.goneValues.length > 0 && <span className="text-gray-400">− {column.goneValues.join(', ')}</span>}
      </td>
    </tr>
  )
}

/** Side-by-side comparison of two runs: inputs, each step, and the output. */
export function RunComparisonDialog({ older, newer, onClose }: Props) {
  const comparison = compareRuns(older, newer)
  const [onlyChanged, setOnlyChanged] = useState(true)
  const when = (run: Run) => new Date(run.startedAt).toLocaleString()
  return (
    <Dialog
      open
      onClose={onClose}
      title="Compare runs"
      description={`${when(older)} → ${when(newer)}`}
      className="max-h-[85vh] w-full max-w-4xl overflow-y-auto p-5"
    >
      <div className="mt-3 flex flex-wrap items-center gap-4 text-xs">
        <span className="text-gray-300">Output rows <Delta before={comparison.rowsOut[0]} after={comparison.rowsOut[1]} /></span>
        <label className="ml-auto flex items-center gap-1.5 text-gray-300">
          <input type="checkbox" checked={onlyChanged} onChange={(e) => setOnlyChanged(e.target.checked)} /> Only columns that changed
        </label>
      </div>
      {comparison.inputs.map((input) => {
        const columns = onlyChanged ? input.columns.filter((c) => c.changed) : input.columns
        return (
          <section key={input.input} className="mt-4" aria-label={`Input ${input.input}`}>
            <h3 className="text-xs font-semibold uppercase tracking-wider text-gray-400">
              {input.input} · rows <Delta before={input.rows[0]} after={input.rows[1]} />
            </h3>
            {input.columns.length === 0 ? (
              <p className="mt-1 text-xs text-gray-400">No column statistics recorded for one of these runs.</p>
            ) : columns.length === 0 ? (
              <p className="mt-1 text-xs text-success">No column changes.</p>
            ) : (
              <table className="mt-1 w-full text-xs">
                <thead className="text-left text-gray-400">
                  <tr>
                    <th className="py-1 pr-2 font-medium">Column</th>
                    <th className="py-1 pr-2 font-medium">Schema</th>
                    <th className="py-1 pr-2 font-medium">Empty</th>
                    <th className="py-1 pr-2 font-medium">Distinct</th>
                    <th className="py-1 font-medium">Values</th>
                  </tr>
                </thead>
                <tbody>
                  {columns.map((column) => <ColumnRow key={column.name} column={column} rows={input.rows} />)}
                </tbody>
              </table>
            )}
          </section>
        )
      })}
      {comparison.steps.length > 0 && (
        <section className="mt-4" aria-label="Steps">
          <h3 className="text-xs font-semibold uppercase tracking-wider text-gray-400">Steps</h3>
          <table className="mt-1 w-full text-xs">
            <thead className="text-left text-gray-400">
              <tr>
                <th className="py-1 pr-2 font-medium">Step</th>
                <th className="py-1 pr-2 font-medium">Rows out</th>
                <th className="py-1 font-medium">Values emptied</th>
              </tr>
            </thead>
            <tbody>
              {comparison.steps.map((step) => (
                <tr key={step.stepId} className="border-t border-surface-border/60">
                  <td className="py-1 pr-2 text-gray-200">{step.name}</td>
                  <td className="py-1 pr-2"><Delta before={step.rowsOut[0]} after={step.rowsOut[1]} /></td>
                  <td className={clsx('py-1', step.emptied[1] > step.emptied[0] && 'text-warning')}>
                    <Delta before={step.emptied[0]} after={step.emptied[1]} />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      )}
      <div className="mt-5 flex justify-end">
        <button type="button" className="btn-ghost border border-surface-border px-3 py-1 text-xs" onClick={onClose}>Close</button>
      </div>
    </Dialog>
  )
}

import { useEffect, useRef, useState } from 'react'
import { AlertTriangle } from 'lucide-react'
import { transformApi } from '../api/transform'
import { errorDetails } from '../lib/errors'
import { DATE_ORDERS, KIND_WORD, SIDE_NAME, comparableTypes, parseChoice, parseExpression, typeWord, type CompareSide, type ParseKind } from '../lib/compareParse'
import type { Column, Dataset, DiffResult } from '../types'

/** A "read as" choice for one side of a mapped field. */
export type FieldParse = { side: CompareSide; kind: ParseKind; column: string; format?: string; failed?: boolean }

const shown = (value: unknown) => value == null || value === '' ? '(empty)' : String(value)
// An exact number arrives padded to 18 places (10.000000000000000000).
const unpadded = (value: unknown) => typeof value === 'string' && value.includes('.') ? value.replace(/\.?0+$/, '') : value

function ParsePreview({ dataset, parse, onFailed }: { dataset: Dataset; parse: FieldParse; onFailed: (failed: boolean) => void }) {
  const [state, setState] = useState<{ result?: DiffResult; error?: string }>({})
  const [attempt, setAttempt] = useState(0)
  const report = useRef(onFailed)
  report.current = onFailed
  let output = 'Read as'
  while (dataset.columns.some((column) => column.name === output)) output += '_'
  const expression = parseExpression(parse.kind, parse.column, parse.format)
  useEffect(() => {
    let current = true
    setState({})
    // The run evaluates the saved expression, so the sample must use the same one.
    transformApi.preview(dataset.id, { op: 'derived', column: '', outputColumn: output, params: { expression } }, 5)
      .then((result) => { if (current) { setState({ result }); report.current(false) } })
      .catch((err) => { if (current) { setState({ error: errorDetails(err) }); report.current(true) } })
    return () => { current = false }
  }, [dataset.id, expression, output, attempt])

  return <div aria-live="polite" className="text-xs">
    {state.error !== undefined ? <div className="space-y-1">
      <p className="compare-warning">{parse.kind === 'number' ? 'Some values can’t be read as numbers. Fix the file or undo.' : 'Some values can’t be read this way. Check the date order, fix the file, or undo.'}</p>
      <button type="button" className="btn-ghost text-xs" onClick={() => setAttempt(attempt + 1)}>Retry preview</button>
      <button type="button" className="btn-ghost text-xs" onClick={() => void navigator.clipboard?.writeText(state.error ?? '').catch(() => undefined)}>Copy details</button>
    </div> : !state.result ? <p className="text-gray-400">Generating preview…</p>
      : state.result.before.rows.length === 0 ? <p className="text-gray-400">No rows to preview.</p>
        : <table className="w-full table-fixed text-left">
          <caption className="break-words text-left font-semibold">Sample of {parse.column}</caption>
          <thead><tr><th scope="col" className="py-1">In the file</th><th scope="col">Read as</th></tr></thead>
          <tbody>{state.result.before.rows.slice(0, 5).map((row, index) => <tr key={index} className="border-t border-surface-border">
            <td className="break-all py-1">{shown(row[parse.column])}</td><td className="break-all">{shown(parse.kind === 'number' ? unpadded(state.result?.after.rows[index]?.[output]) : state.result?.after.rows[index]?.[output])}</td>
          </tr>)}</tbody>
        </table>}
  </div>
}

/** Under a mapped field whose types cannot be compared: the warning, the one-click parse and its sample. */
export function CompareFieldCheck({ id, legacy, replacement, column, other, parse, onParse }: {
  id: string; legacy: Dataset; replacement: Dataset; column: Column; other: Column
  parse?: FieldParse; onParse: (parse?: FieldParse) => void
}) {
  const [ordering, setOrdering] = useState(false)
  const [order, setOrder] = useState('')
  const browsing = useRef(false)
  const moveFocus = useRef(false)
  const undo = useRef<HTMLButtonElement>(null)
  const start = useRef<HTMLButtonElement>(null)
  useEffect(() => {
    if (!moveFocus.current) return
    moveFocus.current = false;
    (parse ? undo : start).current?.focus()
  }, [parse])

  if (comparableTypes(column, other)) return null
  const choice = parseChoice(column, other)
  const name = choice?.side === 'expected' ? column.name : other.name
  function apply(format?: string) {
    if (!choice) return
    moveFocus.current = true
    setOrdering(false)
    setOrder('')
    onParse({ ...choice, column: name, format })
  }

  if (parse) {
    const order = DATE_ORDERS.find((item) => item.format === parse.format)
    return <div className="col-span-2 min-w-0 space-y-1">
      <div className="flex flex-wrap items-center gap-2 text-xs">
        <p id={id} className="min-w-0 break-words">{SIDE_NAME[parse.side]} “{parse.column}” will be read as {KIND_WORD[parse.kind]}{order ? `, ${order.label}` : ''}.</p>
        <button ref={undo} type="button" className="btn-ghost text-xs" onClick={() => { moveFocus.current = true; onParse(undefined) }}>Undo</button>
      </div>
      <ParsePreview dataset={parse.side === 'expected' ? legacy : replacement} parse={parse} onFailed={(failed) => { if (Boolean(parse.failed) !== failed) onParse({ ...parse, failed }) }} />
    </div>
  }

  return <div className="col-span-2 min-w-0 space-y-1">
    <p id={id} className="compare-warning flex items-start gap-2 rounded bg-warning/10 p-2 text-xs">
      <AlertTriangle size={14} aria-hidden className="mt-0.5 flex-none" />
      <span className="min-w-0 break-words">This comparison will fail. “{column.name}” is {typeWord(column)} in Legacy, but {typeWord(other)} in Replacement.{!choice && ' Choose another column or set this field to Not compared.'}</span>
    </p>
    {choice && <button ref={start} type="button" className="btn-ghost max-w-full whitespace-normal break-all border border-surface-border text-left text-xs" aria-expanded={choice.kind === 'date' ? ordering : undefined}
      onClick={() => choice.kind === 'number' ? apply() : setOrdering(!ordering)}>Read {SIDE_NAME[choice.side]} “{name}” as {KIND_WORD[choice.kind]}</button>}
    {ordering && <fieldset className="text-xs">
      <legend>Date order in this file</legend>
      {DATE_ORDERS.map((item) => <label key={item.format} className="flex items-center gap-2 py-0.5" onPointerDown={() => { browsing.current = false }}>
        {/* Arrow keys only browse, so every order stays reachable; click, Space or Enter applies. */}
        <input type="radio" name={`${id}-order`} checked={order === item.format}
          onKeyDown={(event) => {
            browsing.current = event.key.startsWith('Arrow')
            if (event.key === 'Enter' || (event.key === ' ' && order === item.format)) { event.preventDefault(); apply(item.format) }
          }}
          // A click applies even when the radio is already checked, which fires no change.
          onClick={() => { if (!browsing.current) apply(item.format) }}
          // Only browsing keeps a selection: a click has applied, and the next opening starts empty.
          onChange={() => { if (browsing.current) setOrder(item.format) }} />
        {item.label} ({item.example})
      </label>)}
    </fieldset>}
  </div>
}

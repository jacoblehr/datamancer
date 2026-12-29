import { useState } from 'react'
import { AlertTriangle, CheckCircle2, ChevronDown, ChevronRight } from 'lucide-react'
import type { Run } from '../types'
import { InputChanges } from '../views/workflow/InputChanges'

/** Matched columns and drift since the previous successful run. */
export function RunSummary({ run, defaultOpen = false }: { run: Run; defaultOpen?: boolean }) {
  const [open, setOpen] = useState(defaultOpen)
  if (run.status !== 'succeeded') return null
  const refs = Object.entries(run.referenceInputs ?? {})
  const mappings = [run.binding, ...refs.map(([, ref]) => ref.binding)].flatMap((b) => b?.columnMappings ?? [])
  const matched = mappings.filter((m) => !m.missing).length
  const drift = run.drift ?? []
  const compared = Boolean(run.previousRunId)
  const withoutBaseline = refs.filter(([, ref]) => !ref.compared).map(([name]) => name)
  return (
    <div className="px-3 py-2 text-xs">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
        {mappings.length > 0 && (
          <span className="text-gray-400">Matched {matched}/{mappings.length} columns</span>
        )}
        {!compared && <span className="text-gray-400">{run.replayedFrom ? 'Replay: not compared with earlier runs' : 'No earlier successful run to compare with'}</span>}
        {compared && withoutBaseline.length === 0 && drift.length === 0 && (
          <span className="inline-flex items-center gap-1 text-success">
            <CheckCircle2 size={12} aria-hidden /> No input drift detected since the previous run
          </span>
        )}
        {compared && withoutBaseline.length > 0 && (
          <span className="text-gray-400">No baseline for: {withoutBaseline.join(', ')}</span>
        )}
        {drift.length > 0 && (
          <button
            type="button"
            className="inline-flex items-center gap-1 text-warning hover:underline"
            onClick={() => setOpen((v) => !v)}
            aria-expanded={open}
          >
            <AlertTriangle size={12} aria-hidden />
            {drift.length} change{drift.length === 1 ? '' : 's'} since the previous run
            {drift.some((w) => w.inputId) && ` · ${[...new Set(drift.map((w) => w.inputId ?? 'primary input'))].join(', ')}` }
            {open ? <ChevronDown size={12} aria-hidden /> : <ChevronRight size={12} aria-hidden />}
          </button>
        )}
      </div>
      <InputChanges run={run} />
      {open && drift.length > 0 && (
        <ul className="mt-2 space-y-1">
          {drift.map((w, i) => (
            <li key={i} className="flex gap-2 text-gray-400">
              <span className="w-32 flex-none truncate font-mono text-gray-300" title={[w.inputId, w.column].filter(Boolean).join('.') || 'dataset'}>
                {[w.inputId, w.column].filter(Boolean).join('.') || 'dataset'}
              </span>
              <span>{w.message}</span>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}

import { useState } from 'react'
import { AlertTriangle, CheckCircle2, ChevronDown, ChevronRight } from 'lucide-react'
import type { Run } from '../types'

/** Matched columns and drift since the previous successful run. */
export function RunSummary({ run }: { run: Run }) {
  const [open, setOpen] = useState(false)
  if (run.status !== 'succeeded') return null
  const mappings = run.binding?.columnMappings ?? []
  const matched = mappings.filter((m) => !m.missing).length
  const drift = run.drift ?? []
  const compared = Boolean(run.previousRunId)
  return (
    <div className="border-t border-surface-border px-4 py-2 text-xs">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
        {mappings.length > 0 && (
          <span className="text-gray-400">Matched {matched}/{mappings.length} columns</span>
        )}
        {!compared && <span className="text-gray-500">First run — nothing to compare yet</span>}
        {compared && drift.length === 0 && (
          <span className="inline-flex items-center gap-1 text-success">
            <CheckCircle2 size={12} aria-hidden /> No changes since the previous run
          </span>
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
            {open ? <ChevronDown size={12} aria-hidden /> : <ChevronRight size={12} aria-hidden />}
          </button>
        )}
      </div>
      {open && drift.length > 0 && (
        <ul className="mt-2 space-y-1">
          {drift.map((w, i) => (
            <li key={i} className="flex gap-2 text-gray-400">
              <span className="w-32 flex-none truncate font-mono text-gray-300" title={w.column || 'dataset'}>{w.column || 'dataset'}</span>
              <span>{w.message}</span>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}

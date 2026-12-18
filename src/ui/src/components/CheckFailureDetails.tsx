import { useState } from 'react'
import type { Run } from '../types'
import { workflowApi } from '../api/workflow'
import { FixSuggestions } from './FixSuggestions'
import { plainError } from '../lib/errors'

export function CheckFailureDetails({ run, onOpen }: { run: Run; onOpen: (id: string, title: string) => void }) {
  const [sample, setSample] = useState<{ positions: number[]; datasetId: string } | null>(null)
  const [error, setError] = useState('')
  const failure = run.checkFailure
  if (!failure) return null
  return <div className="mt-2 space-y-1 rounded border border-danger/40 p-2">
    <p className="font-semibold text-danger">Check failed: {failure.stepName || failure.stepId}</p>
    <p className="text-gray-300">{plainError(failure.summary)}</p>
    {failure.check !== 'row_count' && !sample && (
      <button type="button" className="btn-ghost text-xs" onClick={() => {
        void workflowApi.checkSample(run.id).then(setSample).catch((err: unknown) => setError(String(err)))
      }}>Show up to 10 failing row numbers</button>
    )}
    {sample && <p className="text-gray-400">{sample.positions.length ? `Snapshot rows: ${sample.positions.join(', ')}` : 'No individual rows were identified.'} No cell values are shown.</p>}
    {error && <p className="text-danger" role="alert">{error}</p>}
    <button type="button" className="btn-ghost text-xs" onClick={() => onOpen(failure.snapshotId, 'Check input snapshot')}>Open the check’s input</button>
    <FixSuggestions run={run} />
  </div>
}

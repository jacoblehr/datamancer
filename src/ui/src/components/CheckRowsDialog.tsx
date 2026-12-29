import { useEffect, useState } from 'react'
import { workflowApi } from '../api/workflow'
import { ROWS_UNAVAILABLE, useCheckRowsStore } from '../store/checkRowsStore'
import { RowsView, rowCountText } from '../views/AffectedRowsView'
import { Dialog } from './Dialog'
import { focusWhenShown } from './focusStep'
import type { Column, Run } from '../types'

/** The rows a run's failed rule rejected, shown with the profile's rows view. */
export function CheckRowsDialog({ workflowId }: { workflowId: string }) {
  const run = useCheckRowsStore((s) => s.run)
  const close = useCheckRowsStore((s) => s.close)
  useEffect(() => close, [close])
  if (!run?.checkFailure || run.workflowId !== workflowId) return null

  function back(runId: string) {
    close()
    // The button that opened the rows may have remounted, or given way to the unavailable message.
    focusWhenShown(() => document.querySelector<HTMLElement>(`[data-check-rows="${runId}"]`))
  }

  return <Dialog open onClose={() => back(run.id)} restoreFocus={() => false} hideTitle
    title={`Affected rows: ${run.checkFailure.stepName || run.checkFailure.stepId}`}
    className="flex h-[80vh] w-full max-w-5xl flex-col overflow-hidden">
    <CheckRows key={run.id} run={run} onBack={() => back(run.id)} />
  </Dialog>
}

function CheckRows({ run, onBack }: { run: Run; onBack: () => void }) {
  const markUnavailable = useCheckRowsStore((s) => s.markUnavailable)
  const [columns, setColumns] = useState<Column[]>([])
  const failure = run.checkFailure!
  const rule = failure.stepName || failure.stepId
  const input = `Input to ${rule}, run ${new Date(run.startedAt).toLocaleString()}`

  async function load(offset: number, limit: number) {
    try {
      const page = await workflowApi.checkSample(run.id, { offset, limit })
      setColumns(page.columns)
      return { rows: page.rows, rowIndexes: page.positions.map((p) => p - 1), total: page.total }
    } catch (err) {
      markUnavailable(run.id)
      throw err
    }
  }

  return <div className="min-h-0 flex-1">
    <RowsView
      heading={`Affected rows: ${rule}`}
      summary={(total) => `${rowCountText(total)} · ${input}`}
      columns={columns}
      highlight={failure.columns?.length === 1 ? failure.columns[0] : ''}
      sourceKey={run.id}
      load={load}
      unavailableText={ROWS_UNAVAILABLE}
      backLabel="Back to run"
      onBack={onBack}
    />
  </div>
}

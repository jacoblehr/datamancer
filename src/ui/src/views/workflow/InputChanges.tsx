import { useState } from 'react'
import { missingColumns } from '../../lib/missingColumns'
import type { Run } from '../../types'

const SHOWN_MAX = 5

/** Column names after a label: the first five, then the rest on request. */
function ColumnNames({ label, names }: { label: string; names: string[] }) {
  const [all, setAll] = useState(false)
  if (names.length === 0) return null
  const more = names.length - SHOWN_MAX
  return (
    <p className="min-w-0 break-words text-gray-300 [overflow-wrap:anywhere]">
      {label}: {(all ? names : names.slice(0, SHOWN_MAX)).join(', ')}
      {more > 0 && (
        <button type="button" className="ml-1 text-brand hover:underline" aria-expanded={all} onClick={() => setAll(!all)}>
          {all ? 'show fewer' : `and ${more} more`}
        </button>
      )}
    </p>
  )
}

function hasInputChanges(run: Run): boolean {
  const { leftOut, filledEmpty } = missingColumns(run)
  return Boolean(run.binding?.newColumns?.length || leftOut.length || filledEmpty.length || run.droppedColumns?.length)
}

/** How a run's file differed from what the workflow expects, without stopping it. */
export function InputChanges({ run }: { run: Run }) {
  if (!hasInputChanges(run)) return null
  const { leftOut, filledEmpty } = missingColumns(run)
  return (
    <div className="flex min-w-0 flex-col gap-0.5">
      <ColumnNames label="Not in this file (not used)" names={leftOut} />
      <ColumnNames label="Not in this file (filled with empty values)" names={filledEmpty} />
      <ColumnNames label="New in this file" names={run.binding?.newColumns ?? []} />
      <ColumnNames label="The output no longer includes" names={run.droppedColumns ?? []} />
    </div>
  )
}

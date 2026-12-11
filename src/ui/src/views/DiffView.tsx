import type { DiffResult, Row } from '../types'

interface Props {
  diff: DiffResult
  column?: string
}

/**
 * Diff view — before/after rows with per-cell change highlight.
 * Used both as a standalone panel and embedded in TransformView.
 */
export function DiffView({ diff, column }: Props) {
  const beforeRows = diff.before.rows ?? []
  const afterRows = diff.after.rows ?? []

  if (beforeRows.length === 0) {
    return (
      <div className="flex items-center justify-center h-full text-gray-500 text-sm">
        No rows were available for comparison. Try a step with a non-empty input.
      </div>
    )
  }

  const columns = diff.before.columns?.map((c) => c.name) ?? Object.keys(beforeRows[0] ?? {})
  const filteredColumns = column ? [column] : columns

  return (
    <div className="flex flex-col h-full overflow-hidden">
      {/* Summary bar */}
      <div className="flex gap-6 px-4 py-2 border-b border-surface-border text-xs text-gray-400 flex-shrink-0">
        <span>
          Total: <strong className="text-gray-200">{diff.summary.totalRows}</strong>
        </span>
        <span>
          Changed: <strong className="text-warning">{diff.summary.changedRows}</strong>
        </span>
        <span>
          Added: <strong className="text-success">{diff.summary.addedRows}</strong>
        </span>
        <span>
          Removed: <strong className="text-danger">{diff.summary.removedRows}</strong>
        </span>
        {diff.summary.columnDiffs && diff.summary.columnDiffs.length > 0 && (
          <span>
            Columns affected:{' '}
            <strong className="text-info">{diff.summary.columnDiffs.length}</strong>
          </span>
        )}
      </div>

      {/* Column diffs */}
      {diff.summary.columnDiffs && diff.summary.columnDiffs.length > 0 && (
        <div className="flex gap-2 px-4 py-2 border-b border-surface-border text-xs overflow-x-auto flex-shrink-0">
          {diff.summary.columnDiffs.map((cd) => (
            <span key={cd.name} className="badge bg-surface-overlay text-gray-300 whitespace-nowrap">
              {cd.name}:{' '}
              <span className="text-warning">{cd.nullsAfter - cd.nullsBefore > 0 ? `+${cd.nullsAfter - cd.nullsBefore} nulls` : 'changed'}</span>
            </span>
          ))}
        </div>
      )}

      {/* Side-by-side table */}
      <div className="flex flex-1 overflow-hidden">
        <div className="flex-1 overflow-auto">
          <table className="w-full text-xs font-mono border-collapse">
            <thead>
              <tr className="sticky top-0 bg-surface-raised border-b border-surface-border">
                <th className="text-left px-3 py-2 text-gray-400 font-medium w-6">#</th>
                {filteredColumns.map((c) => (
                  <th key={`b-${c}`} className="text-left px-3 py-2 text-gray-400 font-medium">
                    {c} <span className="text-gray-500">(before)</span>
                  </th>
                ))}
                {filteredColumns.map((c) => (
                  <th key={`a-${c}`} className="text-left px-3 py-2 text-gray-400 font-medium">
                    {c} <span className="text-success">(after)</span>
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {beforeRows.map((beforeRow: Row, i: number) => {
                const afterRow: Row = afterRows[i] ?? {}
                const rowChanged = filteredColumns.some(
                  (c) => String(beforeRow[c] ?? '') !== String(afterRow[c] ?? '')
                )
                return (
                  <tr
                    key={i}
                    className={rowChanged ? 'bg-warning/5 border-b border-surface-border/30' : 'border-b border-surface-border/20'}
                  >
                    <td className="px-3 py-1 text-gray-500">{i + 1}</td>
                    {filteredColumns.map((c) => (
                      <td key={`b-${c}`} className="px-3 py-1 text-gray-400">
                        {beforeRow[c] == null ? <span className="text-gray-500 italic">null</span> : String(beforeRow[c])}
                      </td>
                    ))}
                    {filteredColumns.map((c) => {
                      const before = String(beforeRow[c] ?? '')
                      const after = String(afterRow[c] ?? '')
                      const changed = before !== after
                      return (
                        <td
                          key={`a-${c}`}
                          className={`px-3 py-1 ${changed ? 'text-success font-medium' : 'text-gray-400'}`}
                        >
                          {afterRow[c] == null ? <span className="text-gray-500 italic">null</span> : String(afterRow[c])}
                        </td>
                      )
                    })}
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  )
}

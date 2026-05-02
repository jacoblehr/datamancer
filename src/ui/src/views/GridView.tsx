import { useEffect, useState } from 'react'
import {
  useReactTable,
  getCoreRowModel,
  flexRender,
  type ColumnDef,
} from '@tanstack/react-table'
import { useDatasetStore } from '../store/datasetStore'
import { ColumnInspector } from '../components/ColumnInspector'
import type { ColumnProfile } from '../types'

const PAGE_SIZE = 100

interface Props {
  datasetId: string
}

/**
 * Paginated data grid backed by @tanstack/react-table.
 * Click a column header to open the ColumnInspector.
 */
export function GridView({ datasetId }: Props) {
  const { datasets, rows, loadRows, profiles, profileDataset, activeColumnName, setActiveColumn, isLoadingRows } =
    useDatasetStore()
  const [offset, setOffset] = useState(0)

  const dataset = datasets[datasetId]
  const profile = profiles[datasetId]
  const tableRows = rows?.rows ?? []

  useEffect(() => {
    loadRows(datasetId, offset, PAGE_SIZE)
  }, [datasetId, offset, loadRows])

  useEffect(() => {
    setOffset(0)
    setActiveColumn(null)
  }, [datasetId, setActiveColumn])

  useEffect(() => {
    if (datasetId && !profile) profileDataset(datasetId)
  }, [datasetId, profile, profileDataset])

  const columns: ColumnDef<Record<string, unknown>>[] = (dataset?.columns ?? []).map((col) => ({
    id: col.name,
    accessorKey: col.name,
    header: () => (
      <button
        className={`flex items-center gap-1.5 text-left w-full px-2 py-1 hover:text-brand transition-colors ${
          activeColumnName === col.name ? 'text-brand' : 'text-gray-200'
        }`}
        onClick={() => setActiveColumn(activeColumnName === col.name ? null : col.name)}
      >
        <TypeIcon type={col.type} />
        <span className="font-mono text-xs">{col.name}</span>
      </button>
    ),
    cell: ({ getValue }) => {
      const v = getValue()
      return (
        <span className="font-mono text-xs text-gray-300 px-2 py-1 block truncate max-w-xs">
          {v == null ? <span className="text-gray-600 italic">null</span> : String(v)}
        </span>
      )
    },
  }))

  const table = useReactTable({
    data: tableRows,
    columns,
    getCoreRowModel: getCoreRowModel(),
  })

  const total = dataset?.rowCount ?? 0
  const maxOffset = Math.max(0, total - PAGE_SIZE)
  const showingFrom = total === 0 ? 0 : offset + 1
  const showingTo = total === 0 ? 0 : Math.min(offset + tableRows.length, total)
  const activeColProfile: ColumnProfile | null = activeColumnName
    ? profile?.columnProfiles.find((c) => c.name === activeColumnName) ?? null
    : null

  return (
    <div className="flex h-full overflow-hidden">
      <div className="flex flex-col flex-1 overflow-hidden relative">
        {/* Loading overlay */}
        {isLoadingRows && (
          <div className="absolute inset-0 flex items-center justify-center bg-surface/70 backdrop-blur-[1px] z-20 pointer-events-none">
            <span className="inline-flex items-center gap-2 text-xs text-gray-300">
              <span className="h-2 w-2 rounded-full bg-brand animate-pulse" />
              Loading rows…
            </span>
          </div>
        )}

        {/* Empty state */}
        {!isLoadingRows && tableRows.length === 0 && (
          <div className="flex flex-col items-center justify-center h-full text-sm">
            <p className="text-gray-400">No rows to display</p>
            <p className="text-xs text-gray-600 mt-1">
              {dataset ? `${dataset.columns.length} columns were detected.` : 'Dataset metadata is still loading.'}
            </p>
          </div>
        )}

        {/* Table */}
        {tableRows.length > 0 && (
        <div className="flex-1 overflow-auto">
          <table className="border-collapse w-full">
            <thead className="sticky top-0 z-10 bg-surface-raised">
              {table.getHeaderGroups().map((hg) => (
                <tr key={hg.id} className="border-b border-surface-border">
                  {hg.headers.map((header) => (
                    <th
                      key={header.id}
                      className="border-r border-surface-border/40 align-top"
                      style={{ minWidth: 100, maxWidth: 200 }}
                    >
                      {flexRender(header.column.columnDef.header, header.getContext())}
                    </th>
                  ))}
                </tr>
              ))}
            </thead>
            <tbody>
              {table.getRowModel().rows.map((row, i) => (
                <tr
                  key={row.id}
                  className={`border-b border-surface-border/20 hover:bg-surface-overlay/50 ${i % 2 === 0 ? '' : 'bg-surface-raised/30'}`}
                >
                  {row.getVisibleCells().map((cell) => (
                    <td
                      key={cell.id}
                      className="border-r border-surface-border/20 align-top"
                      style={{ minWidth: 100, maxWidth: 200 }}
                    >
                      {flexRender(cell.column.columnDef.cell, cell.getContext())}
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        )}

        {/* Pagination */}
        <div className="flex items-center gap-4 px-4 py-2 border-t border-surface-border text-xs text-gray-400 flex-shrink-0">
          <button
            className="btn-ghost px-2 py-0.5 disabled:opacity-40"
            disabled={offset === 0 || isLoadingRows}
            onClick={() => setOffset(Math.max(0, offset - PAGE_SIZE))}
          >
            ← Prev
          </button>
          <span>
            Rows {showingFrom}–{showingTo} of {total.toLocaleString()}
          </span>
          <button
            className="btn-ghost px-2 py-0.5 disabled:opacity-40"
            disabled={offset >= maxOffset || isLoadingRows}
            onClick={() => setOffset(Math.min(maxOffset, offset + PAGE_SIZE))}
          >
            Next →
          </button>
        </div>
      </div>

      {/* Column inspector */}
      {activeColProfile && (
        <aside className="w-64 flex-shrink-0 border-l border-surface-border bg-surface-raised">
          <ColumnInspector
            profile={activeColProfile}
            onClose={() => setActiveColumn(null)}
          />
        </aside>
      )}
    </div>
  )
}

function TypeIcon({ type }: { type: string }) {
  const icons: Record<string, string> = {
    string: 'T',
    integer: '#',
    float: '~',
    boolean: '⊞',
    date: 'D',
    json: '{}',
    unknown: '?',
  }
  return (
    <span className="text-2xs text-gray-500 w-3 text-center flex-shrink-0">
      {icons[type] ?? '?'}
    </span>
  )
}

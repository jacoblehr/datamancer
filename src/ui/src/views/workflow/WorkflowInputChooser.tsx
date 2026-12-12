import { Database, Upload } from 'lucide-react'
import type { Dataset } from '../../types'

interface Props {
  restored: boolean
  datasets: Dataset[]
  onImport: () => void
  onSelect: (id: string) => void
}

export function WorkflowInputChooser({ restored, datasets, onImport, onSelect }: Props) {
  return (
    <div className="flex h-full flex-col items-center justify-center gap-4 px-6 text-center">
      <div className="flex h-14 w-14 items-center justify-center rounded-xl border border-surface-border bg-surface-raised text-gray-400">
        <Upload size={26} aria-hidden />
      </div>
      <div>
        <p className="text-sm font-semibold text-gray-200">{restored ? 'Choose an input dataset' : 'Restoring inputs…'}</p>
        <p className="mt-1 max-w-sm text-xs text-gray-400">
          Preview steps on the selected data. To reuse the workflow, choose a different input and run it again.
        </p>
      </div>
      <button className="btn-primary text-xs" onClick={onImport}>
        <Upload size={14} aria-hidden /> Import file…
      </button>
      {datasets.length > 0 && (
        <div className="w-full max-w-xs">
          <p className="mb-2 text-xs text-gray-400">or use a project dataset</p>
          <div className="flex max-h-48 flex-col gap-1 overflow-y-auto">
            {datasets.map((d) => (
              <button
                key={d.id}
                className="flex items-center gap-2 rounded border border-surface-border bg-surface px-3 py-2 text-left text-xs transition-colors hover:bg-surface-overlay"
                onClick={() => onSelect(d.id)}
              >
                <Database size={13} className="shrink-0 text-info" aria-hidden />
                <span className="flex-1 truncate text-gray-200">{d.name}</span>
                <span className="whitespace-nowrap tabular-nums text-gray-400">{d.rowCount.toLocaleString()} rows</span>
              </button>
            ))}
          </div>
        </div>
      )}
    </div>
  )
}

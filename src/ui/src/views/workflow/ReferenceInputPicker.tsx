import { Upload } from 'lucide-react'
import type { Dataset } from '../../types'

interface Props {
  references: ReadonlyArray<readonly [string, string]>
  projectDatasets: Dataset[]
  loadedDatasets: Record<string, Dataset>
  disabled: boolean
  onSelect: (inputId: string, datasetId: string) => void
  onImport: (inputId: string) => void
}

export function ReferenceInputPicker({ references, projectDatasets, loadedDatasets, disabled, onSelect, onImport }: Props) {
  if (!references.length) return null
  return (
    <fieldset className="m-2 space-y-2 rounded border border-surface-border p-2 text-xs" disabled={disabled}>
      <legend className="px-1 text-gray-400">Reference inputs</legend>
      {references.map(([inputId, datasetId]) => (
        <div key={inputId} className="space-y-1">
          <label className="block space-y-1">
            <span className="text-gray-300">{inputId}</span>
            <select className="input w-full text-xs" value={datasetId} onChange={(e) => onSelect(inputId, e.target.value)}>
              <option value="">Select dataset…</option>
              {datasetId && !projectDatasets.some((d) => d.id === datasetId) && (
                <option value={datasetId}>{loadedDatasets[datasetId]?.name ?? 'Selected dataset'}</option>
              )}
              {projectDatasets.map((d) => <option key={d.id} value={d.id}>{d.name}</option>)}
            </select>
          </label>
          <button type="button" className="btn-ghost text-xs" aria-label={`Import file for ${inputId}`} onClick={() => onImport(inputId)}>
            <Upload size={12} aria-hidden /> Import file…
          </button>
        </div>
      ))}
    </fieldset>
  )
}

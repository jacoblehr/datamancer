import { Database, FileInput, Upload } from 'lucide-react'
import clsx from 'clsx'
import type { ReactNode, Ref } from 'react'
import type { Dataset } from '../../types'

export function inputControlName(referenceId?: string) {
  return referenceId === undefined ? 'primary' : `reference:${referenceId}`
}

interface Props {
  controlsRef: Ref<HTMLFieldSetElement>
  primaryId: string | null
  references: Record<string, string>
  referenceIds: string[]
  projectDatasets: Dataset[]
  loadedDatasets: Record<string, Dataset>
  disabled: boolean
  /** The data view shows the input itself. */
  selected: boolean
  onShowInput: () => void
  onSelectPrimary: (datasetId: string) => void
  onSelectReference: (inputId: string, datasetId: string) => void
  /** Import a file for the primary input (no id) or a reference input. */
  onImport: (referenceId?: string) => void
  /** What happened to the last file chosen for the primary input. */
  notice?: ReactNode
}

export function DatasetSelect({ value, datasets, loaded, label, name, onChange }: {
  value: string
  datasets: Dataset[]
  loaded: Record<string, Dataset>
  label: string
  name?: string
  onChange: (id: string) => void
}) {
  return (
    <select className="field-input py-1" value={value} name={name} aria-label={label} onChange={(e) => onChange(e.target.value)}>
      <option value="">Select a dataset…</option>
      {value && !datasets.some((d) => d.id === value) && (
        <option value={value}>{loaded[value]?.name ?? 'Selected dataset'}</option>
      )}
      {datasets.map((d) => (
        <option key={d.id} value={d.id}>{d.name} · {d.rowCount.toLocaleString()} rows</option>
      ))}
    </select>
  )
}

/** The workflow's inputs: the primary file the steps run on, and any reference files joined in. */
export function InputsSection({
  controlsRef, primaryId, references, referenceIds, projectDatasets, loadedDatasets, disabled, selected,
  onShowInput, onSelectPrimary, onSelectReference, onImport, notice,
}: Props) {
  const primary = primaryId ? loadedDatasets[primaryId] ?? projectDatasets.find((d) => d.id === primaryId) : undefined
  return (
    <fieldset ref={controlsRef} className="px-3 pt-3" disabled={disabled}>
      <legend className="sr-only">Next run inputs</legend>
      <div
        className={clsx(
          'rounded-lg border px-2.5 py-2 transition-colors',
          selected ? 'border-brand/50 bg-brand/10' : 'border-surface-border bg-surface/40',
        )}
      >
        {/* The selects name the files; the header shows the input's data. */}
        <button type="button" className="group flex w-full items-center gap-1.5 text-left" onClick={onShowInput} disabled={!primaryId}
          title={primary ? `Show ${primary.name} as it arrives, before any step` : undefined}>
          <FileInput size={13} className="flex-none text-info" aria-hidden />
          <span className="section-label">Next run uses</span>
          {primaryId && (
            <span className={clsx('ml-auto text-2xs', selected ? 'text-brand' : 'text-gray-400 group-hover:text-gray-200')}>
              {selected ? 'Showing input' : 'Show input'}
            </span>
          )}
        </button>
        <div className="mt-1.5 flex items-center gap-1">
          <DatasetSelect value={primaryId ?? ''} datasets={projectDatasets} loaded={loadedDatasets} label="Primary input" name={inputControlName()} onChange={onSelectPrimary} />
          <button type="button" className="icon-btn flex-none" title="Run on a new file…" aria-label="Run on a new file…" onClick={() => onImport()}>
            <Upload size={13} aria-hidden />
          </button>
        </div>
        {notice}
        {referenceIds.map((inputId) => (
          <div key={inputId} className="mt-2">
            <span className="field-label flex items-center gap-1 text-gray-400">
              <Database size={11} className="text-info" aria-hidden /> Reference <span className="font-mono text-gray-200">{inputId}</span>
              {!references[inputId] && <span className="text-warning">· required</span>}
            </span>
            <div className="mt-1 flex items-center gap-1">
              <DatasetSelect
                value={references[inputId] ?? ''}
                datasets={projectDatasets}
                loaded={loadedDatasets}
                label={`Reference input ${inputId}`}
              name={inputControlName(inputId)}
                onChange={(id) => onSelectReference(inputId, id)}
              />
              <button type="button" className="icon-btn flex-none" title={`Import a file for ${inputId}`} aria-label={`Import file for ${inputId}`} onClick={() => onImport(inputId)}>
                <Upload size={13} aria-hidden />
              </button>
            </div>
          </div>
        ))}
      </div>
    </fieldset>
  )
}

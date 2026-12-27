import { useEffect, useState } from 'react'
import { workflowApi } from '../../api/workflow'
import { useDatasetStore } from '../../store/datasetStore'
import type { ReplacementDraft, Dataset, Workflow, WorkflowStep } from '../../types'
import { GridView } from '../GridView'
import { DatasetSelect } from './InputsSection'
import { nextReplacementInput, suggestReplacementFields, type ReplacementFields } from './replacementFields'
import { errorMessage } from '../../lib/errors'

type Props = {
  workflow: Workflow
  step: WorkflowStep
  saveDraft?: (referenceId: string, draft: ReplacementDraft) => Promise<Workflow>
  primaryId: string
  input: Dataset
  references: Record<string, string>
  projectDatasets: Dataset[]
  onSave: (workflow: Workflow, inputName: string, referenceId: string) => void
  onCancel: () => void
}

function Field({ label, value, names, onChange }: {
  label: string; value: string; names: string[]; onChange: (name: string) => void
}) {
  return <label className="block space-y-1 text-xs">
    <span>{label}</span>
    <select className="field-input" value={value} onChange={(e) => onChange(e.target.value)}>
      <option value="">Choose a text column…</option>
      {value && !names.includes(value) && <option value={value}>{value} (not in the current selection)</option>}
      {names.map((name) => <option key={name} value={name}>{name}</option>)}
    </select>
  </label>
}

export function ReplaceFromInputEditor({ workflow, step, saveDraft, primaryId, input, references, projectDatasets, onSave, onCancel }: Props) {
  const { datasets, loadDataset, rememberDataset } = useDatasetStore()
  const saved = step.config.op === 'replace_from_input' ? step.config as ReplacementDraft['config'] : undefined
  const contracts = workflow.inputContracts ?? []
  const name = saved?.params?.input ?? nextReplacementInput([...contracts.map((c) => c.id), ...Object.keys(references)])
  const [referenceId, setReferenceId] = useState(() => references[name] ?? workflow.selectedInputs?.[name] ?? '')
  const [overrides, setOverrides] = useState<Partial<ReplacementFields>>(() => saved ? {
    key: saved.params?.key, target: saved.column, value: saved.params?.value,
  } : {})
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [preview, setPreview] = useState<{ key: string; id: string; changed: number } | null>(null)
  const reference = datasets[referenceId] ?? projectDatasets.find((d) => d.id === referenceId)
  useEffect(() => {
    if (referenceId && !reference) void loadDataset(referenceId).catch(() => { /* unavailable selection */ })
  }, [referenceId, reference, loadDataset])
  const contract = contracts.find((c) => c.id === name)
  const mainColumns = input.columns.filter((c) => c.type === 'string').map((c) => c.name)
  const refColumns = [...new Set([
    ...(reference?.columns ?? []).filter((c) => c.type === 'string').map((c) => c.name),
    ...(contract?.schema ?? []).filter((c) => c.type === 'string').map((c) => c.name),
  ])]
  const fields = { ...suggestReplacementFields(mainColumns, refColumns), ...overrides }
  const suggestedTargets = fields.key && refColumns.includes(fields.key)
    ? mainColumns.filter((c) => c !== fields.key && refColumns.includes(c)) : []
  const draft: ReplacementDraft = {
    ...(saveDraft ? { insertAt: step.position } : { stepId: step.id }),
    config: { op: 'replace_from_input', column: fields.target, params: { input: name, key: fields.key, value: fields.value } },
  }
  const boundReferences = { ...references, [name]: referenceId }
  const previewKey = JSON.stringify([workflow.version, primaryId, boundReferences, draft])
  const current = preview?.key === previewKey ? preview : null
  const ready = !!reference && mainColumns.includes(fields.key) && refColumns.includes(fields.key)
    && mainColumns.includes(fields.target) && fields.target !== fields.key && refColumns.includes(fields.value)

  function update(field: keyof ReplacementFields, value: string) {
    setOverrides({ ...overrides, [field]: value })
    setPreview(null)
    setError(null)
  }

  async function previewStep() {
    setBusy(true)
    setError(null)
    setPreview(null)
    try {
      const result = await workflowApi.previewReplacement(workflow.id, primaryId, boundReferences, draft)
      if (result.replacementRowsChanged == null) throw new Error('The replacement preview did not return a change count.')
      rememberDataset(result.dataset)
      setPreview({ key: previewKey, id: result.dataset.id, changed: result.replacementRowsChanged })
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setBusy(false)
    }
  }

  async function saveStep() {
    if (!current || busy) return
    setBusy(true)
    setError(null)
    try {
      const updated = await (saveDraft ? saveDraft(referenceId, draft) : workflowApi.saveReplacement(workflow.id, referenceId, draft))
      onSave(updated, name, referenceId)
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setBusy(false)
    }
  }

  return <div className="flex h-full min-h-0 flex-col">
    <fieldset disabled={busy} className="space-y-3 border-b border-surface-border px-4 py-3">
      <legend className="sr-only">Replace from input</legend>
      <h2 className="text-sm font-semibold">Replace from input</h2>
      <p className="text-xs text-gray-400">Choose a dataset with a shared text key and replacement values. Review the suggested fields and preview the change before saving a reusable step. No source data is edited.</p>
      <div className="grid gap-2 sm:grid-cols-2">
        <div className="space-y-1 text-xs">
          <span>Reference dataset ({name})</span>
          <DatasetSelect value={referenceId} datasets={projectDatasets} loaded={datasets} label={`Reference dataset (${name})`} onChange={(id) => {
            setReferenceId(id); setOverrides({}); setPreview(null); setError(null)
          }} />
        </div>
        <Field label="Shared key" value={fields.key} names={mainColumns.filter((c) => refColumns.includes(c))} onChange={(v) => update('key', v)} />
        <Field label="Target field" value={fields.target} names={mainColumns.filter((c) => c !== fields.key)} onChange={(v) => update('target', v)} />
        <Field label="Replacement field" value={fields.value} names={refColumns} onChange={(v) => update('value', v)} />
      </div>
      {suggestedTargets.length > 1 && <div className="flex flex-wrap items-center gap-2 text-xs">
        <span className="text-gray-400">Suggested fields (add one at a time):</span>
        {suggestedTargets.map((target) => <button key={target} type="button" className="btn-ghost text-xs"
          aria-pressed={fields.target === target && fields.value === target} onClick={() => {
            setOverrides({ ...overrides, target, value: target }); setPreview(null); setError(null)
          }}>{target}</button>)}
      </div>}
      <div className="flex flex-wrap items-center gap-2">
        <button type="button" className="btn-secondary text-xs" disabled={!ready} onClick={() => void previewStep()}>Preview replacement</button>
        <button type="button" className="btn-primary text-xs" disabled={!current} onClick={() => void saveStep()}>{saveDraft ? 'Confirm step' : 'Save step'}</button>
        <button type="button" className="btn-ghost text-xs" onClick={onCancel}>Cancel</button>
        {busy && <span className="text-xs text-gray-400" role="status">Working…</span>}
      </div>
      {error && <p className="text-xs text-danger" role="alert">{error}</p>}
      {current && <p className="text-xs text-gray-300" role="status">{current.changed.toLocaleString()} {current.changed === 1 ? 'row would' : 'rows would'} change across the full snapshot.</p>}
    </fieldset>
    {current && <div className="min-h-0 flex-1"><GridView datasetId={current.id} compact /></div>}
  </div>
}

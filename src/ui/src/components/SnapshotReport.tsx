import { useEffect, useState } from 'react'
import { save as saveDialog } from '@tauri-apps/plugin-dialog'
import { api } from '../api'
import { errorMessage } from '../lib/errors'

interface Template {
  id?: string
  title: string
  counts: boolean
  missing: boolean
  sampleRows: number
}

const blank: Template = { title: 'Data report', counts: true, missing: true, sampleRows: 0 }

type Selection = { datasetId: string } | { runId: string }

/** Inline HTML and standalone exports are rendered by the same server path. */
export function SnapshotReport({ source }: { source: Selection }) {
  const [saved, setSaved] = useState<Template[]>([])
  const [draft, setDraft] = useState<Template>(blank)
  const [preview, setPreview] = useState<{ template: Template; html: string } | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  useEffect(() => {
    let active = true
    api<Template[]>('GET', '/report-templates').then((list) => { if (active) setSaved(list) })
      .catch((err: unknown) => { if (active) setError(String(err)) })
    return () => { active = false }
  }, [])

  function update(template: Template) {
    setDraft(template)
    setPreview(null)
  }

  async function action(kind: 'save' | 'render' | 'export') {
    setBusy(true)
    setError('')
    try {
      if (kind === 'save') {
        const item = await api<Template>('PUT', '/report-templates', draft)
        setSaved((list) => [...list.filter(({ id }) => id !== item.id), item])
        update(item)
      } else if (kind === 'render') {
        setPreview(null)
        const { html } = await api<{ html: string }>('POST', '/reports/snapshot', { ...source, template: draft })
        setPreview({ template: draft, html })
      } else if (preview) {
        const outputPath = await saveDialog({ defaultPath: 'data-report.html', filters: [{ name: 'HTML', extensions: ['html'] }] })
        if (outputPath) await api('POST', '/reports/snapshot', { ...source, template: preview.template, outputPath })
      }
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <section className="h-full space-y-3 overflow-auto p-3 text-xs" aria-label="Report template">
      <p className="break-all text-gray-400">Source: {'datasetId' in source ? `snapshot ${source.datasetId}` : `completed run ${source.runId}`}</p>
      <div className="flex flex-wrap items-center gap-2">
        <label>Template <select className="field-input w-auto" value={draft.id ?? ''} disabled={busy}
          onChange={(event) => update(saved.find((item) => item.id === event.target.value) ?? blank)}>
          <option value="">New template</option>
          {saved.map((item) => <option value={item.id} key={item.id}>{item.title}</option>)}
        </select></label>
        <label>Title <input className="field-input w-auto" value={draft.title} maxLength={120} disabled={busy}
          onChange={(event) => update({ ...draft, title: event.target.value })} /></label>
      </div>
      <div className="flex flex-wrap items-center gap-3">
        <label><input type="checkbox" checked={draft.counts} disabled={busy} onChange={(event) => update({ ...draft, counts: event.target.checked })} /> Row and column counts</label>
        <label><input type="checkbox" checked={draft.missing} disabled={busy} onChange={(event) => update({ ...draft, missing: event.target.checked })} /> Missing values chart</label>
        <label>Sample rows <input className="field-input w-16" type="number" min={0} max={20} value={draft.sampleRows} disabled={busy}
          onChange={(event) => update({ ...draft, sampleRows: Number(event.target.value) })} /></label>
      </div>
      {draft.sampleRows > 0 && <p className="text-warning">Sample rows include source values in the exported HTML.</p>}
      <div className="flex flex-wrap gap-2">
        <button type="button" className="btn-ghost" disabled={busy} onClick={() => void action('save')}>Save template</button>
        <button type="button" className="btn-primary" disabled={busy} onClick={() => void action('render')}>Render report</button>
        <button type="button" className="btn-ghost" disabled={busy || !preview} onClick={() => void action('export')}>Export HTML</button>
      </div>
      {error && <p role="alert" className="text-danger">{error}</p>}
      {preview && <iframe title="Snapshot report" className="h-[32rem] w-full bg-white" sandbox="" srcDoc={preview.html} />}
    </section>
  )
}

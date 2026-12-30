import { useEffect, useState } from 'react'
import { api } from '../api'
import type { DatasetSource, ImportOptions } from '../types'
import { Dialog } from './Dialog'
import { errorDetails, errorMessage } from '../lib/errors'
import { ImportFailure } from './ImportFailure'
import { CellText } from './VisibleWhitespace'

export function supportsImportPreview(path: string) {
  return /\.(csv|tsv|xlsx)$/i.test(path)
}

interface Preview {
  columns: string[] | null
  rows: (string | null)[][]
  sheets?: string[]
}

export function FileImportOptions({ path, initial, onClose, onImport, failureText }: {
  path: string
  initial?: ImportOptions
  onClose: () => void
  onImport: (source: DatasetSource) => Promise<void>
  /** Said instead of the raw error when the import fails, with the error to copy. */
  failureText?: string
}) {
  const spreadsheet = /\.xlsx$/i.test(path)
  const [settings, setSettings] = useState<ImportOptions>(() => spreadsheet ? { sheet: initial?.sheet ?? '' } : {
    delimiter: initial?.delimiter ?? (/\.tsv$/i.test(path) ? '\t' : ','),
    encoding: initial?.encoding ?? 'utf-8', headerRow: initial?.headerRow ?? 1,
  })
  const [preview, setPreview] = useState<Preview | null>(null)
  const [sheets, setSheets] = useState<string[]>([])
  const [error, setError] = useState('')
  const [failed, setFailed] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    let active = true
    setPreview(null)
    setError('')
    const timer = setTimeout(() => {
      api<Preview>('POST', '/import/preview', { type: 'file', filePath: path, import: settings }).then((result) => {
        if (!active) return
        setPreview(result)
        if (result.sheets) setSheets(result.sheets)
      }).catch((err: unknown) => { if (active) setError(String(err)) })
    }, 150)
    return () => { active = false; clearTimeout(timer) }
  }, [path, settings])

  function change(patch: ImportOptions) {
    setPreview(null)
    setFailed('')
    setSettings({ ...settings, ...patch })
  }

  async function confirm() {
    setBusy(true)
    try {
      await onImport({ type: 'file', filePath: path, import: settings })
      onClose()
    } catch (err) {
      if (failureText) setFailed(errorDetails(err))
      else setError(errorMessage(err))
      setBusy(false)
    }
  }

  return (
    <Dialog open onClose={() => { if (!busy) onClose() }} title="Preview import" description={path.split(/[\\/]/).pop()}
      className="w-full max-w-2xl p-4">
      <div className="my-3 flex flex-wrap gap-2 text-xs">
        {spreadsheet ? <label>Worksheet <select className="field-input w-auto" value={settings.sheet} disabled={busy} onChange={(event) => change({ sheet: event.target.value })}>
          <option value="">First worksheet</option>
          {sheets.map((sheet) => <option key={sheet} value={sheet}>{sheet}</option>)}
        </select></label> : <>
          <label>Delimiter <select className="field-input w-auto" value={settings.delimiter} disabled={busy} onChange={(event) => change({ delimiter: event.target.value })}>
            <option value=",">Comma</option><option value=";">Semicolon</option><option value={'\t'}>Tab</option><option value="|">Pipe</option>
          </select></label>
          <label>Encoding <select className="field-input w-auto" value={settings.encoding} disabled={busy} onChange={(event) => change({ encoding: event.target.value })}>
            <option value="utf-8">UTF-8</option><option value="windows-1252">Windows-1252</option><option value="utf-16le">UTF-16</option>
          </select></label>
          <label>Header row (0 = none) <input className="field-input w-20" type="number" min={0} max={100} value={settings.headerRow} disabled={busy}
            onChange={(event) => change({ headerRow: Number(event.target.value) })} /></label>
        </>}
      </div>
      {error && <p role="alert" className="text-xs text-danger">{error}</p>}
      {failed && failureText && <ImportFailure message={failureText} details={failed} />}
      {!preview && !error && <p role="status" className="text-xs text-gray-400">Reading preview…</p>}
      {preview && (
        <div className="max-h-64 overflow-auto text-xs">
          <table className="w-full text-left"><thead><tr>{preview.columns?.map((name) => <th key={name} className="bg-surface px-2 py-1">{name}</th>)}</tr></thead>
            <tbody>{preview.rows.map((row, index) => <tr key={index}>{row.map((cell, i) => <td key={i} className="whitespace-pre border-t border-surface-border px-2 py-1"><CellText value={cell} /></td>)}</tr>)}</tbody>
          </table>
        </div>
      )}
      <div className="mt-3 flex justify-end gap-2">
        <button type="button" className="btn-ghost" disabled={busy} onClick={onClose}>Cancel</button>
        <button type="button" className="btn-primary" disabled={!preview || busy} onClick={() => void confirm()}>Import snapshot</button>
      </div>
    </Dialog>
  )
}

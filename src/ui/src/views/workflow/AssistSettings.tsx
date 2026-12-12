import { useEffect, useState } from 'react'
import { assistApi, type AssistSettings as Settings, type AssistView } from '../../api/assist'
import { Dialog } from '../../components/Dialog'
import { errorMessage } from '../../lib/errors'
import { choiceOf, choices, isLoopback, settingsFor, type Choice } from './assistChoice'

/**
 * Chooses the optional AI assistant. It is off until set up. API keys go to the
 * operating system's keychain and are never shown again; the settings file
 * holds no key.
 */
export function AssistSettings({ onClose, onSaved }: { onClose: () => void; onSaved: (view: AssistView) => void }) {
  const [view, setView] = useState<AssistView | null>(null)
  const [settings, setSettings] = useState<Settings>({ kind: '' })
  const [key, setKey] = useState('')
  const [message, setMessage] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    let live = true
    assistApi.settings().then((next) => {
      if (!live) return
      setView(next)
      setSettings(next.settings)
    }).catch((err) => { if (live) setError(errorMessage(err)) })
    return () => { live = false }
  }, [])

  const choice = choiceOf(settings)
  const api = choice === 'openai' || choice === 'anthropic'
  const loopback = choice === 'openai' && (settings.baseUrl ? isLoopback(settings.baseUrl) : false)

  async function run(work: () => Promise<void>) {
    setBusy(true)
    setError('')
    setMessage('')
    try {
      await work()
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setBusy(false)
    }
  }
  const save = () => run(async () => {
    let next = await assistApi.saveSettings(settings)
    if (key) {
      next = await assistApi.saveKey(key)
      setKey('')
    }
    setView(next)
    onSaved(next)
    setMessage('Saved.')
  })
  const test = () => run(async () => {
    const result = await assistApi.test()
    setMessage(`Connected to ${result.provider}.${result.local ? '' : ' This provider is not on this computer.'}`)
  })
  const removeKey = () => run(async () => {
    const next = await assistApi.removeKey()
    setView(next)
    onSaved(next)
    setMessage('Stored key removed.')
  })

  const hint = choices.find((c) => c.value === choice)?.hint
  return <Dialog open onClose={() => { if (!busy) onClose() }} title="AI assistant" className="w-full max-w-lg p-4"
    description="Optional. Used only when you ask it to refine a draft, and only after you review what will be sent.">
    <div className="mt-3 space-y-2 text-xs">
      <label className="block">Provider
        <select className="field-input" value={choice} disabled={busy} onChange={(event) => { setSettings(settingsFor(event.target.value as Choice, settings)); setMessage('') }}>
          {choices.map(({ value, label }) => <option key={value} value={value}>{label}</option>)}
        </select>
      </label>
      {hint && <p className="text-gray-400">{hint}</p>}
      {(choice === 'claude' || choice === 'codex') && view && !view.installed[choice] &&
        <p role="alert" className="text-danger">The {choice} command was not found. Install it and sign in, then reopen this dialog.</p>}
      {choice !== 'off' && <label className="block">Model{(choice === 'claude' || choice === 'codex') ? ' (optional)' : ''}
        <input className="field-input" value={settings.model ?? ''} disabled={busy} onChange={(event) => setSettings({ ...settings, model: event.target.value })} />
      </label>}
      {choice === 'openai' && <label className="block">Server address (leave empty for OpenAI)
        <input className="field-input" placeholder="http://localhost:11434/v1" value={settings.baseUrl ?? ''} disabled={busy}
          onChange={(event) => setSettings({ ...settings, baseUrl: event.target.value || undefined })} />
      </label>}
      {api && <>
        <label className="block">API key{view?.keyStored ? ' (a key is stored)' : loopback ? ' (not needed for a local server)' : ''}
          <input className="field-input" type="password" autoComplete="off" value={key} placeholder={view?.keyStored ? 'Enter a new key to replace it' : ''} disabled={busy} onChange={(event) => setKey(event.target.value)} />
        </label>
        <label className="block">Or read the key from an environment variable
          <input className="field-input" placeholder="OPENAI_API_KEY" value={settings.keyEnv ?? ''} disabled={busy}
            onChange={(event) => setSettings({ ...settings, keyEnv: event.target.value || undefined })} />
        </label>
        {view?.keyStored && <button type="button" className="btn-ghost" disabled={busy} onClick={() => void removeKey()}>Remove stored key</button>}
      </>}
      {choice === 'openai' && <label className="flex items-center gap-2">
        <input type="checkbox" checked={!!settings.localOnly} disabled={busy || !loopback} onChange={(event) => setSettings({ ...settings, localOnly: event.target.checked })} />
        Local only: refuse any provider that is not on this computer
      </label>}
      {error && <p role="alert" className="text-danger">{error}</p>}
      {message && <p role="status" className="text-gray-400">{message}</p>}
      <div className="flex gap-2">
        <button type="button" className="btn-primary" disabled={busy} onClick={() => void save()}>Save</button>
        <button type="button" className="btn-ghost" disabled={busy || choice === 'off' || !view?.configured} onClick={() => void test()}>Test connection</button>
        <button type="button" className="btn-ghost" disabled={busy} onClick={onClose}>Close</button>
      </div>
      <p className="text-gray-400">Test connection sends one fixed message and no dataset data. Save before testing.</p>
    </div>
  </Dialog>
}

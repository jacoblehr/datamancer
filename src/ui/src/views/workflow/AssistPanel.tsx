import { useEffect, useRef, useState } from 'react'
import { assistApi, type AssistPrompt, type AssistResult, type AssistView } from '../../api/assist'
import { errorMessage } from '../../lib/errors'
import { AssistSettings } from './AssistSettings'

const POLL_MS = 1000

/**
 * Optional model refinement of a draft. Nothing is sent until the user has read
 * exactly what will be sent; the server refuses a prompt that differs from the
 * one shown. A refinement that does not validate is reported, never offered.
 */
export function AssistPanel({ datasetId, onRefined }: { datasetId: string; onRefined: (result: AssistResult) => void }) {
  const [view, setView] = useState<AssistView | null>(null)
  const [settingsOpen, setSettingsOpen] = useState(false)
  const [goal, setGoal] = useState('')
  const [prompt, setPrompt] = useState<AssistPrompt | null>(null)
  const [jobId, setJobId] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const jobRef = useRef('')
  const alive = useRef(true)

  useEffect(() => {
    alive.current = true
    assistApi.settings().then((next) => { if (alive.current) setView(next) }).catch(() => undefined)
    return () => {
      alive.current = false
      // Closing the dialog abandons a running refinement.
      if (jobRef.current) void assistApi.cancel(jobRef.current).catch(() => undefined)
    }
  }, [])

  async function review() {
    setBusy(true)
    setError('')
    try {
      setPrompt(await assistApi.prompt(datasetId, goal))
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setBusy(false)
    }
  }

  async function send() {
    if (!prompt) return
    setBusy(true)
    setError('')
    try {
      const { jobId: id } = await assistApi.start(datasetId, goal, prompt.hash)
      jobRef.current = id
      setJobId(id)
      setPrompt(null)
      for (;;) {
        await new Promise((resolve) => setTimeout(resolve, POLL_MS))
        if (!alive.current) return
        const job = await assistApi.job(id)
        if (job.state === 'running') continue
        jobRef.current = ''
        setJobId('')
        if (job.state === 'done' && job.result) {
          if (job.result.validation.valid) onRefined(job.result)
          else setError(`The assistant's recipe did not validate${job.result.retried ? ' after one retry' : ''}, so it was not used: ${job.result.validation.errors[0]?.message ?? 'unknown problem'}`)
        } else if (job.state === 'failed') {
          setError(job.error ?? 'The assistant failed.')
        }
        return
      }
    } catch (err) {
      jobRef.current = ''
      setJobId('')
      setError(errorMessage(err))
    } finally {
      if (alive.current) setBusy(false)
    }
  }

  async function cancel() {
    const id = jobRef.current
    jobRef.current = ''
    setJobId('')
    if (id) await assistApi.cancel(id).catch(() => undefined)
  }

  return <div className="space-y-2 border-t border-gray-700 pt-2">
    <div className="flex items-center gap-2">
      <p className="font-medium">Refine with AI <span className="font-normal text-gray-400">(optional)</span></p>
      <button type="button" className="btn-ghost text-xs" disabled={!!jobId} onClick={() => setSettingsOpen(true)}>{view?.configured ? 'AI settings' : 'Set up…'}</button>
    </div>
    {view?.configured && !prompt && !jobId && <div className="space-y-1">
      <label className="block">What is this data for? (optional)
        <input className="field-input" value={goal} disabled={busy} placeholder="Ready to import into the CRM" onChange={(event) => setGoal(event.target.value)} />
      </label>
      <button type="button" className="btn-ghost" disabled={busy} onClick={() => void review()}>Review what will be sent</button>
    </div>}
    {prompt && <div className="space-y-1" aria-label="What will be sent">
      <p>
        Sending <strong>{prompt.bytes.toLocaleString()} bytes</strong> to <strong>{prompt.provider}</strong>.{' '}
        {prompt.local ? 'This server is on this computer.' : 'This provider is not on this computer.'}
      </p>
      <p className="text-gray-400">The file's columns, types, rates and detected problems, the step catalog and the starting draft. No cell values.</p>
      <details>
        <summary className="cursor-pointer">Show the exact text</summary>
        <pre className="max-h-48 overflow-auto whitespace-pre-wrap rounded bg-black/30 p-2 text-[11px]">{prompt.request.system}{'\n\n'}{prompt.request.prompt}</pre>
      </details>
      <div className="flex gap-2">
        <button type="button" className="btn-primary" disabled={busy} onClick={() => void send()}>Send and refine</button>
        <button type="button" className="btn-ghost" disabled={busy} onClick={() => setPrompt(null)}>Cancel</button>
      </div>
    </div>}
    {jobId && <div className="flex items-center gap-2" role="status">
      <span>Refining… this can take a minute.</span>
      <button type="button" className="btn-ghost" onClick={() => void cancel()}>Cancel</button>
    </div>}
    {error && <p role="alert" className="text-danger">{error}</p>}
    {settingsOpen && <AssistSettings onClose={() => setSettingsOpen(false)} onSaved={(next) => { setView(next); setPrompt(null) }} />}
  </div>
}

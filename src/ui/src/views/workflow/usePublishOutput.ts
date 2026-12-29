import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { save as saveDialog } from '@tauri-apps/plugin-dialog'
import { toApiError } from '../../api'
import { workflowApi } from '../../api/workflow'
import { fileName, keptFailure } from './publishText'
import type { PublishState } from '../../types'

const EXTENSIONS = /\.(csv|xlsx|parquet)$/i

interface PublishFailure {
  message: string
  detail: string
}

export interface PublishController {
  /** Null until the backend has judged the latest run, or when it cannot be asked. */
  state: PublishState | null
  unreachable: boolean
  publishing: boolean
  failure: PublishFailure | null
  publish: () => Promise<void>
}

/**
 * The publish state of a workflow's latest run, and the one write it allows.
 * The backend is the judge; `changeKey` says when to ask it again.
 */
export function usePublishOutput({ workflowId, workflowName, inputs, changeKey, live, onPublished }: {
  workflowId: string
  workflowName: string
  /** The inputs the next run would use; null until they are restored. */
  inputs: Record<string, string> | null
  changeKey: string
  /** What the run tracker knows ahead of the backend's last answer. */
  live: 'running' | 'unknown' | null
  onPublished: (message: string) => void
}): PublishController {
  const [loaded, setLoaded] = useState<{ workflowId: string; state: PublishState } | null>(null)
  const [unreachable, setUnreachable] = useState(false)
  const [publishing, setPublishing] = useState(false)
  const [failure, setFailure] = useState<(PublishFailure & { workflowId: string; stateKey: string | null }) | null>(null)
  const busy = useRef(false)
  const request = useRef(0)
  const inputsRef = useRef(inputs)
  inputsRef.current = inputs
  const inputsKey = inputs && JSON.stringify(Object.entries(inputs).sort())

  const refresh = useCallback(async () => {
    const current = inputsRef.current
    if (!current) return
    const id = ++request.current
    try {
      const state = await workflowApi.publishState(workflowId, current)
      if (id !== request.current) return
      setLoaded({ workflowId, state })
      setUnreachable(false)
    } catch {
      if (id === request.current) setUnreachable(true)
    }
  }, [workflowId])

  useEffect(() => {
    void refresh()
    // An input file can change while the app is in the background.
    const onFocus = () => void refresh()
    window.addEventListener('focus', onFocus)
    return () => window.removeEventListener('focus', onFocus)
  }, [refresh, changeKey, inputsKey])

  const judged = loaded?.workflowId === workflowId ? loaded.state : null
  const state = useMemo<PublishState | null>(
    () => live && judged ? { state: live, lastPublished: judged.lastPublished } : judged, [live, judged])
  const stateKey = JSON.stringify([state?.state, state?.reason, state?.runId, state?.lastPublished?.time])

  // A failure belongs to the state it was first shown under. It goes for good
  // when that changes, so returning to the same state does not bring it back.
  useEffect(() => {
    setFailure((current) => keptFailure(current, stateKey))
  }, [stateKey, failure])

  const publish = useCallback(async () => {
    const ready = state?.state === 'ready' || state?.state === 'published'
    if (busy.current || unreachable || !ready || !state.runId || !inputsRef.current) return
    busy.current = true
    const trigger = document.activeElement as HTMLElement | null
    let path = ''
    try {
      const chosen = await saveDialog({
        defaultPath: state.lastPublished?.path ?? `${workflowName}.csv`,
        filters: [
          { name: 'CSV', extensions: ['csv'] },
          { name: 'Excel', extensions: ['xlsx'] },
          { name: 'Parquet', extensions: ['parquet'] },
        ],
      })
      if (!chosen) return
      // The dialog confirmed replacing only the exact name it returned.
      const exact = EXTENSIONS.test(chosen)
      path = exact ? chosen : `${chosen}.csv`
      setFailure(null)
      setPublishing(true)
      const { failure: refused, ...next } = await workflowApi.publish(workflowId, { runId: state.runId, outputPath: path, replace: exact, inputs: inputsRef.current })
      request.current += 1
      setLoaded({ workflowId, state: next })
      if (refused) setFailure({ ...refused, workflowId, stateKey: null })
      else onPublished(`Published to ${fileName(path)}`)
    } catch (reason) {
      const error = toApiError(reason)
      const message = error.status === 0 && path
        ? `Couldn’t confirm that the file was published. Check ${fileName(path)} before trying again.`
        : error.message
      // Read the state first: the message belongs to what the refusal leads to.
      await refresh()
      setFailure({ workflowId, message, detail: error.message, stateKey: null })
    } finally {
      busy.current = false
      setPublishing(false)
      // The native dialog can leave focus on the page body.
      if (document.activeElement === document.body) trigger?.focus()
    }
  }, [state, unreachable, workflowId, workflowName, onPublished, refresh])

  return { state, unreachable, publishing, failure: failure?.workflowId === workflowId ? failure : null, publish }
}

import { useEffect, useEffectEvent, useRef, useState } from 'react'
import { transformApi } from '../../api/transform'
import { createRequestTracker } from '../../components/requestTracking'
import { errorMessage } from '../../lib/errors'
import type { DiffResult, TransformSpec } from '../../types'

type PreviewState = { key: string } & (
  | { status: 'loading' }
  | { status: 'ready'; result: DiffResult }
  | { status: 'error'; message: string }
)

export function useTransformPreview(spec: TransformSpec, datasetId: string, canPreview: boolean, stepId: string) {
  const key = canPreview ? JSON.stringify([stepId, datasetId, spec]) : null
  const [state, setState] = useState<PreviewState | null>(null)
  const trackerRef = useRef(createRequestTracker())
  const timerRef = useRef<ReturnType<typeof setTimeout>>(undefined)

  async function handlePreview() {
    if (key === null) return
    // An explicit preview replaces the scheduled preview for this draft.
    clearTimeout(timerRef.current)
    const tracker = trackerRef.current
    const token = tracker.begin()
    setState({ key, status: 'loading' })
    try {
      const result = await transformApi.preview(datasetId, spec, 50)
      if (tracker.isCurrent(token)) setState({ key, status: 'ready', result })
    } catch (err) {
      if (tracker.isCurrent(token)) setState({ key, status: 'error', message: errorMessage(err) })
    }
  }

  const autoPreview = useEffectEvent(handlePreview)
  useEffect(() => {
    setState(null)
    if (key === null) return
    const tracker = trackerRef.current
    const timer = setTimeout(() => { void autoPreview() }, 700)
    timerRef.current = timer
    return () => {
      clearTimeout(timer)
      tracker.invalidate()
    }
  }, [key])

  // Never render (or use to gate Save) a result from another draft or input,
  // even in the render before the previous request's effect is cleaned up.
  const current = state?.key === key ? state : null
  return {
    preview: current?.status === 'ready' ? current.result : null,
    previewLoading: current?.status === 'loading',
    previewError: current?.status === 'error' ? current.message : null,
    handlePreview,
  }
}

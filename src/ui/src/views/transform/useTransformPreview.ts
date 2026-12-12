import { useEffect, useRef, useState } from 'react'
import { transformApi } from '../../api/transform'
import { createRequestTracker } from '../../components/requestTracking'
import { errorMessage } from '../../lib/errors'
import type { DiffResult, TransformSpec } from '../../types'

export function useTransformPreview(spec: TransformSpec, datasetId: string, canPreview: boolean, stepId: string) {
  const [preview, setPreview] = useState<DiffResult | null>(null)
  const [previewLoading, setPreviewLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const previewTrackerRef = useRef(createRequestTracker())

  // Cleanup transient async work on unmount
  useEffect(() => () => {
    previewTrackerRef.current.invalidate()
  }, [])
  const specSnapshot = JSON.stringify(spec)

  useEffect(() => {
    setPreview(null)
    setError(null)
  }, [stepId])

  async function runPreview(specToUse: TransformSpec, datasetIdToUse: string) {
    const requestToken = previewTrackerRef.current.begin()
    setPreviewLoading(true)
    setError(null)
    try {
      const result = await transformApi.preview(datasetIdToUse, specToUse, 50)
      if (!previewTrackerRef.current.isCurrent(requestToken)) return
      setPreview(result)
    } catch (err) {
      if (!previewTrackerRef.current.isCurrent(requestToken)) return
      setError(errorMessage(err))
    } finally {
      if (previewTrackerRef.current.isCurrent(requestToken)) {
        setPreviewLoading(false)
      }
    }
  }

  async function handlePreview() {
    if (!canPreview) return
    await runPreview(spec, datasetId)
  }

  // Auto-preview: debounce-triggered whenever the spec or canPreview changes.
  useEffect(() => {
    const tracker = previewTrackerRef.current
    if (!canPreview) {
      tracker.invalidate()
      setPreviewLoading(false)
      return
    }
    const capturedSpec = spec
    const capturedId = datasetId
    const timer = setTimeout(() => { runPreview(capturedSpec, capturedId) }, 700)
    return () => {
      clearTimeout(timer)
      tracker.invalidate()
    }
    // Keyed on the spec's JSON, not its identity, so an equal spec does not
    // restart the debounce.
  }, [specSnapshot, canPreview, datasetId]) // oxlint-disable-line react-hooks/exhaustive-deps

  return { preview, setPreview, previewLoading, error, setError, handlePreview }
}

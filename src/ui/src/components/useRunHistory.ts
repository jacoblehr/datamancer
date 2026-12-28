import { useCallback, useEffect, useState } from 'react'
import { workflowApi } from '../api/workflow'
import { errorMessage } from '../lib/errors'
import type { Run } from '../types'
import { createRequestTracker } from './requestTracking'

const PAGE_SIZE = 50
const POLL_MS = 1800

const isLive = (run: Run) => run.status === 'pending' || run.status === 'running'

export function useRunHistory(workflowId: string, refreshKey: string | undefined, trackedRun?: Run | null) {
  const [tracker] = useState(createRequestTracker)
  const [history, setHistory] = useState<{ runs: Run[]; nextBefore: string | null }>({ runs: [], nextBefore: null })
  const [loading, setLoading] = useState(true)
  const [failure, setFailure] = useState<{ message: string; before: string | null } | null>(null)
  const [pollFailures, setPollFailures] = useState(0)

  const loadPage = useCallback(async (before: string | null) => {
    const token = tracker.begin()
    setLoading(true)
    setFailure(null)
    try {
      const page = await workflowApi.listRuns(workflowId, PAGE_SIZE + 1, before)
      if (!tracker.isCurrent(token)) return
      const rows = page.slice(0, PAGE_SIZE)
      const nextBefore = page.length > PAGE_SIZE ? rows[PAGE_SIZE - 1].id : null
      setHistory((previous) => ({ runs: before === null ? rows : [...previous.runs, ...rows], nextBefore }))
    } catch (err) {
      if (tracker.isCurrent(token)) setFailure({ message: errorMessage(err), before })
    } finally {
      if (tracker.isCurrent(token)) setLoading(false)
    }
  }, [tracker, workflowId])

  useEffect(() => {
    void loadPage(null)
    return tracker.invalidate
  }, [loadPage, refreshKey, tracker])

  // The workbench already reads the tracked record. History uses that same
  // confirmation instead of independently polling the same ID.
  const liveKey = JSON.stringify(history.runs.filter((run) => isLive(run) && run.id !== trackedRun?.id).map((run) => run.id))
  useEffect(() => {
    const ids: string[] = JSON.parse(liveKey)
    if (ids.length === 0) return
    let stopped = false
    let timer = window.setTimeout(poll, POLL_MS)
    setPollFailures(0)
    async function poll() {
      try {
        const updates = await Promise.all(ids.map((id) => workflowApi.getRun(id)))
        if (stopped) return
        const byId = new Map(updates.map((run) => [run.id, run]))
        setHistory((previous) => ({
          ...previous, runs: previous.runs.map((run) => isLive(run) ? byId.get(run.id) ?? run : run),
        }))
        setPollFailures(0)
      } catch {
        if (!stopped) setPollFailures((n) => n + 1)
      } finally {
        if (!stopped) timer = window.setTimeout(poll, POLL_MS)
      }
    }
    return () => { stopped = true; window.clearTimeout(timer) }
  }, [liveKey])

  return {
    runs: trackedRun ? history.runs.map((run) => run.id === trackedRun.id ? trackedRun : run) : history.runs,
    loading, error: failure?.message,
    retry: () => loadPage(failure?.before ?? null),
    stale: liveKey !== '[]' && pollFailures >= 3,
    hasMore: history.nextBefore !== null,
    refresh: () => loadPage(null),
    loadOlder: () => {
      if (!loading && history.nextBefore !== null) void loadPage(history.nextBefore)
    },
  }
}

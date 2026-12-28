import { createStore } from 'zustand/vanilla'
import { workflowApi } from '../../api/workflow'
import type { InputBinding, Run } from '../../types'
import { isLiveRun, isMissingRun, RUN_ERROR_BACKOFF_MS, RUN_LONG_WAIT_MS, RUN_NORMAL_POLL_MS, RUN_READ_TIMEOUT_MS, RUN_SLOW_POLL_MS, RUN_SUBMIT_TIMEOUT_MS, startRun, submitWasRejected, validRun } from './runExecution'

export type TrackingKind = 'idle' | 'checkingActive' | 'submitting' | 'checkingSubmit' | 'progress' | 'slow' | 'reconnecting'
  | 'unknown' | 'unconfirmedActive' | 'unconfirmedClear' | 'unconfirmedOffline' | 'cancelUnknown' | 'gone' | 'terminal'
export type Submission = { inputFiles: Record<string, string>; binding: InputBinding; referenceBindings?: Record<string, InputBinding> }
  | { replayedFrom: string }
type Unconfirmed = { kind: 'unconfirmed'; inputContext: string; submission: Submission }
type Known = { kind: 'known'; id: string; inputContext: string | null }
type Target = { kind: 'lookup' } | Known | Unconfirmed

interface RunSession {
  tracking: { kind: TrackingKind; run: Run | null; inputContext: string | null }
  cancelling: boolean
  knownId: string | null
  checking: boolean
  cancelNotice: 'stillActive' | 'finishedFirst' | null
  attach: () => () => void
  reconcile: () => void
  dismiss: () => void
  submit: (inputContext: string, submission: Submission, options?: { start?: () => Promise<Run>; onSubmitted?: () => void }) => Promise<void>
  confirmRestart: () => Promise<void>
  cancel: () => Promise<void>
}

const ACTIVE_WORKFLOWS_MAX = 100
const activeSessions = new Map<string, ReturnType<typeof createRunSession>>()

export function workflowRunSession(workflowId: string) {
  return activeSessions.get(workflowId) ?? createRunSession(workflowId)
}

export function runControlsLocked(kind: TrackingKind): boolean {
  return kind !== 'idle' && kind !== 'terminal'
}

export function isUnconfirmed(kind: TrackingKind): boolean {
  return kind === 'unconfirmedActive' || kind === 'unconfirmedClear' || kind === 'unconfirmedOffline'
}

function restoreTarget(key: string): Known | Unconfirmed | null {
  try {
    const value = JSON.parse(sessionStorage.getItem(key) ?? 'null') as Known | Unconfirmed | null
    if (value?.kind === 'known' && typeof value.id === 'string' && value.id && (value.inputContext === null || typeof value.inputContext === 'string')) return value
    if (value?.kind !== 'unconfirmed' || typeof value.inputContext !== 'string' || !value.submission) return null
    const submission = value.submission
    if ('replayedFrom' in submission) return typeof submission.replayedFrom === 'string' ? value : null
    if (submission.binding?.status !== 'ready' || !submission.inputFiles || typeof submission.inputFiles !== 'object') return null
    return value
  } catch {
    return null
  }
}

function runSubmission(workflowId: string, submission: Submission) {
  return 'replayedFrom' in submission
    ? workflowApi.replayRun(submission.replayedFrom, RUN_SUBMIT_TIMEOUT_MS)
    : startRun(workflowId, submission.inputFiles, submission.binding, submission.referenceBindings)
}

function createRunSession(workflowId: string) {
  const key = `datamancer:run-tracking:${workflowId}`
  const restored = restoreTarget(key)
  const session = createStore<RunSession>()((set, get) => {
    let target: Target | null = restored ?? { kind: 'lookup' }
    let attached = false
    let timer: ReturnType<typeof setTimeout> | undefined
    let read: Promise<void> | null = null
    let failures = 0
    let activeSince = performance.now()
    let delayMs = RUN_NORMAL_POLL_MS
    const listActive = (status: Run['status']) => workflowApi.listRuns(workflowId, 1, null, { status, timeoutMs: RUN_READ_TIMEOUT_MS })

    function remember(value: Known | Unconfirmed | null) {
      try {
        if (value) sessionStorage.setItem(key, JSON.stringify(value))
        else sessionStorage.removeItem(key)
      } catch {
        // The in-memory session still protects this workflow when storage is unavailable.
      }
    }

    function setKind(kind: TrackingKind) {
      set(({ tracking }) => ({ tracking: { ...tracking, kind } }))
    }

    function settle(kind: 'idle' | 'terminal' | 'gone', run: Run | null = null) {
      target = null
      remember(null)
      if (activeSessions.get(workflowId) === session) activeSessions.delete(workflowId)
      set(({ tracking }) => ({ knownId: null, tracking: { kind, run, inputContext: tracking.inputContext } }))
    }

    function applyRecord(run: Run) {
      failures = 0
      delayMs = RUN_NORMAL_POLL_MS
      if (!isLiveRun(run)) { set({ cancelNotice: null }); settle('terminal', run); return }
      if (target?.kind !== 'known') {
        activeSince = performance.now()
        target = { kind: 'known', id: run.id, inputContext: get().tracking.inputContext }
        remember(target)
      }
      if (activeSessions.size < ACTIVE_WORKFLOWS_MAX && !activeSessions.has(workflowId)) activeSessions.set(workflowId, session)
      // The recorded start time includes time before a reload or tab switch.
      const takingLong = performance.now() - activeSince >= RUN_LONG_WAIT_MS || Date.now() - Date.parse(run.startedAt) >= RUN_LONG_WAIT_MS
      const kind = takingLong ? 'slow' : 'progress'
      set(({ tracking }) => ({ knownId: run.id, tracking: { ...tracking, kind, run } }))
    }

    function requireRecord(run: Run | undefined, runId?: string): Run {
      if (!validRun(run, workflowId, runId)) throw new Error('Invalid run status response.')
      return run
    }

    async function readKnown(runId: string, afterCancel = false) {
      try {
        const record = requireRecord(await workflowApi.getRun(runId, RUN_READ_TIMEOUT_MS), runId)
        applyRecord(record)
        if (afterCancel && record.status !== 'cancelled') set({ cancelNotice: isLiveRun(record) ? 'stillActive' : 'finishedFirst' })
      } catch (err) {
        if (isMissingRun(err)) { settle('gone'); return }
        const backoff = RUN_ERROR_BACKOFF_MS[failures]
        failures = Math.min(failures + 1, RUN_ERROR_BACKOFF_MS.length)
        delayMs = afterCancel ? RUN_SLOW_POLL_MS : backoff ?? RUN_SLOW_POLL_MS
        if (afterCancel || get().tracking.kind === 'cancelUnknown') setKind('cancelUnknown')
        else setKind(backoff === undefined ? 'unknown' : 'reconnecting')
      }
    }

    async function newestActive(): Promise<Run | null> {
      const pending = await listActive('pending')
      if (!attached) throw new Error('Workflow view closed during the status check.')
      const running = await listActive('running')
      if (!attached) throw new Error('Workflow view closed during the status check.')
      const live = [...running, ...pending].map((run) => requireRecord(run)).filter(isLiveRun)
      live.sort((a, b) => Date.parse(b.startedAt) - Date.parse(a.startedAt))
      return live[0] ?? null
    }

    function schedule() {
      clearTimeout(timer)
      // One timer and one bounded read at a time, only in the mounted view.
      // Unconfirmed submissions need explicit user recovery, not a background restart.
      if (attached && target && target.kind !== 'unconfirmed' && !get().cancelling && !read && get().tracking.kind !== 'submitting') {
        timer = setTimeout(() => check(), delayMs)
      }
    }

    async function checkActive(mode: 'lookup' | 'unconfirmed') {
      const live = await newestActive()
      if (mode === 'unconfirmed') {
        // The current contract cannot attribute any candidate, even with the same inputs.
        setKind(live ? 'unconfirmedActive' : 'unconfirmedClear')
      } else if (live) applyRecord(live)
      else {
        const previous = get().tracking.run
        if (previous && !isLiveRun(previous)) settle('terminal', previous)
        else settle('idle')
      }
    }

    function check() {
      clearTimeout(timer)
      if (!attached || !target || get().cancelling || get().tracking.kind === 'submitting') return
      if (read) return
      const current = target
      read = (async () => {
        try {
          if (current.kind === 'known') await readKnown(current.id)
          else await checkActive(current.kind)
        } catch {
          delayMs = RUN_SLOW_POLL_MS
          setKind(current.kind === 'unconfirmed' ? 'unconfirmedOffline' : 'unknown')
        } finally {
          read = null
          set({ checking: false })
          schedule()
        }
      })()
    }

    async function post(attempt: Unconfirmed, start: () => Promise<Run>, mode: 'initial' | 'retry') {
      remember(attempt)
      try {
        applyRecord(requireRecord(await start()))
      } catch (err) {
        if (submitWasRejected(err)) {
          if (mode === 'retry') setKind('unconfirmedClear')
          else settle('idle')
          throw err
        }
        target = attempt
        setKind('checkingSubmit')
        check()
        return
      }
      schedule()
    }

    return {
      tracking: { kind: restored?.kind === 'unconfirmed' ? 'checkingSubmit' : 'checkingActive', run: null, inputContext: restored?.inputContext ?? null },
      cancelling: false,
      knownId: restored?.kind === 'known' ? restored.id : null,
      checking: false,
      cancelNotice: null,
      attach() {
        attached = true
        if (restored && activeSessions.size < ACTIVE_WORKFLOWS_MAX && !activeSessions.has(workflowId)) activeSessions.set(workflowId, session)
        check()
        return () => { attached = false; clearTimeout(timer) }
      },
      reconcile() {
        const kind = get().tracking.kind
        if (!attached || get().cancelling || kind === 'gone' || kind === 'submitting') return
        if (!target && !read) { target = { kind: 'lookup' }; setKind('checkingActive') }
        if (kind === 'unknown' || kind === 'cancelUnknown' || isUnconfirmed(kind)) set({ checking: true })
        check()
      },
      dismiss() { if (get().tracking.kind === 'gone') settle('idle') },
      async submit(inputContext, submission, { start = () => runSubmission(workflowId, submission), onSubmitted } = {}) {
        if (runControlsLocked(get().tracking.kind) || activeSessions.has(workflowId)) return
        if (activeSessions.size >= ACTIVE_WORKFLOWS_MAX) throw new Error('Too many unresolved workflows. Check their run status before starting another.')
        activeSessions.set(workflowId, session)
        set({ tracking: { kind: 'submitting', run: null, inputContext }, cancelNotice: null })
        onSubmitted?.()
        await post({ kind: 'unconfirmed', inputContext, submission }, start, 'initial')
      },
      async confirmRestart() {
        if (get().tracking.kind !== 'unconfirmedClear' || target?.kind !== 'unconfirmed' || read || !attached) return
        const attempt = target
        setKind('submitting') // Claim the action before awaiting anything, including the safety lookup.
        try {
          if (await newestActive()) { setKind('unconfirmedActive'); return }
        } catch {
          setKind('unconfirmedOffline')
          return
        }
        // This is not atomic with the POST: another client, automation or a
        // delayed earlier submit can still start after the fresh lookup.
        await post(attempt, () => runSubmission(workflowId, attempt.submission), 'retry')
      },
      async cancel() {
        if (!attached || get().cancelling || target?.kind !== 'known') return
        const { id } = target
        clearTimeout(timer)
        set({ cancelling: true, cancelNotice: null })
        try {
          await read
          if (target?.kind !== 'known' || target.id !== id) return
          try {
            applyRecord(requireRecord(await workflowApi.cancelRun(id, RUN_READ_TIMEOUT_MS), id))
          } catch {
            if (attached) await readKnown(id, true)
            else setKind('cancelUnknown')
          }
        } finally {
          set({ cancelling: false })
          schedule()
        }
      },
    }
  })
  return session
}

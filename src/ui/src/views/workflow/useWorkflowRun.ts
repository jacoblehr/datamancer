import { useCallback, useEffect, useRef, useState } from 'react'
import { useStore } from 'zustand'
import { useDatasetStore } from '../../store/datasetStore'
import { useProjectStore } from '../../store/projectStore'
import { useWorkflowStore } from '../../store/workflowStore'
import { workflowApi } from '../../api/workflow'
import { errorDetails } from '../../lib/errors'
import { blockingCompareStep } from '../../lib/verification'
import type { InputBinding, Run } from '../../types'
import { checkRunInputs, remapBinding } from './runInputs'
import { runControlsLocked, workflowRunSession } from './workflowRunSession'
import { EventTypes, onBackendEvent } from '../../hooks/useBackendEvents'

export function contextOwns(ownerContext: string, ownerToken: number, currentContext: string, currentToken: number): boolean {
  return ownerContext === currentContext && ownerToken === currentToken
}

interface Options {
  workflowId: string
  primaryId: string | null
  /** Reference input ID → dataset ID, for every reference the workflow declares. */
  referenceMap: Record<string, string>
  referencePairs: ReadonlyArray<readonly [string, string]>
  /** Changes with the selected inputs; stale approvals and automatic result navigation are discarded. */
  inputContext: string
  /** Records walkthrough progress; the hook only names the milestones. */
  mark: (milestone: 'run' | 'february') => void
  /** A terminal record, including a failed run found by discovery rather than local submission. */
  onTerminal?: (run: Run, source: 'submitted' | 'discovered') => void
  /** A successful run finished: the view shows its result. */
  onSucceeded: (run: Run) => void
  /** Some input needs a column mapping decision before the run can start. */
  onNeedsReview: () => void
  /** Review is no longer pending (approved or abandoned). */
  onReviewCleared: () => void
}

/**
 * Starting runs for a workflow: checking the inputs against their contracts,
 * the column-review step when an input needs a decision, and following the run
 * to completion. The workbench owns what is on screen; this owns the run.
 */
export function useWorkflowRun({ workflowId, primaryId, referenceMap, referencePairs, inputContext, mark, onTerminal, onSucceeded, onNeedsReview, onReviewCleared }: Options) {
  const loadWorkflow = useWorkflowStore((s) => s.loadWorkflow)
  const datasets = useDatasetStore((s) => s.datasets)
  const projectDatasets = useProjectStore((s) => s.projectDatasets)

  const [session] = useState(() => workflowRunSession(workflowId))
  const { tracking, knownId, cancelling, checking, cancelNotice, attach, reconcile, dismiss, submit, confirmRestart, cancel } = useStore(session)
  const run = tracking.run
  const discoveredTerminal = tracking.kind === 'terminal' && tracking.inputContext === null ? run : null
  const runLocked = runControlsLocked(tracking.kind)
  const mounted = useRef(false)
  useEffect(() => {
    mounted.current = true
    const detach = attach()
    const unsubscribe = onBackendEvent(EventTypes.Reconnected, reconcile)
    return () => { mounted.current = false; unsubscribe(); detach() }
  }, [attach, reconcile])
  const bindingOwner = useRef<number | null>(null)
  const [lastRun, setLastRun] = useState<Run | null>(null)
  // The newest recorded run when its comparison found blockers. It is recorded
  // as failed, so lastRun skips it, but Compare still has to show it.
  const [blockedRun, setBlockedRun] = useState<Run | null>(null)
  const [runError, setRunError] = useState<string | null>(null)
  const [pendingBindings, setPendingBindings] = useState<InputBinding[] | null>(null)
  const [bindingBusy, setBindingBusy] = useState(false)
  // Bumped after automated runs (watched folder).
  const [runsVersion, setRunsVersion] = useState(0)
  const reviewIndex = pendingBindings?.findIndex((b) => b.status !== 'ready') ?? -1
  const activeBinding = pendingBindings?.[reviewIndex]

  const contextOwnerRef = useRef({ context: inputContext, token: 0 })
  if (contextOwnerRef.current.context !== inputContext) {
    contextOwnerRef.current = { context: inputContext, token: contextOwnerRef.current.token + 1 }
  }
  const inputContextRef = useRef(inputContext)
  inputContextRef.current = inputContext
  const contextToken = contextOwnerRef.current.token

  useEffect(() => {
    let current = true
    // Set both together: the older success alone would read as a pass while a
    // newer blocked run is still loading.
    Promise.all([workflowApi.latestSuccessfulRun(workflowId), workflowApi.listRuns(workflowId, 1, null)])
      .then(([latest, [newest]]) => {
        if (!current) return
        setLastRun(latest)
        setBlockedRun(newest && blockingCompareStep(newest) ? newest : null)
      })
      .catch(() => { /* best effort: the Runs panel reports list errors */ })
    return () => { current = false }
  }, [workflowId, runsVersion])

  // Selecting different inputs invalidates a pending review and any shown error.
  useEffect(() => {
    setPendingBindings(null)
    setRunError(null)
    setBindingBusy(false)
  }, [inputContext])

  const onAutomatedRun = useCallback(() => {
    setRunsVersion((v) => v + 1)
    reconcile()
    void loadWorkflow(workflowId)
  }, [workflowId, loadWorkflow, reconcile])

  const handledTerminal = useRef<Run | null>(null)
  useEffect(() => {
    if (tracking.kind !== 'terminal' || !tracking.run || handledTerminal.current === tracking.run) return
    const completed = tracking.run
    handledTerminal.current = completed
    // A discovered run updates Compare, but doesn't own navigation or a rerun
    // investigation. A submission for different inputs doesn't own those either.
    if (tracking.inputContext !== inputContext) {
      if (tracking.inputContext === null) onTerminal?.(completed, 'discovered')
      setRunsVersion((version) => version + 1)
      return
    }
    onTerminal?.(completed, 'submitted')
    if (completed.status !== 'succeeded') return
    setLastRun(completed)
    setBlockedRun(null)
    onSucceeded(completed)
    mark('run')
    // Next month's run counts once every input is February's file.
    const nameOf = (id: string) => (datasets[id] ?? projectDatasets.find((d) => d.id === id))?.name ?? ''
    if (completed.previousRunId && Object.values(completed.inputFiles).every((id) => /2025-02/.test(nameOf(id)))) mark('february')
    void loadWorkflow(workflowId) // the first run captures the input contract
  }, [tracking, inputContext, onTerminal, onSucceeded, mark, datasets, projectDatasets, loadWorkflow, workflowId])

  function ownsInputContext() {
    return mounted.current && contextOwns(inputContext, contextToken, inputContextRef.current, contextOwnerRef.current.token)
  }

  /** Execute only approvals tied to this workflow's selected inputs. */
  async function executeRun([primary, ...lookups]: InputBinding[], onSubmitted?: () => void) {
    if (!ownsInputContext() || !primaryId || primary.datasetId !== primaryId) return
    const files = { ...referenceMap, [primary.contractId]: primaryId }
    const approvals = lookups.length ? Object.fromEntries(lookups.map((b) => [b.contractId, b])) : undefined
    // Drift warnings can contain sample values and are not needed to reuse a reviewed mapping.
    const approved = ({ driftWarnings: _drift, ...binding }: InputBinding) => binding
    const referenceBindings = approvals && Object.fromEntries(Object.entries(approvals).map(([key, value]) => [key, approved(value)]))
    await submit(inputContext, { inputFiles: files, binding: approved(primary), referenceBindings }, { onSubmitted })
  }

  async function reviewOrRun(bindings: InputBinding[], onSubmitted?: () => void) {
    if (bindings.some((b) => b.status !== 'ready')) {
      setPendingBindings(bindings)
      onNeedsReview()
      return
    }
    setPendingBindings(null)
    onReviewCleared()
    await executeRun(bindings, onSubmitted)
  }

  async function withBindingCheck(check: () => Promise<void>) {
    const kind = session.getState().tracking.kind
    if (!ownsInputContext() || bindingOwner.current === contextToken || runControlsLocked(kind)) return
    bindingOwner.current = contextToken
    setBindingBusy(true)
    setRunError(null)
    try {
      await check()
    } catch (err) {
      if (ownsInputContext()) setRunError(errorDetails(err))
    } finally {
      if (bindingOwner.current === contextToken) bindingOwner.current = null
      if (ownsInputContext()) setBindingBusy(false)
    }
  }

  async function handleRun(onSubmitted?: () => void) {
    if (!primaryId) return
    await withBindingCheck(async () => {
      const bindings = await checkRunInputs(workflowId, primaryId, referencePairs)
      if (!ownsInputContext()) return
      void loadWorkflow(workflowId)
      await reviewOrRun(bindings, onSubmitted)
    })
  }

  async function handleBindingConfirm() {
    if (!pendingBindings || !activeBinding) return
    await withBindingCheck(async () => {
      const reviewed = await workflowApi.bind(workflowId, activeBinding.datasetId, activeBinding.columnMappings, activeBinding.contractId)
      if (!ownsInputContext()) return
      await reviewOrRun(pendingBindings.map((b, i) => i === reviewIndex ? reviewed : b))
    })
  }

  /** Replace one column mapping of the input under review. */
  function updateReviewMapping(expectedName: string, actualName: string) {
    setPendingBindings((current) => current?.map((b, i) => i === reviewIndex ? remapBinding(b, expectedName, actualName) : b) ?? null)
  }

  return {
    runLocked, run, discoveredTerminal, lastRun, blockedRun, runError, dismissRunError: () => setRunError(null),
    trackingKind: tracking.kind, knownId, cancelling, checking, cancelNotice, confirmRestart,
    retryStatus: reconcile, dismissMissing: dismiss, cancelRun: cancel,
    replayRun: (runId: string) => submit(inputContext, { replayedFrom: runId }),
    bindingBusy, activeBinding,
    reviewReferenceId: reviewIndex > 0 ? activeBinding?.contractId : undefined,
    cancelReview: () => setPendingBindings(null),
    handleRun, handleBindingConfirm, updateReviewMapping, onAutomatedRun,
  }
}

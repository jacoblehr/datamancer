import { useCallback, useEffect, useRef, useState } from 'react'
import { useDatasetStore } from '../../store/datasetStore'
import { useProjectStore } from '../../store/projectStore'
import { useRunStore } from '../../store/runStore'
import { useWorkflowStore } from '../../store/workflowStore'
import { workflowApi } from '../../api/workflow'
import { errorMessage } from '../../lib/errors'
import { useToast } from '../../components/ToastProvider'
import type { InputBinding, Run } from '../../types'
import { checkRunInputs, remapBinding } from './runInputs'
import { emptiedValues, formatDuration } from './RunBar'

interface Options {
  workflowId: string
  primaryId: string | null
  /** Reference input ID → dataset ID, for every reference the workflow declares. */
  referenceMap: Record<string, string>
  referencePairs: ReadonlyArray<readonly [string, string]>
  /** Changes whenever the selected inputs change; in-flight work for an older context is dropped. */
  inputContext: string
  /** Records walkthrough progress; the hook only names the milestones. */
  mark: (milestone: 'run' | 'february') => void
  /** A run finished: the view shows its result. */
  onSucceeded: () => void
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
export function useWorkflowRun({ workflowId, primaryId, referenceMap, referencePairs, inputContext, mark, onSucceeded, onNeedsReview, onReviewCleared }: Options) {
  const loadWorkflow = useWorkflowStore((s) => s.loadWorkflow)
  const datasets = useDatasetStore((s) => s.datasets)
  const projectDatasets = useProjectStore((s) => s.projectDatasets)
  const { startRun, pollUntilDone, pruneRuns } = useRunStore()
  const toast = useToast()

  const [running, setRunning] = useState(false)
  const [run, setRun] = useState<Run | null>(null)
  const [lastRun, setLastRun] = useState<Run | null>(null)
  const [runError, setRunError] = useState<string | null>(null)
  const [pendingBindings, setPendingBindings] = useState<InputBinding[] | null>(null)
  const [bindingBusy, setBindingBusy] = useState(false)
  // Bumped after automated runs (watched folder / schedule).
  const [runsVersion, setRunsVersion] = useState(0)
  const reviewIndex = pendingBindings?.findIndex((b) => b.status !== 'ready') ?? -1
  const activeBinding = pendingBindings?.[reviewIndex]

  const inputContextRef = useRef(inputContext)
  inputContextRef.current = inputContext

  useEffect(() => {
    let current = true
    workflowApi.listRuns(workflowId)
      .then((runs) => { if (current) setLastRun(runs.find((r) => r.status === 'succeeded') ?? null) })
      .catch(() => { /* best effort: the Runs panel reports list errors */ })
    return () => { current = false }
  }, [workflowId, runsVersion])

  // Selecting different inputs invalidates a pending review and any shown error.
  useEffect(() => {
    setPendingBindings(null)
    setRunError(null)
  }, [inputContext])

  const onAutomatedRun = useCallback(() => {
    setRunsVersion((v) => v + 1)
    void loadWorkflow(workflowId)
  }, [workflowId, loadWorkflow])

  /** Execute only approvals tied to this workflow's selected inputs. */
  async function executeRun([primary, ...lookups]: InputBinding[]) {
    const isCurrent = () => inputContextRef.current === inputContext
    if (!isCurrent() || !primaryId || primary.datasetId !== primaryId) return
    const files = { ...referenceMap, [primary.contractId]: primaryId }
    const approvals = lookups.length ? Object.fromEntries(lookups.map((b) => [b.contractId, b])) : undefined
    setRunning(true)
    setRunError(null)
    setRun(null)
    try {
      const started = await startRun(workflowId, files, primary, approvals)
      if (isCurrent()) setRun(started)
      const completed = await pollUntilDone(started.id, (r) => { if (isCurrent()) setRun({ ...r }) })
      if (!isCurrent()) return
      setRun({ ...completed })
      pruneRuns()
      if (completed.status === 'succeeded') {
        setLastRun(completed)
        onSucceeded()
        mark('run')
        const primaryName = (datasets[primaryId] ?? projectDatasets.find((d) => d.id === primaryId))?.name ?? ''
        if (completed.previousRunId && /2025-02/.test(primaryName)) mark('february')
        const emptied = emptiedValues(completed)
        const summary = `Run complete: ${completed.metrics.rowsOut.toLocaleString()} rows out in ${formatDuration(completed.metrics.duration)}`
        if (emptied > 0 || (completed.drift?.length ?? 0) > 0) toast.info(`${summary}. Review the warnings below.`)
        else toast.success(summary)
        void loadWorkflow(workflowId) // the first run captures the input contract
      } else {
        setRunError(completed.error || `Run ${completed.status}`)
      }
    } catch (err) {
      if (isCurrent()) setRunError(errorMessage(err))
    } finally {
      setRunning(false)
    }
  }

  async function reviewOrRun(bindings: InputBinding[]) {
    if (bindings.some((b) => b.status !== 'ready')) {
      setPendingBindings(bindings)
      onNeedsReview()
      return
    }
    setPendingBindings(null)
    onReviewCleared()
    await executeRun(bindings)
  }

  async function handleRun() {
    if (running || bindingBusy || !primaryId) return
    setRunError(null)
    setBindingBusy(true)
    try {
      const bindings = await checkRunInputs(workflowId, primaryId, referencePairs)
      if (inputContextRef.current !== inputContext) return
      void loadWorkflow(workflowId)
      await reviewOrRun(bindings)
    } catch (err) {
      if (inputContextRef.current === inputContext) setRunError(errorMessage(err))
    } finally {
      setBindingBusy(false)
    }
  }

  async function handleBindingConfirm() {
    if (!pendingBindings || !activeBinding || bindingBusy || running) return
    setBindingBusy(true)
    setRunError(null)
    try {
      const reviewed = await workflowApi.bind(workflowId, activeBinding.datasetId, activeBinding.columnMappings, activeBinding.contractId)
      if (inputContextRef.current !== inputContext) return
      await reviewOrRun(pendingBindings.map((b, i) => i === reviewIndex ? reviewed : b))
    } catch (err) {
      if (inputContextRef.current === inputContext) setRunError(errorMessage(err))
    } finally {
      setBindingBusy(false)
    }
  }

  /** Replace one column mapping of the input under review. */
  function updateReviewMapping(expectedName: string, actualName: string) {
    setPendingBindings((current) => current?.map((b, i) => i === reviewIndex ? remapBinding(b, expectedName, actualName) : b) ?? null)
  }

  return {
    running, run, lastRun, runError, dismissRunError: () => setRunError(null),
    bindingBusy, activeBinding,
    cancelReview: () => setPendingBindings(null),
    handleRun, handleBindingConfirm, updateReviewMapping, onAutomatedRun,
  }
}

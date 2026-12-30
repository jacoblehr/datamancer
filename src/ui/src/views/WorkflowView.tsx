import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { open as openDialog, save as saveDialog } from '@tauri-apps/plugin-dialog'
import { useShallow } from 'zustand/react/shallow'
import {
  Check,
  Loader2,
  Pencil,
  X,
} from 'lucide-react'
import { FileImportOptions, supportsImportPreview } from '../components/FileImportOptions'
import { Layout } from '../components/Layout'
import { StepStack } from '../components/StepStack'
import { WorkflowToolbar } from './workflow/WorkflowToolbar'
import { WorkflowInspector } from './workflow/WorkflowInspector'
import { insertionIndex, useStepMutations } from './workflow/useStepMutations'
import type { Inspector, PanelMode, ViewMode } from './workflow/workbenchModes'
import { ProfileView } from './ProfileView'
import { AffectedRowsView } from './AffectedRowsView'
import { useProfileEvidence } from './workflow/useProfileEvidence'
import { CompareView } from './workflow/CompareView'
import { CompareSetup, type CompareDraft } from './CompareSetup'
import { createComparison } from '../lib/createComparison'
import { GridView } from './GridView'
import { BindingReview } from '../components/BindingReview'
import { usedKeyboard } from '../lib/inputModality'
import { useWorkflowStore } from '../store/workflowStore'
import { useDatasetStore } from '../store/datasetStore'
import { useProjectStore } from '../store/projectStore'
import { useTabStore } from '../store/tabStore'
import { useRunStream } from '../hooks/useRunStream'
import { describeCursor, useStepCursor } from '../hooks/useStepCursor'
import { workflowApi, type DraftRecipe } from '../api/workflow'
import { ApiError } from '../api'
import { errorDetails, errorMessage } from '../lib/errors'
import { ImportFailure } from '../components/ImportFailure'
import { inputFileName, runInputLabel } from './workflow/newFile'
import { stripDataExtension } from '../lib/format'
import { previewedReference, referenceInputIds } from './workflow/runInputs'
import { needsJoinChoice } from './transform/spec'
import { useWorkflowInputs } from './workflow/useWorkflowInputs'
import { useWorkflowRun } from './workflow/useWorkflowRun'
import { hasCompareEvidence } from '../lib/verification'
import { investigationForContext } from './workflow/compareInvestigation'
import { useCompareInvestigation } from './workflow/useCompareInvestigation'
import { InputsSection, inputControlName } from './workflow/InputsSection'
import { WorkflowInputChooser } from './workflow/WorkflowInputChooser'
import { CursorBar } from './workflow/CursorBar'
import { CentreMessage } from './workflow/CentreMessage'
import { ResultButton } from './workflow/ResultButton'
import { UnsavedChangesNotice } from './workflow/UnsavedChangesNotice'
import { RunBar, ranEarlierRecipe } from './workflow/RunBar'
import { PublishOutput } from './workflow/PublishOutput'
import { NextFileButton, nextFileNote } from './workflow/NextFile'
import { OutputRows, StillInOutput, useOutputRows } from './workflow/StillInOutput'
import { publishStatusText } from './workflow/publishText'
import { usePublishOutput } from './workflow/usePublishOutput'
import { RUN_TRACKING_DESCRIPTION_ID, RunTracking, trackingUnknown } from './workflow/RunTracking'
import { isUnconfirmed } from './workflow/workflowRunSession'
import { ScanDraft } from './workflow/ScanDraft'
import { coveredKeys } from './workflow/scanDraftSteps'
import { StepEditorPane } from './workflow/StepEditorPane'
import { StepCreationPane } from './workflow/StepCreationPane'
import { focusStepWhenShown } from '../components/focusStep'
import { CheckRowsDialog } from '../components/CheckRowsDialog'
import type { StepTarget } from './workflow/stepDraftCommands'
import { StepTogglePreview } from './workflow/StepTogglePreview'
import { SampleChecklist } from './workflow/SampleChecklist'
import { useStepRail } from './workflow/useStepRail'
import { useSampleChecklist } from './workflow/useSampleChecklist'
import { useToast } from '../components/ToastProvider'
import { usePaletteStore, type PaletteCommand } from '../store/paletteStore'
import { workflowCommands } from './workflow/paletteCommands'
import { describeConfig } from './workflow/stepText'
import { SELECTED_PRIMARY_INPUT } from '../types'
import type { Dataset, Run, StepCursor, StepMetrics, TransformSpec, WorkflowStep } from '../types'
import { ErrorText } from '../components/ErrorText'

type StepDraft = {
  id: number
  context: string
  recipe: DraftRecipe
  tabId: string | null
  cursor: StepCursor
  focusedColumn: string | null
  preset?: StepTarget
}

interface Props {
  workflowId: string
}

type InlineCompareFocus = {
  trigger: HTMLButtonElement
  stepId: string
  inputContext: string
  terminalRunId: string | null
}

function matchesDraftRecipe(workflow: { version: number; recipeSha256?: string } | null, recipe: DraftRecipe) {
  return workflow?.version === recipe.version && workflow.recipeSha256 === recipe.fingerprint
}

/**
 * Workflow workbench. Left: the pipeline (inputs → steps → result).
 * Centre: the data at the selected point, or the step editor. Right: an
 * optional inspector (contract, runs, recipe). Bottom: the latest run.
 */
export function WorkflowView({ workflowId }: Props) {
  const { loadWorkflow, reorderStep, updateStep, acceptWorkflow } = useWorkflowStore(useShallow(
    ({ loadWorkflow, reorderStep, updateStep, acceptWorkflow }) => ({
      loadWorkflow, reorderStep, updateStep, acceptWorkflow,
    }),
  ))
  const { loadDataset, importFile, importSource, datasets } = useDatasetStore(useShallow(
    ({ loadDataset, importFile, importSource, datasets }) => ({ loadDataset, importFile, importSource, datasets }),
  ))
  const inputControlsRef = useRef<HTMLFieldSetElement>(null)
  // The last file chosen for the primary input, and why one could not be opened.
  const [newFile, setNewFile] = useState<{ datasetId: string; name: string } | null>(null)
  const [openFailure, setOpenFailure] = useState<{ message: string; details: string } | null>(null)
  const pickingInput = useRef(false)
  const [hadFinished, setHadFinished] = useState(false)
  const [inputImport, setInputImport] = useState<{ path: string; referenceId?: string } | null>(null)
  const { addProjectDataset, projectDatasets, activeProject } = useProjectStore()
  const { updateTabTitle, openTab, setDirty } = useTabStore()
  const toast = useToast()

  const workflow = useWorkflowStore((s) => s.byId[workflowId] ?? null)
  const steps = useMemo(() => workflow?.steps ?? [], [workflow])
  const compareStepIds = useMemo(() => steps.filter((step) => step.config.op === 'compare').map((step) => step.id), [steps])
  const existingStepKeys = useMemo(() => new Set(steps.filter((step) => step.enabled).flatMap((step) => coveredKeys(step.config))), [steps])
  const referenceIds = useMemo(() => referenceInputIds(steps), [steps])
  const exists = useCallback(async (id: string) => {
    try { await loadDataset(id); return true } catch { return false }
  }, [loadDataset])
  const inputs = useWorkflowInputs(workflow, referenceIds, exists)
  const primaryId = inputs.primary
  const referenceMap = useMemo(() => {
    const map: Record<string, string> = {}
    for (const id of referenceIds) if (inputs.references[id]) map[id] = inputs.references[id]
    return map
  }, [referenceIds, inputs.references])
  const referencePairs = useMemo(() => referenceIds.map((id) => [id, inputs.references[id] ?? ''] as const), [referenceIds, inputs.references])

  const [mode, setMode] = useState<PanelMode>('grid')
  const [focusSummary, setFocusSummary] = useState(false)
  const inlineCompareFocus = useRef<InlineCompareFocus | null>(null)
  const summaryFocused = useCallback(() => setFocusSummary(false), [])
  const [activeStep, setActiveStep] = useState<WorkflowStep | null>(null)
  const [cursor, setCursor] = useState<StepCursor>({ kind: 'input' })
  const [inspector, setInspector] = useState<Inspector | null>(null)
  const inspectorRef = useRef<HTMLDivElement>(null)
  // The cursor bar hosts the grid's search and controls, saving the grid a row.
  const [gridToolsSlot, setGridToolsSlot] = useState<HTMLDivElement | null>(null)
  const [compareSetupOpen, setCompareSetupOpen] = useState(false)
  const [pendingToggle, setPendingToggle] = useState<{ id: string; name: string; enabled: boolean } | null>(null)
  const [draft, setDraft] = useState<StepDraft | null>(null)
  const draftSequence = useRef(0)
  const draftRef = useRef<StepDraft | null>(null)
  const confirmingDraft = useRef<StepDraft | null>(null)
  const closeDraft = useCallback(() => { draftRef.current = null; setDraft(null) }, [])
  const draftOpener = useRef<HTMLElement | null>(null)
  // Closing a draft without saving puts focus back where it was opened from.
  const cancelDraft = useCallback(() => {
    closeDraft()
    requestAnimationFrame(() => {
      const opener = draftOpener.current
      if (opener?.isConnected && opener !== document.body) opener.focus()
      else document.querySelector<HTMLElement>('[data-add-step]')?.focus()
    })
  }, [closeDraft])
  const { mutate, removeStepWithUndo, createStep, insertStepsAtCursor, handleApplyFix } = useStepMutations({
    workflowId, steps, cursor, activeStepId: activeStep?.id,
    onSelect: (step, edit) => {
      setActiveStep(step)
      setCursor({ kind: 'through', stepId: step.id })
      if (edit) setMode('transform')
    },
    onClear: () => {
      setActiveStep(null)
      setCursor({ kind: 'input' })
      setMode((m) => m === 'transform' ? 'grid' : m)
    },
  })
  const [dirty, setDirtyState] = useState(false)
  const [pendingNav, setPendingNav] = useState<(() => void) | null>(null)
  const pendingSpecRef = useRef<TransformSpec | null>(null)

  const inputContext = JSON.stringify([workflowId, primaryId, referencePairs])
  const currentDraft = draft && draft.context === inputContext && matchesDraftRecipe(workflow, draft.recipe) ? draft : null
  useEffect(() => {
    if (draft && !currentDraft && confirmingDraft.current !== draft) closeDraft()
  }, [draft, currentDraft, closeDraft])
  const investigation = useCompareInvestigation(inputContext)
  const investigationContextValid = investigation.inputContextKey === inputContext
  const contextInvestigation = investigationForContext(investigation, inputContext)
  const { selectedCompareRun, historicalRunSelected, originFinding, originRunId } = contextInvestigation

  // Only compute what is on screen: the step editor shows the step's input instead.
  const view = useStepCursor(workflowId, steps, mode === 'transform' ? null : primaryId, referenceMap, cursor)
  const stepCursor: StepCursor = mode !== 'transform' ? { kind: 'input' }
    : activeStep ? { kind: 'before', stepId: activeStep.id } : { kind: 'end' }
  const stepInput = useStepCursor(workflowId, steps, mode === 'transform' ? primaryId : null, referenceMap, stepCursor)
  // Affected rows belong to one snapshot at one point; anything else closes them.
  const evidence = useProfileEvidence(mode === 'profile' && !currentDraft ? JSON.stringify([view.key, view.datasetId]) : null)
  const checklist = useSampleChecklist(activeProject?.id, activeProject?.sample === 'orders')
  const stepRail = useStepRail(checklist.visible)
  const { mark } = checklist
  const {
    runLocked, run, discoveredTerminal, lastRun, blockedRun, runError, dismissRunError, bindingBusy, activeBinding, reviewReferenceId, cancelReview,
    handleRun, handleBindingConfirm, updateReviewMapping, onAutomatedRun, trackingKind,
    knownId, cancelling, checking, cancelNotice, confirmRestart, retryStatus, dismissMissing, cancelRun, replayRun,
  } = useWorkflowRun({
    workflowId, primaryId, referenceMap, referencePairs, inputContext, mark,
    onTerminal: (terminal, source) => {
      const request = inlineCompareFocus.current
      // Check ownership before the result replaces the focused trigger.
      inlineCompareFocus.current = source === 'submitted' && request && document.activeElement === request.trigger
        ? { ...request, terminalRunId: terminal.id } : null
      investigation.newTerminalRun(terminal, source)
    },
    onSucceeded: () => {
      if (mode === 'compare' || mode === 'transform' || mode === 'binding' || currentDraft || dirty) return
      setCursor({ kind: 'end' })
      setActiveStep(null)
      setMode('grid')
    },
    onNeedsReview: () => { closeDraft(); setMode('binding') },
    onReviewCleared: () => setMode((m) => m === 'binding' ? 'grid' : m),
  })
  const runLogs = useRunStream(run?.id ?? null)
  // Rows opened from the run result; another run or point in the workflow closes them.
  const outputRows = useOutputRows(JSON.stringify([run?.id, mode, cursor, Boolean(currentDraft)]))

  // Focus falls to the page when a workflow opens from Home, and when Run is
  // disabled for the length of a run. Put it on the next action instead, without
  // taking it from wherever the user has since moved.
  const loaded = workflow?.id === workflowId
  const busy = runLocked || bindingBusy
  const latestResult = (trackingKind === 'terminal' ? run : null) ?? blockedRun ?? lastRun
  // A discovered outcome supersedes default evidence as soon as it arrives,
  // before the terminal callback updates the investigation for subsequent runs.
  const replaceDefaultEvidence = discoveredTerminal && !historicalRunSelected && discoveredTerminal.id !== selectedCompareRun?.id
  const compareRun = replaceDefaultEvidence ? discoveredTerminal : selectedCompareRun
  const compareResult = compareRun ?? latestResult
  const newerRun = historicalRunSelected && compareResult && latestResult && compareResult.id !== latestResult.id
    && Date.parse(latestResult.startedAt) >= Date.parse(compareResult.startedAt) ? latestResult : null
  useEffect(() => {
    if (!loaded || busy || trackingKind === 'terminal') return
    // Before any run this is just an opened workflow: a pointer user needs no focus moved.
    if (!run && !activeBinding && !usedKeyboard()) return
    const active = document.activeElement
    if (active && active !== document.body && !active.matches(':disabled')) return
    const next = document.querySelector<HTMLElement>('[data-next-action="review"]')
      ?? document.querySelector<HTMLElement>('[data-next-action="findings"]')
      ?? document.querySelector<HTMLElement>('[data-next-action="run"]:enabled')
    next?.focus()
  }, [loaded, busy, run, activeBinding, primaryId, trackingKind])
  useEffect(() => {
    if (!newFile || inputImport || newFile.datasetId !== primaryId) return
    // After the frame: a closing dialog first returns focus to its opener.
    const frame = requestAnimationFrame(() => focusRun())
    return () => cancelAnimationFrame(frame)
  }, [newFile, inputImport, primaryId])
  const onCompare = mode === 'compare' && investigationContextValid && Boolean(activeStep && primaryId) && !currentDraft
  useEffect(() => {
    const request = inlineCompareFocus.current
    if (!request) return
    if (!onCompare || request.stepId !== activeStep?.id || request.inputContext !== inputContext
        || trackingKind === 'idle' || trackingKind === 'gone' || trackingKind === 'checkingSubmit' || isUnconfirmed(trackingKind)) {
      inlineCompareFocus.current = null
      return
    }
    if (!request.terminalRunId || request.terminalRunId !== compareRun?.id) return
    inlineCompareFocus.current = null
    // Only repair focus lost to the page when the inline control was removed.
    if (!request.trigger.isConnected && document.activeElement === document.body) {
      document.querySelector<HTMLElement>('[data-compare-summary]')?.focus()
    }
  }, [onCompare, activeStep?.id, inputContext, trackingKind, compareRun?.id])
  useEffect(() => {
    if (cancelNotice === 'finishedFirst') toast.info('The run finished before it could be cancelled.')
  }, [cancelNotice, toast])

  // ── Loading and resets ─────────────────────────────────────────────────
  useEffect(() => { loadWorkflow(workflowId) }, [workflowId, loadWorkflow])
  useEffect(() => {
    if (!contextInvestigation.resetToDefault) return
    setMode('grid')
    setActiveStep(null)
    setCursor({ kind: 'input' })
  }, [contextInvestigation.resetToDefault])
  useEffect(() => { setDirty(workflowId, dirty) }, [workflowId, dirty, setDirty])
  // A removed step can't stay selected.
  useEffect(() => {
    if (activeStep && !steps.some((s) => s.id === activeStep.id)) {
      setActiveStep(null)
      setCursor({ kind: 'input' })
      setMode((m) => m === 'transform' ? 'grid' : m)
    }
  }, [steps, activeStep])

  // ── Sample walkthrough progress ────────────────────────────────────────
  // Items tick when their result is on screen, not when a control is clicked.
  const shownProfile = useDatasetStore((s) => view.datasetId ? s.profiles[view.datasetId] : undefined)
  useEffect(() => { if (mode === 'profile' && shownProfile) mark('profile') }, [mode, shownProfile, mark])
  const stepShown = mode === 'transform'
    ? Boolean(activeStep && stepInput.datasetId && !stepInput.loading && !stepInput.error)
    : cursor.kind === 'through' && Boolean(view.datasetId && !view.loading && !view.error)
  useEffect(() => { if (stepShown) mark('step') }, [stepShown, mark])
  useEffect(() => {
    const latest = run ?? lastRun
    if (inspector === 'runs' && latest?.previousRunId && (latest.drift?.length ?? 0) > 0) mark('drift')
  }, [inspector, run, lastRun, mark])

  // ── Unsaved step edits ─────────────────────────────────────────────────
  const onDirtyChange = useCallback((value: boolean) => setDirtyState(value), [])
  const guard = useCallback((action: () => void) => {
    const navigate = () => { closeDraft(); action() }
    if (dirty) setPendingNav(() => navigate)
    else navigate()
  }, [dirty, closeDraft])

  /** Continue to the navigation held back by unsaved edits. */
  function leaveStep(next: () => void) {
    setDirtyState(false)
    setPendingNav(null)
    next()
  }

  // ── Keyboard shortcuts ─────────────────────────────────────────────────
  const handleRunRef = useRef<(onSubmitted?: () => void) => Promise<void>>(() => Promise.resolve())
  const shortcutRef = useRef({ busy: false, primaryId, mode, guard, draft: currentDraft })
  shortcutRef.current = { busy, primaryId, mode, guard, draft: currentDraft }
  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      // A modal dialog owns the keyboard: no run or view change behind it.
      if (document.querySelector('[aria-modal="true"]')) return
      const ctrl = e.ctrlKey || e.metaKey
      const { busy, primaryId: input, mode: m, guard: g, draft: openDraft } = shortcutRef.current
      if (e.key === 'Escape' && openDraft) { cancelDraft(); return }
      const tag = (e.target as HTMLElement)?.tagName
      if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return
      if (ctrl && e.key === 'Enter' && !e.repeat && !openDraft && m !== 'transform' && m !== 'binding') {
        e.preventDefault()
        if (!busy && input) void handleRunRef.current()
      }
      const views: Record<string, ViewMode> = { 1: 'grid', 2: 'profile' }
      if (ctrl && views[e.key]) { e.preventDefault(); g(() => setMode(views[e.key])) }
      if (e.key === 'Escape' && m === 'transform') g(() => setMode('grid'))
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [cancelDraft])

  const stepMetrics = useMemoMetrics(run?.status === 'succeeded' ? run : lastRun)

  // Ctrl+K: this workflow's commands, built from the latest state when the palette opens.
  const paletteRef = useRef<() => PaletteCommand[]>(() => [])
  const setPaletteProvider = usePaletteStore((s) => s.setProvider)
  useEffect(() => {
    setPaletteProvider(() => paletteRef.current())
    return () => setPaletteProvider(null)
  }, [setPaletteProvider])
  const focusedColumn = useDatasetStore((s) => s.focusedColumn)
  const inspectedColumn = useDatasetStore((s) => s.inspectedColumn)
  const inspectColumn = useDatasetStore((s) => s.inspectColumn)

  const publish = usePublishOutput({
    workflowId, workflowName: workflow?.name ?? '',
    inputs: inputs.restored ? { ...referenceMap, ...(primaryId ? { [SELECTED_PRIMARY_INPUT]: primaryId } : {}) } : null,
    changeKey: [workflow?.version, workflow?.recipeSha256, run?.id, run?.status, lastRun?.id, trackingKind].join('|'),
    live: trackingUnknown(trackingKind) ? 'unknown' : runLocked ? 'running' : null,
    onPublished: toast.success,
  })
  // The next file is offered once there is a finished run or a publication, and
  // stays offered (off) while a later run is active.
  const finished = Boolean(lastRun || blockedRun || publish.state?.lastPublished
    || (trackingKind === 'terminal' && run && run.status !== 'cancelled')
    || ['ready', 'published', 'stale', 'rejected', 'failed', 'unavailable'].includes(publish.state?.state ?? ''))
  if (finished && !hadFinished) setHadFinished(true)

  if (!workflow) {
    return (
      <div className="flex h-full items-center justify-center gap-2 text-sm text-gray-400">
        <Loader2 size={14} className="animate-spin" aria-hidden /> Loading workflow…
      </div>
    )
  }
  const wf = workflow

  handleRunRef.current = (onSubmitted) => new Promise<void>((resolve) => guard(() => { void handleRun(onSubmitted).then(resolve) }))

  // ── Editing ────────────────────────────────────────────────────────────
  async function handleSaveName(name: string) {
    try {
      const updated = await workflowApi.update(wf.id, { name })
      acceptWorkflow(updated)
      updateTabTitle(wf.id, updated.name)
    } catch (err) {
      toast.error(errorMessage(err))
    }
  }

  function selectStep(step: WorkflowStep) {
    guard(() => {
      setActiveStep(step)
      setCursor({ kind: 'through', stepId: step.id })
      investigation.selectStep(step.id, latestResult)
      setMode(step.config.op === 'compare' && mode === 'compare' && hasCompareEvidence(compareResult, step.id) ? 'compare' : 'transform')
    })
  }

  function openFindings(selectedRun: Run, stepId: string, fromHistory = false) {
    const step = steps.find((candidate) => candidate.id === stepId)
    if (!step || !hasCompareEvidence(selectedRun, stepId)) return
    guard(() => {
      if (fromHistory || selectedRun.id !== compareResult?.id) investigation.selectHistoricalRun(selectedRun, stepId)
      else investigation.selectStep(stepId, selectedRun)
      setActiveStep(step)
      setCursor({ kind: 'through', stepId })
      setMode('compare')
      setFocusSummary(true)
      closeFloatingInspector()
    })
  }

  /** A floating inspector covers the findings it just opened. Side by side, it stays. */
  function closeFloatingInspector() {
    const panel = inspectorRef.current?.closest('aside')
    if (!panel || getComputedStyle(panel).position !== 'absolute') return
    setInspector(null)
    // Focus that was inside the panel goes with it; put it on the view now showing.
    requestAnimationFrame(() => {
      if (document.activeElement === document.body) document.querySelector<HTMLElement>('[role="tab"][aria-label="Compare"]')?.focus()
    })
  }

  function showCompare() {
    const step = steps.find((item) => item.id === activeStep?.id && item.config.op === 'compare')
      ?? steps.find((item) => item.config.op === 'compare' && hasCompareEvidence(compareResult, item.id))
      ?? steps.find((item) => item.config.op === 'compare')
    if (!step) return
    guard(() => {
      setActiveStep(step)
      if (hasCompareEvidence(compareResult, step.id)) setCursor({ kind: 'through', stepId: step.id })
      investigation.selectStep(step.id, compareResult)
      setMode('compare')
    })
  }

  function showCursor(next: StepCursor) {
    guard(() => {
      // WebKit does not focus a clicked button, so say this close was the user's own.
      evidence.dismiss()
      outputRows.dismiss()
      setCursor(next)
      if (next.kind === 'input' || next.kind === 'end') setActiveStep(null)
      setMode((m) => (m === 'transform' || m === 'binding') ? 'grid' : m)
    })
  }

  function showView(next: ViewMode) {
    guard(() => { evidence.dismiss(); outputRows.dismiss(); setMode(next) })
  }

  function selectNewFile(dataset: Dataset) {
    addProjectDataset(dataset)
    inputs.setPrimary(dataset.id)
    setNewFile({ datasetId: dataset.id, name: inputFileName(dataset) })
  }

  function openFailureText(path: string) {
    return `Couldn’t open ${path.split(/[\\/]/).pop() ?? path}. The selected input is unchanged.`
  }

  async function importInputFile(referenceId?: string) {
    // A second activation must not open a second picker.
    if (pickingInput.current) return
    pickingInput.current = true
    // The native picker can leave focus on the page body.
    const opener = document.activeElement instanceof HTMLElement ? document.activeElement : null
    let path: string | null = null
    try {
      const selected = await openDialog({
        multiple: false,
        filters: [{ name: 'Data files', extensions: ['csv', 'tsv', 'xlsx', 'json', 'parquet'] }],
      })
      if (typeof selected !== 'string') {
        if (document.activeElement === document.body) opener?.focus()
        return
      }
      if (!referenceId) setOpenFailure(null)
      path = selected
      if (supportsImportPreview(selected)) {
        setInputImport({ path: selected, referenceId })
        return
      }
      const dataset = await importFile(selected, wf.projectId)
      if (!referenceId) return selectNewFile(dataset)
      addProjectDataset(dataset)
      inputs.setReference(referenceId, dataset.id)
      toast.success(`Imported "${dataset.name}"`)
    } catch (err) {
      if (referenceId || !path) toast.error(errorMessage(err))
      else setOpenFailure({ message: openFailureText(path), details: errorDetails(err) })
      if (document.activeElement === document.body) opener?.focus()
    } finally {
      pickingInput.current = false
    }
  }

  async function exportDataset(datasetId: string, defaultName: string, format: 'csv' | 'xlsx' | 'parquet' = 'csv') {
    const savePath = await saveDialog({
      defaultPath: `${stripDataExtension(defaultName)}.${format}`,
      filters: [{ name: format.toUpperCase(), extensions: [format] }],
    })
    if (!savePath) return
    try {
      await workflowApi.exportDataset(datasetId, savePath)
      toast.success(`Exported to ${savePath.split(/[\\/]/).pop() ?? savePath}`)
    } catch (err) {
      toast.error(errorMessage(err))
    }
  }

  async function exportFindings(runId: string, stepId: string, defaultName: string) {
    const savePath = await saveDialog({
      defaultPath: `${stripDataExtension(defaultName)}-findings.csv`,
      filters: [{ name: 'CSV', extensions: ['csv'] }, { name: 'JSON lines', extensions: ['json'] }],
    })
    if (!savePath) return
    try {
      await workflowApi.exportFindings(runId, stepId, savePath)
      toast.success(`Exported findings to ${savePath.split(/[\\/]/).pop() ?? savePath}`)
    } catch (err) {
      toast.error(errorMessage(err))
    }
  }

  async function exportReadiness(runId: string) {
    try {
      const output = await saveDialog({ defaultPath: 'migration-readiness.html', filters: [{ name: 'HTML', extensions: ['html'] }] })
      if (!output) return
      await workflowApi.runReport(runId, output, true)
      toast.success('Saved shareable readiness report')
    } catch (err) { toast.error(errorMessage(err)) }
  }

  function focusRun() {
    document.querySelector<HTMLElement>('[data-next-action="run"]')?.focus()
  }

  function focusInputControl(referenceId?: string) {
    stepRail.reveal()
    // A hidden rail is on screen only from the next frame.
    requestAnimationFrame(() => {
      const control = inputControlsRef.current?.elements.namedItem(inputControlName(referenceId))
      if (control instanceof HTMLSelectElement) control.focus()
    })
  }

  // ── Derived display state ──────────────────────────────────────────────
  const findDataset = (id: string | null | undefined) => id ? datasets[id] ?? projectDatasets.find((d) => d.id === id) : undefined
  const currentInput = findDataset(primaryId)
  function draftAgainst(projectId: string, legacy: NonNullable<typeof currentInput>, replacement: NonNullable<typeof currentInput>): CompareDraft {
    return { legacy, replacement, cancel: async () => {}, save: async (keys, fields) => {
      const comparison = await createComparison(projectId, legacy, replacement, keys, fields)
      acceptWorkflow(comparison)
      openTab({ id: comparison.id, resourceId: comparison.id, type: 'workflow', title: comparison.name })
    } }
  }
  const displayDatasetId = view.datasetId
  // A fix applied from this view lands at the cursor, where its preview reads the input; name that step for the user.
  const applyIndex = insertionIndex(steps, cursor)
  const applyPrevious = applyIndex > 0 ? [...steps].sort((a, b) => a.position - b.position)[applyIndex - 1] : undefined
  const applyNote = applyPrevious ? `Applies after step ${applyIndex}: ${applyPrevious.name}.` : null
  const shownDataset = displayDatasetId ? datasets[displayDatasetId] ?? null : null
  const enabledSteps = steps.filter((s) => s.enabled).length
  const missingReference = referenceIds.some((id) => !inputs.references[id])
  const runDisabledReason = !primaryId
    ? 'Select an input first'
    : missingReference ? 'Select a dataset for every reference input' : null
  // A compare step's output is its findings table, which Compare reads better than Profile.
  const sortedEnabled = [...steps].sort((a, b) => a.position - b.position).filter((s) => s.enabled)
  const shownStep = cursor.kind === 'through' ? steps.find((s) => s.id === cursor.stepId)
    : cursor.kind === 'end' ? sortedEnabled[sortedEnabled.length - 1] : undefined
  const showsFindings = shownStep?.config.op === 'compare'
  const cursorLabel = mode === 'transform' && activeStep
    ? describeCursor({ kind: 'before', stepId: activeStep.id }, steps).replace(/^Before step/, 'Input to step')
    : describeCursor(cursor, steps)

  const columnFor = (pick: { datasetId: string; name: string } | null) => pick && pick.datasetId === displayDatasetId ? pick.name : null
  const selectedColumn = columnFor(focusedColumn) ?? columnFor(inspectedColumn)

  function openStepDraft(at: StepCursor, preset?: StepTarget) {
    const opener = document.activeElement as HTMLElement | null
    guard(() => {
      draftOpener.current = opener
      const next = { id: ++draftSequence.current, context: inputContext, recipe: { version: wf.version, fingerprint: wf.recipeSha256 },
        tabId: useTabStore.getState().activeTabId, cursor: at, focusedColumn: selectedColumn, preset }
      draftRef.current = next
      setDraft(next)
    })
  }

  function assertCurrentDraft(candidate: StepDraft) {
    if (draftRef.current !== candidate || shortcutRef.current.draft !== candidate ||
        !matchesDraftRecipe(useWorkflowStore.getState().byId[workflowId], candidate.recipe) ||
        useTabStore.getState().activeTabId !== candidate.tabId) {
      throw new Error('The recipe or input changed. Open a new draft to preview it again.')
    }
  }

  function finishDraft(candidate: StepDraft, created: WorkflowStep) {
    if (draftRef.current !== candidate || useTabStore.getState().activeTabId !== candidate.tabId) return
    closeDraft()
    setActiveStep(created)
    setCursor({ kind: 'through', stepId: created.id })
    setMode('grid')
    toast.success('Step saved.')
    focusStepWhenShown(created.id)
  }

  async function saveDraft<T>(candidate: StepDraft, save: () => Promise<T>) {
    assertCurrentDraft(candidate)
    if (confirmingDraft.current) throw new Error('A step is already being saved.')
    confirmingDraft.current = candidate
    try {
      return await save()
    } catch (err) {
      if (draftRef.current === candidate && err instanceof ApiError && err.status === 409) {
        toast.error(errorMessage(err))
        await loadWorkflow(workflowId)
        if (draftRef.current === candidate) closeDraft()
      } else if (draftRef.current === candidate && shortcutRef.current.draft !== candidate) closeDraft()
      throw err
    } finally {
      confirmingDraft.current = null
    }
  }

  async function confirmDraft(candidate: StepDraft, { config, name }: Partial<WorkflowStep>) {
    if (!config?.op) throw new Error('Choose an operation first.')
    const created = await saveDraft(candidate, () => createStep({ name: name ?? describeConfig(config), config }, insertionIndex(steps, candidate.cursor), candidate.recipe))
    finishDraft(candidate, created)
    preselectReference(config)
  }

  // Saving a named join or union starts its reference input with the file it was
  // previewed against, without replacing one already chosen.
  function preselectReference(config: WorkflowStep['config'] | undefined) {
    const found = previewedReference(config)
    if (found && !inputs.references[found.input] && projectDatasets.some((d) => d.id === found.datasetId)) {
      inputs.setReference(found.input, found.datasetId)
    }
  }

  const statusUnknown = trackingUnknown(trackingKind)
  const trackingStatus = runLocked ? <RunTracking kind={trackingKind} hasRun={Boolean(knownId)} cancelling={cancelling} checking={checking}
    notice={cancelNotice === 'stillActive' && (trackingKind === 'progress' || trackingKind === 'slow') ? 'Couldn’t cancel. The run is still in progress.' : null}
    onCheck={retryStatus} onCancel={() => void cancelRun()} onOpenRuns={() => setInspector('runs')}
    onRestart={() => void confirmRestart().catch((err: unknown) => toast.error(errorMessage(err)))}
    onDismiss={() => { dismissMissing(); document.querySelector<HTMLElement>('[data-next-action="run"]')?.focus() }} /> : null

  paletteRef.current = () => {
    const shownColumns = shownDataset?.columns.map((column) => column.name) ?? []
    return workflowCommands({
      runDisabledReason: busy ? (statusUnknown ? 'Run status is unknown' : 'A run is being checked or is in progress') : runDisabledReason,
      run: () => void handleRunRef.current(),
      showData: () => showView('grid'),
      showProfile: () => showView('profile'),
      showCompare: compareStepIds.length ? showCompare : undefined,
      showInput: () => showCursor({ kind: 'input' }),
      showResult: () => showCursor({ kind: 'end' }),
      columns: shownColumns,
      focusedColumn: selectedColumn,
      goToColumn: (column) => guard(() => {
        setMode('grid')
        if (displayDatasetId) inspectColumn(displayDatasetId, column)
      }),
      draftStep: (target) => openStepDraft(cursor, target),
    })
  }

  // Editing is reached from the selected step, not a view tab of its own.
  const activeStepNumber = activeStep ? [...steps].sort((a, b) => a.position - b.position).findIndex((s) => s.id === activeStep.id) + 1 : 0
  const stepAction = mode === 'transform' ? (
    <button type="button" className="btn-ghost flex-none gap-1 px-2 py-0.5 text-xs" onClick={() => guard(() => setMode('grid'))}
      title="Close the step editor and show the data (Esc)">
      <Check size={12} aria-hidden /> Done
    </button>
  ) : activeStep && mode !== 'binding' && cursor.kind === 'through' ? (
    <button type="button" className="btn-ghost flex-none gap-1 px-2 py-0.5 text-xs" onClick={() => selectStep(activeStep)}
      title="Edit the selected step">
      <Pencil size={12} aria-hidden /> Edit step {activeStepNumber}
    </button>
  ) : null

  /** Names the snapshot Profile shows: the point in the workflow and the input file. */
  function evidenceLabel(): string {
    const file = currentInput ? inputFileName(currentInput) : 'selected input'
    if (cursor.kind === 'input') return `Input: ${file}`
    if (cursor.kind === 'end') return `Preview of all steps · ${file}`
    const number = [...steps].sort((a, b) => a.position - b.position).findIndex((s) => s.id === cursor.stepId) + 1
    return `After step ${number}: ${shownStep?.name ?? ''} · ${file}`
  }

  // ── Centre ─────────────────────────────────────────────────────────────
  function renderCentre() {
    if (currentDraft && primaryId) {
      // A workflow with no steps arrives without the list.
      return <StepCreationPane key={currentDraft.id} workflow={wf.steps ? wf : { ...wf, steps }} primaryId={primaryId} references={referenceMap}
        projectDatasets={projectDatasets} findDataset={findDataset} cursor={currentDraft.cursor}
        index={insertionIndex(steps, currentDraft.cursor)} focusedColumn={currentDraft.focusedColumn} preset={currentDraft.preset}
        onCancel={cancelDraft} onUpdateStep={(patch) => confirmDraft(currentDraft, patch)}
        saveDraftReplacement={(referenceId, config) => saveDraft(currentDraft, () => workflowApi.saveReplacement(workflowId, referenceId, config, currentDraft.recipe))}
        onReplacementSaved={(updated, inputName, referenceId) => {
          acceptWorkflow(updated)
          inputs.setReference(inputName, referenceId)
          const created = updated.steps.find((step) => !steps.some((s) => s.id === step.id))
          if (created) finishDraft(currentDraft, created)
        }} />
    }
    if (mode === 'binding' && activeBinding) {
      const reviewDataset = findDataset(activeBinding.datasetId)
      return (
        <BindingReview
          key={activeBinding.contractId}
          inputLabel={referenceIds.length > 0 ? inputName(wf, activeBinding.contractId, reviewDataset?.name) : undefined}
          binding={activeBinding}
          datasetName={reviewDataset?.name}
          availableColumns={reviewDataset?.columns.map((column) => column.name)}
          busy={bindingBusy} runLocked={runLocked}
          onUpdateMapping={updateReviewMapping}
          onConfirm={handleBindingConfirm}
          onChooseInput={() => {
            cancelReview()
            setMode('grid')
            focusInputControl(reviewReferenceId)
          }}
          onCancel={() => {
            cancelReview()
            setMode('grid')
            toast.info('Column review cancelled; the run did not start.')
            requestAnimationFrame(focusRun)
          }}
        />
      )
    }
    if (!primaryId) {
      return (
        <WorkflowInputChooser restored={inputs.restored} datasets={projectDatasets}
          onImport={() => void importInputFile()} onSelect={inputs.setPrimary} />
      )
    }
    if (mode === 'compare' && investigationContextValid && activeStep) {
      const compareOriginFinding = replaceDefaultEvidence ? null : originFinding
      const compareOriginRunId = replaceDefaultEvidence ? null : originRunId
      return <CompareView key={`${compareRun?.id ?? 'unrun'}:${activeStep.id}`} run={compareRun} step={activeStep} steps={steps}
        newerRun={newerRun}
        originFinding={compareOriginFinding}
        originRunId={compareOriginRunId ?? undefined}
        recipeChanged={Boolean(compareRun && ranEarlierRecipe(compareRun, wf.recipeSha256))}
        focusSummary={focusSummary}
        onSummaryFocused={summaryFocused}
        onEditField={(_, finding) => {
          if (finding && compareRun) investigation.requestRerun(finding, compareRun.id, activeStep.id)
          setMode('transform')
        }}
        onEditKey={(finding) => {
          if (finding && compareRun) investigation.requestRerun(finding, compareRun.id, activeStep.id)
          setMode('transform')
        }}
        onGoToStep={(stepId, finding) => {
          const target = steps.find((candidate) => candidate.id === stepId)
          if (!target) return
          guard(() => {
            if (finding && compareRun) investigation.requestRerun(finding, compareRun.id, activeStep.id)
            setActiveStep(target)
            setCursor({ kind: 'through', stepId: target.id })
            setMode('transform')
                })
        }}
        onOpenRunDetails={() => setInspector('runs')}
        onExportFindings={compareRun ? () => void exportFindings(compareRun.id, activeStep.id, wf.name) : undefined}
        onExportReadiness={compareRun ? () => void exportReadiness(compareRun.id) : undefined}
        onRunComparison={(trigger) => {
          if (compareOriginFinding && compareOriginRunId) investigation.requestRerun(compareOriginFinding, compareOriginRunId, activeStep.id)
          void handleRunRef.current(() => {
            if (document.activeElement === trigger) {
              inlineCompareFocus.current = { trigger, inputContext, stepId: activeStep.id, terminalRunId: null }
            }
          })
        }}
        busy={busy} trackingStatus={trackingStatus} trackingKind={trackingKind} />
    }
    const bar = mode === 'transform' ? stepInput : view
    const barDataset = bar.datasetId ? datasets[bar.datasetId] ?? null : null
    let body: React.ReactNode = null
    if (mode === 'transform' && activeStep) {
      body = (
        <StepEditorPane
          key={activeStep.id}
          workflow={wf}
          step={activeStep}
          stepInput={stepInput}
          primaryId={primaryId}
          references={referenceMap}
          projectDatasets={projectDatasets}
          findDataset={findDataset}
          onUpdateStep={async (patch) => {
            await updateStep(workflowId, activeStep.id, patch)
            setActiveStep((current) => current?.id === activeStep.id ? { ...current, ...patch } : current)
            preselectReference(patch.config)
          }}
          onSpecChange={(spec) => { pendingSpecRef.current = spec }}
          onDirtyChange={onDirtyChange}
          onReplacementSaved={(updated, inputName, referenceId) => {
            acceptWorkflow(updated)
            inputs.setReference(inputName, referenceId)
            const saved = updated.steps.find((s) => s.id === activeStep.id)
            setActiveStep(saved ?? null)
            setCursor(saved ? { kind: 'through', stepId: saved.id } : { kind: 'end' })
            setMode('grid')
            toast.success('Replacement step saved')
          }}
          onCancel={() => showCursor({ kind: 'end' })}
        />
      )
    } else if (!displayDatasetId) {
      body = <CentreMessage loading={view.loading} error={view.error} />
    } else if (mode === 'profile' && showsFindings) {
      body = (
        <div className="flex h-full items-center justify-center p-6">
          <div className="max-w-sm space-y-2 text-center text-sm text-gray-400">
            <p>This point shows the comparison's findings. Compare groups them by key and field.</p>
            <button type="button" className="btn-primary text-xs" onClick={showCompare}>Open Compare</button>
          </div>
        </div>
      )
    } else if (mode === 'profile') {
      const opened = evidence.rows
      body = (
        <div className="flex h-full flex-col">
          <div role="status" className="flex-none">
            {evidence.changed && <div className="flex flex-wrap items-baseline gap-x-2 border-b border-surface-border px-4 py-1 text-xs">
              <h2 ref={evidence.noticeRef} tabIndex={-1} className="rounded px-1 font-semibold text-gray-100 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand">Profile</h2>
              <p className="text-gray-300">The data changed. Open the rows again from Profile.</p>
            </div>}
          </div>
          <div className="relative min-h-0 flex-1">
            {/* Hidden rather than unmounted: Back returns to the same scroll position and button. */}
            <div className={`h-full ${opened ? 'invisible' : ''}`}>
              <ProfileView datasetId={displayDatasetId} onNavigateToTransform={handleApplyFix} applyLabel="Apply step" applyNote={applyNote}
                onViewAffectedRows={view.settled ? (issue) => evidence.open(issue, evidenceLabel()) : undefined} />
            </div>
            {opened && shownDataset && <div className="absolute inset-0">
              <AffectedRowsView key={opened.key} datasetId={displayDatasetId} datasetName={shownDataset.name} columns={shownDataset.columns}
                issue={opened.issue} sourceLabel={opened.label} goneText="These rows are no longer available. Run again." onBack={evidence.back} />
            </div>}
          </div>
        </div>
      )
    } else {
      body = <GridView datasetId={displayDatasetId} compact toolbarSlot={gridToolsSlot}
        exportHeading={describeCursor(cursor, steps)} onExport={view.result?.failedCheck ? undefined : (format) => void exportDataset(displayDatasetId, wf.name, format)} onApplyFix={handleApplyFix} applyLabel="Apply step" applyNote={applyNote} onMakeSteps={insertStepsAtCursor} onOpenProfile={() => showView('profile')} />
    }
    return (
      <div className="flex h-full min-h-0 flex-col">
        <CursorBar
          label={cursorLabel}
          cursor={mode === 'transform' ? stepCursor : cursor}
          dataset={barDataset}
          result={bar.result}
          loading={bar.loading}
          error={bar.error}
          onShowInput={() => showCursor({ kind: 'input' })}
          onShowResult={() => showCursor({ kind: 'end' })}
          toolsRef={setGridToolsSlot}
          stepAction={stepAction}
          actions={displayDatasetId && barDataset && mode === 'grid' && <>
            {currentInput && wf.projectId && compareStepIds.length === 0 &&
              <button type="button" className="btn-ghost text-xs" onClick={() => setCompareSetupOpen(true)}
                title={`Compare ${currentInput.name} with another export`}>Compare with…</button>}
            <ScanDraft key={`scan-${displayDatasetId}`} datasetId={displayDatasetId} existing={existingStepKeys} onAdd={insertStepsAtCursor} />
          </>}
        />
        {bar.result?.failedCheck && <p role="status" className="flex-none border-b border-surface-border px-4 py-1 text-xs text-warning">
          ⚠ Rule “{bar.result.failedCheck.stepName}” fails on this data. A run stops there and publishes nothing{mode === 'grid' ? ', so this view cannot be exported' : ''}.
        </p>}
        <div className="min-h-0 flex-1 overflow-auto">{body}</div>
      </div>
    )
  }

  const nextFileShown = finished || hadFinished
  const publishRowShown = Boolean(run) && trackingKind === 'terminal' && !onCompare
  const nextFile = nextFileShown && <NextFileButton busy={busy} describedBy={trackingStatus ? RUN_TRACKING_DESCRIPTION_ID : undefined}
    onChoose={() => void importInputFile()} />
  const selectedNewFile = newFile && newFile.datasetId === primaryId && !Object.values(run?.inputFiles ?? {}).includes(newFile.datasetId)
    ? newFile.name : null
  // The row repeats what the rail says, because the rail can be hidden.
  const rowNote = nextFileShown ? nextFileNote(selectedNewFile, openFailure) : null

  const left = (
    <div className="flex h-full flex-col">
      {checklist.visible && <SampleChecklist done={checklist.done} onDismiss={() => checklist.setDismissed(true)} />}
      <InputsSection
        controlsRef={inputControlsRef}
        primaryId={primaryId}
        references={inputs.references}
        referenceIds={referenceIds}
        projectDatasets={projectDatasets}
        loadedDatasets={datasets}
        disabled={busy}
        selected={cursor.kind === 'input' && mode !== 'transform'}
        onShowInput={() => showCursor({ kind: 'input' })}
        onSelectPrimary={(id) => inputs.setPrimary(id || null)}
        onSelectReference={inputs.setReference}
        onImport={(ref) => void importInputFile(ref)}
        notice={<>
          <div role="status">
            {newFile && newFile.datasetId === primaryId && !Object.values(run?.inputFiles ?? {}).includes(newFile.datasetId) && (
              <p className="mt-1.5 text-xs text-gray-200 [overflow-wrap:anywhere]">{newFile.name} is selected. Not run yet.</p>
            )}
          </div>
          {/* One alert: the row under the run bar carries it when it is shown. */}
          {openFailure && !nextFileShown && <ImportFailure {...openFailure} />}
        </>}
      />
      {pendingNav && (
        <UnsavedChangesNotice
          onSave={async () => {
            if (pendingSpecRef.current && activeStep) {
              const { op, params: pending } = pendingSpecRef.current
              if (needsJoinChoice(op, pending?.how, activeStep.config)) {
                toast.error('Choose what happens to rows without a match.')
                return
              }
              try {
                const config = { ...pendingSpecRef.current }
                await updateStep(workflowId, activeStep.id, { config })
                preselectReference(config)
              } catch (err) {
                toast.error(errorMessage(err))
                return
              }
            }
            leaveStep(pendingNav)
          }}
          onDiscard={() => leaveStep(pendingNav)}
          onKeepEditing={() => setPendingNav(null)}
        />
      )}
      <StepStack
        steps={steps}
        activeStepId={mode === 'transform' || cursor.kind === 'through' ? activeStep?.id ?? null : null}
        metrics={stepMetrics}
        compareRun={investigationContextValid ? compareResult : null}
        onOpenFindings={onCompare ? undefined : openFindings}
        onSelect={selectStep}
        onAdd={primaryId ? () => openStepDraft({ kind: 'end' }) : undefined}
        onRemove={(id) => guard(() => mutate(removeStepWithUndo(id)))}
        onReorder={(id, dir) => {
          const sorted = [...steps].sort((a, b) => a.position - b.position)
          const idx = sorted.findIndex((s) => s.id === id)
          const swapIdx = dir === 'up' ? idx - 1 : idx + 1
          if (swapIdx < 0 || swapIdx >= sorted.length) return
          guard(() => mutate(reorderStep(workflowId, id, sorted[swapIdx].position)))
        }}
        onMove={(id, index) => guard(() => mutate(reorderStep(workflowId, id, index)))}
        onInsertAfter={primaryId ? (id) => openStepDraft({ kind: 'through', stepId: id }) : undefined}
        onToggle={(id, enabled) => guard(() => {
          const step = steps.find((candidate) => candidate.id === id)
          if (step) setPendingToggle({ id, name: step.name, enabled })
        })}
        onRename={(stepId, name) => mutate(updateStep(workflowId, stepId, { name }))}
      />
      <div className="space-y-2 px-3 pb-3">
        <ResultButton
          selected={cursor.kind === 'end' && mode !== 'transform'}
          disabled={!primaryId}
          rowCount={cursor.kind === 'end' && shownDataset ? shownDataset.rowCount : null}
          enabledSteps={enabledSteps}
          onClick={() => showCursor({ kind: 'end' })}
        />
      </div>
    </div>
  )

  const projectId = wf.projectId
  // "Compare with…" compares the workflow's input (a saved dataset), from any point.
  const compareLegacy = currentInput
  return (
    <>
    <CheckRowsDialog workflowId={workflowId} />
    {compareSetupOpen && compareLegacy && projectId && <CompareSetup onClose={() => setCompareSetupOpen(false)}
      existing={{ legacy: compareLegacy, choices: projectDatasets.filter((dataset) => dataset.id !== compareLegacy.id),
        useDataset: async (id) => draftAgainst(projectId, compareLegacy, await loadDataset(id)) }}
      onPrepare={async (_, path) => {
        const replacement = await importFile(path, projectId)
        addProjectDataset(replacement)
        return draftAgainst(projectId, compareLegacy, replacement)
      }} />}
    {inputImport && (
      <FileImportOptions key={inputImport.path} path={inputImport.path}
        initial={datasets[(inputImport.referenceId ? inputs.references[inputImport.referenceId] : primaryId) ?? '']?.source?.import}
        failureText={inputImport.referenceId ? undefined : openFailureText(inputImport.path)}
        onClose={() => setInputImport(null)} onImport={async (source) => {
          const dataset = await importSource(source, wf.projectId)
          if (!inputImport.referenceId) return selectNewFile(dataset)
          addProjectDataset(dataset)
          inputs.setReference(inputImport.referenceId, dataset.id)
          toast.success(`Imported "${dataset.name}"`)
        }} />
    )}
    {pendingToggle && (
      <StepTogglePreview workflowId={workflowId} datasetId={primaryId} references={referenceMap} step={pendingToggle}
        onCancel={() => setPendingToggle(null)}
        onApply={async () => {
          await updateStep(workflowId, pendingToggle.id, { enabled: pendingToggle.enabled })
          setPendingToggle(null)
        }} />
    )}
    <Layout
      topBar={<WorkflowToolbar name={wf.name} mode={mode} inspector={inspector}
        stepsHidden={stepRail.hidden} onToggleSteps={stepRail.toggle}
        running={runLocked} statusUnknown={statusUnknown} bindingBusy={bindingBusy} runDisabledReason={runDisabledReason}
        onRename={handleSaveName} onShowView={showView} onShowCompare={compareStepIds.length ? showCompare : undefined}
        onInspectorChange={setInspector} onRun={() => void handleRunRef.current()} />}
      // The unsaved-changes question lives in the rail, so it shows the rail while it waits.
      left={stepRail.hidden && !pendingNav ? undefined : left}
      center={<div className="relative h-full min-h-0">
        {/* Hidden rather than unmounted: Back returns to the same view. */}
        <div className={`h-full ${outputRows.opened ? 'invisible' : ''}`}>{renderCentre()}</div>
        {outputRows.opened && <div className="absolute inset-0"><OutputRows opened={outputRows.opened} onBack={outputRows.back} /></div>}
      </div>}
      right={inspector && <div ref={inspectorRef} className="contents"><WorkflowInspector inspector={inspector} workflow={wf}
        primary={findDataset(primaryId)} referenceIds={referenceIds}
        references={referenceIds.map((id) => [id, findDataset(inputs.references[id])] as const)}
        run={investigationContextValid ? (selectedCompareRun ?? run ?? blockedRun ?? lastRun) : null} trackedRun={run} logs={runLogs} acceptWorkflow={acceptWorkflow}
        onOpenDataset={(id, title) => openTab({ id, type: 'dataset', resourceId: id, title })}
        onExportDataset={(id) => void exportDataset(id, `${stripDataExtension(wf.name)}-output`)}
        onAutomatedRun={onAutomatedRun} onCopied={() => mark('headless')} onClose={() => {
          // The Close button goes with the panel; focus returns to the button that opens it.
          document.querySelector<HTMLElement>(`[data-panel-toggle="${inspector}"]`)?.focus()
          setInspector(null)
        }}
        compareStepIds={compareStepIds} onOpenFindings={(selectedRun, stepId) => openFindings(selectedRun, stepId, true)} runLocked={busy} onReplay={replayRun}
        publishOutput={<PublishOutput publish={publish} />} /></div>}
      rightPanelKey="workflow-inspector-width"
      onRightCovers={() => setInspector(null)}
      bottomAuto
      // Compare has the same tracking actions in its summary, not in a second live region.
      bottom={((!onCompare && (trackingStatus || (run && trackingKind === 'terminal'))) || (runError && !run && !runLocked) || nextFileShown) ? <>
        {!onCompare && trackingStatus && <div className="border-t border-surface-border bg-surface-raised/80 px-4 py-2">{trackingStatus}</div>}
        {runError && !run && !runLocked && (
          <div className="flex min-h-10 items-center gap-2 border-t border-danger/30 bg-danger/10 px-4 text-xs text-danger" role="alert">
            <ErrorText raw={runError} truncate />
            <button type="button" className="icon-btn ml-auto h-6 w-6" onClick={dismissRunError} aria-label="Dismiss"><X size={12} aria-hidden /></button>
          </div>
        )}
        {run && trackingKind === 'terminal' && !onCompare && <RunBar run={run} inputLabel={runInputLabel(run, findDataset)} // A rename alters the recipe text but not what a run produces.
          recipeChanged={!(publish.state?.runId === run.id && (publish.state.state === 'ready' || publish.state.state === 'published')) && ranEarlierRecipe(run, wf.recipeSha256)} compareStepIds={compareStepIds} onOpenFindings={(stepId) => openFindings(run, stepId)} onOpenDetails={() => setInspector('runs')} />}
        {run?.status === 'succeeded' && trackingKind === 'terminal' && !onCompare &&
          <StillInOutput key={run.id} runId={run.id} onOpen={outputRows.open} />}
        {(publishRowShown || nextFileShown) && <div className="border-t border-surface-border bg-surface-raised/80 px-4 py-1">
          {publishRowShown
            ? <PublishOutput publish={publish} compact action={nextFile} note={rowNote} />
            : <div className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1 text-xs">{nextFile}{rowNote}</div>}
        </div>}
      </> : null}
    />
    <p role="status" className="sr-only">{publish.state && publishStatusText(publish)}{publish.failure && ` ${publish.failure.message}`}{stepRail.hidden && selectedNewFile && ` ${selectedNewFile} is selected. Not run yet.`}</p>
    </>
  )
}

/** A person-facing name for an input contract: its name, else its dataset's, never a bare ID. */
export function inputName(workflow: { inputContracts: { id: string; name: string }[] }, contractId: string, datasetName?: string): string {
  const contract = workflow.inputContracts.find((candidate) => candidate.id === contractId)
  if (contract?.name && contract.name !== contractId) return contract.name
  if (datasetName) return datasetName
  return contractId === workflow.inputContracts[0]?.id ? 'primary input' : contract?.name || contractId
}

/** Per-step metrics of a run, keyed by step ID. */
export function hasPersistedCompareEvidence(run: Run | null, compareStepIds: string[]): boolean {
  return compareStepIds.some((stepId) => hasCompareEvidence(run, stepId))
}

function useMemoMetrics(run: Run | null): Record<string, StepMetrics> | undefined {
  return useMemo(() => {
    if (!run?.stepMetrics) return undefined
    return Object.fromEntries(run.stepMetrics.map((m) => [m.stepId, m]))
  }, [run])
}

import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { open as openDialog, save as saveDialog } from '@tauri-apps/plugin-dialog'
import clsx from 'clsx'
import { useShallow } from 'zustand/react/shallow'
import {
  Activity,
  BarChart3,
  ChevronDown,
  Database,
  Download,
  FileCode2,
  FileDown,
  FlagTriangleRight,
  FolderInput,
  History,
  Loader2,
  Pencil,
  Play,
  ScrollText,
  Settings2,
  Table2,
  Upload,
  X,
} from 'lucide-react'
import { FileImportOptions, supportsImportPreview } from '../components/FileImportOptions'
import { Layout } from '../components/Layout'
import { StepStack } from '../components/StepStack'
import { ProfileView } from './ProfileView'
import { TransformView } from './TransformView'
import { GridView } from './GridView'
import { ChartView } from './ChartView'
import { BindingReview } from '../components/BindingReview'
import { ContractEditor } from '../components/ContractEditor'
import { useWorkflowStore } from '../store/workflowStore'
import { useDatasetStore } from '../store/datasetStore'
import { useProjectStore } from '../store/projectStore'
import { useRunStore } from '../store/runStore'
import { useTabStore } from '../store/tabStore'
import { useRunStream } from '../hooks/useRunStream'
import { describeCursor, useStepCursor } from '../hooks/useStepCursor'
import { workflowApi } from '../api/workflow'
import { checkRunInputs, referenceInputIds } from './workflow/runInputs'
import { useWorkflowInputs } from './workflow/useWorkflowInputs'
import { InputsSection } from './workflow/InputsSection'
import { CursorBar } from './workflow/CursorBar'
import { RunBar, emptiedValues, formatDuration } from './workflow/RunBar'
import { RunsPanel } from './workflow/RunsPanel'
import { RecipePanel } from './workflow/RecipePanel'
import { CleanupPresets } from './workflow/CleanupPresets'
import { CorrectionsEditor } from './workflow/CorrectionsEditor'
import { SnapshotReport } from '../components/SnapshotReport'
import { AutomationPanel } from './workflow/AutomationPanel'
import { StepTogglePreview } from './workflow/StepTogglePreview'
import { SampleChecklist } from './workflow/SampleChecklist'
import { useSampleChecklist } from './workflow/sampleChecklist'
import { useToast } from '../components/ToastProvider'
import type { InputBinding, Run, StepCursor, StepMetrics, TransformSpec, WorkflowStep } from '../types'

type ViewMode = 'grid' | 'profile' | 'chart'
type PanelMode = ViewMode | 'transform' | 'binding'
type Inspector = 'contract' | 'runs' | 'automate' | 'recipe'

interface Props {
  workflowId: string
}

const VIEW_TABS: ReadonlyArray<{ mode: ViewMode; label: string; Icon: typeof Table2 }> = [
  { mode: 'grid', label: 'Data', Icon: Table2 },
  { mode: 'profile', label: 'Profile', Icon: Activity },
  { mode: 'chart', label: 'Charts', Icon: BarChart3 },
]

const INSPECTORS: ReadonlyArray<{ id: Inspector; label: string; Icon: typeof Table2; title: string }> = [
  { id: 'contract', label: 'Contract', Icon: ScrollText, title: 'Columns, types and aliases expected from each input' },
  { id: 'runs', label: 'Runs', Icon: History, title: 'Latest run details and run history' },
  { id: 'automate', label: 'Automate', Icon: FolderInput, title: 'Run new files from a folder automatically, or on a schedule' },
  { id: 'recipe', label: 'Recipe', Icon: FileCode2, title: 'Export the YAML recipe and run it headless' },
]

/**
 * Workflow workbench. Left: the pipeline (inputs → steps → result).
 * Centre: the data at the selected point, or the step editor. Right: an
 * optional inspector (contract, runs, recipe). Bottom: the latest run.
 */
export function WorkflowView({ workflowId }: Props) {
  const { loadWorkflow, addStep, removeStep, reorderStep, updateStep, acceptWorkflow } = useWorkflowStore(useShallow(
    ({ loadWorkflow, addStep, removeStep, reorderStep, updateStep, acceptWorkflow }) => ({
      loadWorkflow, addStep, removeStep, reorderStep, updateStep, acceptWorkflow,
    }),
  ))
  const { loadDataset, importFile, importSource, datasets } = useDatasetStore()
  const [stepReport, setStepReport] = useState(false)
  const [inputImport, setInputImport] = useState<{ path: string; referenceId?: string } | null>(null)
  const { addProjectDataset, projectDatasets, activeProject } = useProjectStore()
  const { updateTabTitle, openTab, setDirty } = useTabStore()
  const { startRun, pollUntilDone, pruneRuns } = useRunStore()
  const toast = useToast()

  const workflow = useWorkflowStore((s) => s.byId[workflowId] ?? null)
  const steps = useMemo(() => workflow?.steps ?? [], [workflow])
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
  const [activeStep, setActiveStep] = useState<WorkflowStep | null>(null)
  const [cursor, setCursor] = useState<StepCursor>({ kind: 'input' })
  const [inspector, setInspector] = useState<Inspector | null>(null)
  const [pendingToggle, setPendingToggle] = useState<{ id: string; name: string; enabled: boolean } | null>(null)
  const [running, setRunning] = useState(false)
  const [run, setRun] = useState<Run | null>(null)
  const [lastRun, setLastRun] = useState<Run | null>(null)
  const [runError, setRunError] = useState<string | null>(null)
  const [pendingBindings, setPendingBindings] = useState<InputBinding[] | null>(null)
  const reviewIndex = pendingBindings?.findIndex((b) => b.status !== 'ready') ?? -1
  const activeBinding = pendingBindings?.[reviewIndex]
  const [bindingBusy, setBindingBusy] = useState(false)
  const [contractSelection, setContractSelection] = useState('')
  const [editingName, setEditingName] = useState(false)
  const [nameValue, setNameValue] = useState('')
  const [exportOpen, setExportOpen] = useState(false)
  const [dirty, setDirtyState] = useState(false)
  const [pendingNav, setPendingNav] = useState<(() => void) | null>(null)
  const pendingSpecRef = useRef<TransformSpec | null>(null)

  const inputContext = JSON.stringify([workflowId, primaryId, referencePairs])
  const inputContextRef = useRef(inputContext)
  inputContextRef.current = inputContext

  // Only compute what is on screen: the step editor shows the step's input instead.
  const view = useStepCursor(workflowId, steps, mode === 'transform' ? null : primaryId, referenceMap, cursor)
  const stepCursor: StepCursor = mode !== 'transform' ? { kind: 'input' }
    : activeStep ? { kind: 'before', stepId: activeStep.id } : { kind: 'end' }
  const stepInput = useStepCursor(workflowId, steps, mode === 'transform' ? primaryId : null, referenceMap, stepCursor)
  const runStream = useRunStream(run?.id ?? null)
  const checklist = useSampleChecklist(activeProject?.id, activeProject?.sample === 'orders')

  // ── Loading and resets ─────────────────────────────────────────────────
  useEffect(() => { loadWorkflow(workflowId) }, [workflowId, loadWorkflow])
  const savedName = workflow?.name
  useEffect(() => { if (savedName !== undefined) setNameValue(savedName) }, [savedName])
  // Bumped after automated runs (watched folder / schedule).
  const [runsVersion, setRunsVersion] = useState(0)
  const onAutomatedRun = useCallback(() => {
    setRunsVersion((v) => v + 1)
    loadWorkflow(workflowId)
  }, [workflowId, loadWorkflow])
  useEffect(() => {
    let current = true
    workflowApi.listRuns(workflowId)
      .then((runs) => { if (current) setLastRun(runs.find((r) => r.status === 'succeeded') ?? null) })
      .catch(() => {})
    return () => { current = false }
  }, [workflowId, runsVersion])
  useEffect(() => {
    setPendingBindings(null)
    setMode((current) => current === 'binding' ? 'grid' : current)
    setRunError(null)
  }, [inputContext])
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
  const { mark } = checklist
  useEffect(() => { if (mode === 'profile') mark('profile') }, [mode, mark])
  useEffect(() => {
    const latest = run ?? lastRun
    if (inspector === 'runs' && latest?.previousRunId) mark('drift')
  }, [inspector, run, lastRun, mark])

  // ── Unsaved step edits ─────────────────────────────────────────────────
  const onDirtyChange = useCallback((value: boolean) => setDirtyState(value), [])
  const guard = useCallback((action: () => void) => {
    if (dirty) setPendingNav(() => action)
    else action()
  }, [dirty])

  // ── Keyboard shortcuts ─────────────────────────────────────────────────
  const handleRunRef = useRef<() => Promise<void>>(() => Promise.resolve())
  const shortcutRef = useRef({ busy: false, primaryId, mode, guard })
  shortcutRef.current = { busy: running || bindingBusy, primaryId, mode, guard }
  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      const ctrl = e.ctrlKey || e.metaKey
      const tag = (e.target as HTMLElement)?.tagName
      if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return
      const { busy, primaryId: input, mode: m, guard: g } = shortcutRef.current
      if (ctrl && e.key === 'Enter' && m !== 'transform' && m !== 'binding') {
        e.preventDefault()
        if (!busy && input) void handleRunRef.current()
      }
      const views: Record<string, ViewMode> = { 1: 'grid', 2: 'profile', 3: 'chart' }
      if (ctrl && views[e.key]) { e.preventDefault(); g(() => setMode(views[e.key])) }
      if (e.key === 'Escape' && m === 'transform') g(() => setMode('grid'))
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

  const stepMetrics = useMemoMetrics(run?.status === 'succeeded' ? run : lastRun)

  if (!workflow) {
    return (
      <div className="flex h-full items-center justify-center gap-2 text-sm text-gray-400">
        <Loader2 size={14} className="animate-spin" aria-hidden /> Loading workflow…
      </div>
    )
  }
  const wf = workflow

  // ── Running ────────────────────────────────────────────────────────────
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
        setCursor({ kind: 'end' })
        setActiveStep(null)
        setMode('grid')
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
      if (isCurrent()) setRunError(err instanceof Error ? err.message : String(err))
    } finally {
      setRunning(false)
    }
  }

  async function reviewOrRun(bindings: InputBinding[]) {
    if (bindings.some((b) => b.status !== 'ready')) {
      setPendingBindings(bindings)
      setMode('binding')
      return
    }
    setPendingBindings(null)
    setMode((m) => m === 'binding' ? 'grid' : m)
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
      if (inputContextRef.current === inputContext) setRunError(err instanceof Error ? err.message : String(err))
    } finally {
      setBindingBusy(false)
    }
  }
  handleRunRef.current = () => new Promise<void>((resolve) => guard(() => { void handleRun().then(resolve) }))

  async function handleBindingConfirm() {
    if (!pendingBindings || !activeBinding || bindingBusy || running) return
    setBindingBusy(true)
    setRunError(null)
    try {
      const reviewed = await workflowApi.bind(workflowId, activeBinding.datasetId, activeBinding.columnMappings, activeBinding.contractId)
      if (inputContextRef.current !== inputContext) return
      await reviewOrRun(pendingBindings.map((b, i) => i === reviewIndex ? reviewed : b))
    } catch (err) {
      if (inputContextRef.current === inputContext) setRunError(err instanceof Error ? err.message : String(err))
    } finally {
      setBindingBusy(false)
    }
  }

  // ── Editing ────────────────────────────────────────────────────────────
  async function handleSaveName() {
    setEditingName(false)
    const name = nameValue.trim()
    if (!name || name === wf.name) {
      setNameValue(wf.name)
      return
    }
    const updated = await workflowApi.update(wf.id, { name })
    acceptWorkflow(updated)
    updateTabTitle(wf.id, updated.name)
  }

  function selectStep(step: WorkflowStep) {
    guard(() => {
      setActiveStep(step)
      setCursor({ kind: 'through', stepId: step.id })
      setMode('transform')
      mark('step')
    })
  }

  function showCursor(next: StepCursor) {
    guard(() => {
      setCursor(next)
      if (next.kind === 'input' || next.kind === 'end') setActiveStep(null)
      setMode((m) => (m === 'transform' || m === 'binding') ? 'grid' : m)
    })
  }

  function showView(next: ViewMode) {
    guard(() => setMode(next))
  }

  async function addNewStep(step: Partial<WorkflowStep>) {
    const created = await addStep(workflowId, { type: 'transform', enabled: true, ...step })
    setActiveStep(created)
    setCursor({ kind: 'through', stepId: created.id })
    setMode('transform')
    return created
  }

  /**
   * Adds steps right after the point the data view shows (the start for the
   * input, the end for the result), in order, then shows their result.
   */
  async function insertStepsAtCursor(drafts: { name: string; config: Record<string, unknown> }[]) {
    if (drafts.length === 0) return
    const sorted = [...steps].sort((a, b) => a.position - b.position)
    let index = cursor.kind === 'input' ? 0
      : cursor.kind === 'end' ? sorted.length
      : sorted.findIndex((s) => s.id === cursor.stepId) + (cursor.kind === 'through' ? 1 : 0)
    let last: WorkflowStep | null = null
    for (const draft of drafts) {
      const created = await addStep(workflowId, { type: 'transform', enabled: true, ...draft })
      await reorderStep(workflowId, created.id, index)
      index++
      last = created
    }
    if (last) {
      setActiveStep(last)
      setCursor({ kind: 'through', stepId: last.id })
    }
    toast.success(`Added ${drafts.length} step${drafts.length === 1 ? '' : 's'}`)
  }

  /** From ProfileView "Apply fix": add a pre-configured step and open it. */
  async function handleApplyFix(spec: TransformSpec) {
    await addNewStep({
      name: `Fix: ${spec.op}${spec.column ? ` (${spec.column})` : ''}`,
      config: {
        column: spec.column,
        op: spec.op,
        ...(spec.params ? { params: spec.params } : {}),
        ...(spec.outputColumn ? { outputColumn: spec.outputColumn } : {}),
      },
    })
  }

  async function importInputFile(referenceId?: string) {
    try {
      const selected = await openDialog({
        multiple: false,
        filters: [{ name: 'Data files', extensions: ['csv', 'tsv', 'xlsx', 'json', 'parquet'] }],
      })
      if (typeof selected !== 'string') return
      if (supportsImportPreview(selected)) {
        setInputImport({ path: selected, referenceId })
        return
      }
      const dataset = await importFile(selected, wf.projectId)
      addProjectDataset(dataset)
      if (referenceId) inputs.setReference(referenceId, dataset.id)
      else inputs.setPrimary(dataset.id)
      toast.success(`Imported "${dataset.name}"`)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : String(err))
    }
  }

  async function exportDataset(datasetId: string, defaultName: string, format: 'csv' | 'xlsx' | 'parquet' = 'csv') {
    const savePath = await saveDialog({
      defaultPath: `${defaultName}.${format}`,
      filters: [{ name: format.toUpperCase(), extensions: [format] }],
    })
    if (!savePath) return
    try {
      await workflowApi.exportDataset(datasetId, savePath)
      toast.success(`Exported to ${savePath.split(/[\\/]/).pop() ?? savePath}`)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : String(err))
    }
  }

  // ── Derived display state ──────────────────────────────────────────────
  const displayDatasetId = view.datasetId
  const shownDataset = displayDatasetId ? datasets[displayDatasetId] ?? null : null
  const enabledSteps = steps.filter((s) => s.enabled).length
  const missingReference = referenceIds.some((id) => !inputs.references[id])
  const runDisabledReason = !primaryId
    ? 'Select an input first'
    : missingReference ? 'Select a dataset for every reference input' : null
  const cursorLabel = mode === 'transform' && activeStep
    ? describeCursor({ kind: 'before', stepId: activeStep.id }, steps).replace(/^Before step/, 'Input to step')
    : describeCursor(cursor, steps)

  // ── Centre ─────────────────────────────────────────────────────────────
  function renderCentre() {
    if (mode === 'binding' && activeBinding) {
      return (
        <BindingReview
          key={activeBinding.contractId}
          inputLabel={referenceIds.length > 0 ? activeBinding.contractId : undefined}
          binding={activeBinding}
          availableColumns={(datasets[activeBinding.datasetId] ?? projectDatasets.find((d) => d.id === activeBinding.datasetId))?.columns.map((column) => column.name)}
          busy={bindingBusy || running}
          onUpdateMapping={(expectedName, actualName) => {
            const updated = activeBinding.columnMappings.map((m) =>
              m.expectedName === expectedName ? { ...m, actualName, missing: actualName === '', typeMismatch: false, reason: 'manual' } : m,
            )
            // The backend recomputes all flags and collisions on confirmation.
            setPendingBindings((current) => current?.map((b, i) => i === reviewIndex ? { ...b, columnMappings: updated, status: 'needs_review', problems: [] } : b) ?? null)
          }}
          onConfirm={handleBindingConfirm}
          onCancel={() => {
            setPendingBindings(null)
            setMode('grid')
            toast.info('Column review cancelled; the run did not start.')
          }}
        />
      )
    }
    if (!primaryId) {
      return (
        <div className="flex h-full flex-col items-center justify-center gap-4 px-6 text-center">
          <div className="flex h-14 w-14 items-center justify-center rounded-xl border border-surface-border bg-surface-raised text-gray-400">
            <Upload size={26} aria-hidden />
          </div>
          <div>
            <p className="text-sm font-semibold text-gray-200">{inputs.restored ? 'Choose an input dataset' : 'Restoring inputs…'}</p>
            <p className="mt-1 max-w-sm text-xs text-gray-400">
              Preview steps on the selected data. To reuse the workflow, choose a different input and run it again.
            </p>
          </div>
          <button className="btn-primary text-xs" onClick={() => void importInputFile()}>
            <Upload size={14} aria-hidden /> Import file…
          </button>
          {projectDatasets.length > 0 && (
            <div className="w-full max-w-xs">
              <p className="mb-2 text-xs text-gray-400">or use a project dataset</p>
              <div className="flex max-h-48 flex-col gap-1 overflow-y-auto">
                {projectDatasets.map((d) => (
                  <button
                    key={d.id}
                    className="flex items-center gap-2 rounded border border-surface-border bg-surface px-3 py-2 text-left text-xs transition-colors hover:bg-surface-overlay"
                    onClick={() => inputs.setPrimary(d.id)}
                  >
                    <Database size={13} className="shrink-0 text-info" aria-hidden />
                    <span className="flex-1 truncate text-gray-200">{d.name}</span>
                    <span className="whitespace-nowrap tabular-nums text-gray-400">{d.rowCount.toLocaleString()} rows</span>
                  </button>
                ))}
              </div>
            </div>
          )}
        </div>
      )
    }
    const bar = mode === 'transform' ? stepInput : view
    const barDataset = bar.datasetId ? datasets[bar.datasetId] ?? null : null
    let body: React.ReactNode = null
    if (mode === 'transform' && (!activeStep || activeStep.config.op === 'apply_corrections')) {
      const input = barDataset ?? projectDatasets.find((d) => d.id === stepInput.datasetId)
      body = !stepInput.loading && input ? (
        <CorrectionsEditor
          key={activeStep?.id ?? 'quick-add-corrections'}
          workflow={wf}
          step={activeStep}
          primaryId={primaryId}
          input={input}
          references={referenceMap}
          projectDatasets={projectDatasets}
          onSave={(updated, inputName, referenceId) => {
            acceptWorkflow(updated)
            inputs.setReference(inputName, referenceId)
            const saved = activeStep ? updated.steps.find((s) => s.id === activeStep.id) : updated.steps[updated.steps.length - 1]
            setActiveStep(saved ?? null)
            setCursor(saved ? { kind: 'through', stepId: saved.id } : { kind: 'end' })
            setMode('grid')
            toast.success(activeStep ? 'Corrections step saved' : 'Configured corrections step added')
          }}
          onCancel={() => showCursor({ kind: 'end' })}
        />
      ) : <CentreMessage loading={stepInput.loading} error={stepInput.error} />
    } else if (mode === 'transform' && activeStep) {
      body = stepInput.datasetId ? (
        <TransformView
          key={activeStep.id}
          datasetId={stepInput.datasetId}
          step={activeStep}
          onUpdateStep={async (patch) => {
            await updateStep(workflowId, activeStep.id, patch)
            setActiveStep((current) => current?.id === activeStep.id ? { ...current, ...patch } : current)
          }}
          onSpecChange={(spec) => { pendingSpecRef.current = spec }}
          onDirtyChange={onDirtyChange}
        />
      ) : <CentreMessage loading={stepInput.loading} error={stepInput.error} />
    } else if (!displayDatasetId) {
      body = <CentreMessage loading={view.loading} error={view.error} />
    } else if (stepReport && mode === 'grid') {
      body = <SnapshotReport key={displayDatasetId} source={{ datasetId: displayDatasetId }} />
    } else if (mode === 'profile') {
      body = <ProfileView datasetId={displayDatasetId} onNavigateToTransform={handleApplyFix} />
    } else if (mode === 'chart') {
      body = <ChartView datasetId={displayDatasetId} />
    } else {
      body = <GridView datasetId={displayDatasetId} compact onApplyFix={handleApplyFix} onMakeSteps={insertStepsAtCursor} />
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
        />
        {displayDatasetId && barDataset && mode === 'grid' && (
          <div className="flex gap-2 border-b border-surface-border px-3 py-1">
            <CleanupPresets key={displayDatasetId} datasetId={displayDatasetId} columns={barDataset.columns} onAdd={insertStepsAtCursor} />
            <button type="button" className="btn-ghost text-xs" onClick={() => setStepReport(!stepReport)}>{stepReport ? 'Back to data' : 'Report on this snapshot'}</button>
          </div>
        )}
        <div className="min-h-0 flex-1 overflow-auto">{body}</div>
      </div>
    )
  }

  // ── Inspector ──────────────────────────────────────────────────────────
  function renderInspector() {
    if (!inspector) return null
    let content: React.ReactNode = null
    if (inspector === 'contract') {
      const contracts = wf.inputContracts ?? []
      const contract = contracts.find((input) => input.id === contractSelection)
        ?? contracts.find((input) => !referenceIds.includes(input.id)) ?? contracts[0]
      content = !contract ? (
        <p className="p-3 text-xs text-gray-400">
          No input contract yet. The first run captures it from the selected input; then you can add aliases and
          drift settings here.
        </p>
      ) : (
        <div className="space-y-3 p-3">
          {contracts.length > 1 && (
            <label className="block space-y-1 text-xs text-gray-300">
              <span>Input</span>
              <select className="field-input" value={contract.id} onChange={(e) => setContractSelection(e.target.value)}>
                {contracts.map((input) => <option key={input.id} value={input.id}>{input.id}</option>)}
              </select>
            </label>
          )}
          <ContractEditor
            key={`${wf.id}:${wf.version}:${contract.id}`}
            contract={contract}
            onSave={async (schema) => {
              const updated = await workflowApi.updateContractSchema(wf.id, contract.id, schema)
              acceptWorkflow(updated)
              toast.success('Input contract saved')
            }}
          />
        </div>
      )
    } else if (inspector === 'runs') {
      content = (
        <RunsPanel
          workflowId={wf.id}
          run={run ?? lastRun}
          logs={runStream.logs}
          onOpenDataset={(id, title) => openTab({ id, type: 'dataset', resourceId: id, title })}
          onExportDataset={(id) => void exportDataset(id, `${wf.name}-output`)}
        />
      )
    } else if (inspector === 'automate') {
      content = <AutomationPanel key={wf.id} workflow={wf} onRan={onAutomatedRun} />
    } else {
      content = (
        <RecipePanel
          workflow={wf}
          primary={primaryId ? datasets[primaryId] ?? projectDatasets.find((d) => d.id === primaryId) : undefined}
          references={referenceIds.map((id) => [id, inputs.references[id] ? datasets[inputs.references[id]] ?? projectDatasets.find((d) => d.id === inputs.references[id]) : undefined] as const)}
          onCopied={() => mark('headless')}
          onWorkflowChange={acceptWorkflow}
        />
      )
    }
    const meta = INSPECTORS.find((i) => i.id === inspector)!
    return (
      <div className="flex h-full flex-col">
        <div className="flex h-9 flex-none items-center gap-2 border-b border-surface-border px-3">
          <meta.Icon size={13} className="text-gray-400" aria-hidden />
          <h2 className="text-xs font-semibold text-gray-200">{meta.label}</h2>
          <button type="button" className="icon-btn ml-auto h-6 w-6" onClick={() => setInspector(null)} aria-label={`Close ${meta.label}`}>
            <X size={13} aria-hidden />
          </button>
        </div>
        <div className="min-h-0 flex-1 overflow-y-auto">{content}</div>
      </div>
    )
  }

  // ── Layout ─────────────────────────────────────────────────────────────
  const topBar = (
    <div className="flex h-full w-full min-w-0 items-center gap-2">
      {editingName ? (
        <form onSubmit={(e) => { e.preventDefault(); void handleSaveName() }} className="flex items-center">
          <input
            autoFocus
            aria-label="Workflow name"
            className="field-input w-48 py-0.5 text-sm"
            value={nameValue}
            onChange={(e) => setNameValue(e.target.value)}
            onBlur={() => void handleSaveName()}
            onKeyDown={(e) => {
              if (e.key === 'Escape') {
                e.preventDefault()
                setNameValue(wf.name)
                setEditingName(false)
              }
            }}
          />
        </form>
      ) : (
        <button
          className="group inline-flex max-w-[240px] min-w-0 items-center gap-1.5 rounded px-1 py-0.5 text-sm font-semibold text-gray-100 transition-colors hover:text-brand"
          onClick={() => setEditingName(true)}
          title="Rename workflow"
        >
          <span className="truncate">{wf.name}</span>
          <Pencil size={12} className="flex-none text-gray-500 opacity-0 transition-opacity group-hover:opacity-100 group-focus-visible:opacity-100" aria-hidden />
        </button>
      )}
      <span className="hidden whitespace-nowrap text-xs text-gray-400 lg:inline">{enabledSteps} step{enabledSteps === 1 ? '' : 's'}</span>

      <div className="flex min-w-0 flex-1 justify-center">
        <div className="tab-bar" role="tablist" aria-label="Data views">
          {VIEW_TABS.map(({ mode: m, label, Icon }, i) => (
            <button
              key={m}
              role="tab"
              aria-selected={mode === m}
              onClick={() => showView(m)}
              className={mode === m ? 'tab-item-active' : 'tab-item-inactive'}
              title={`${label} (Ctrl+${i + 1})`}
            >
              <Icon size={14} aria-hidden />
              <span className="hidden md:inline">{label}</span>
            </button>
          ))}
          {activeStep && (
            <button
              role="tab"
              aria-selected={mode === 'transform'}
              onClick={() => selectStep(activeStep)}
              className={mode === 'transform' ? 'tab-item-active' : 'tab-item-inactive'}
              title="Edit the selected step"
            >
              <Settings2 size={14} aria-hidden />
              <span className="hidden md:inline">Edit step</span>
            </button>
          )}
        </div>
      </div>

      <div className="flex flex-none items-center gap-1">
        <div
          className="relative"
          onBlur={(e) => { if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setExportOpen(false) }}
        >
          <button
            className="btn-ghost px-2 py-1 text-xs disabled:opacity-40"
            disabled={!displayDatasetId}
            onClick={() => setExportOpen((o) => !o)}
            aria-haspopup="menu"
            aria-expanded={exportOpen}
            title="Export the data shown"
          >
            <Download size={14} aria-hidden />
            <span className="hidden xl:inline">Export</span>
            <ChevronDown size={13} aria-hidden />
          </button>
          {exportOpen && displayDatasetId && (
            <div className="menu absolute right-0 top-full z-20 mt-1 min-w-52" role="menu">
              <p className="border-b border-surface-border px-3 py-1.5 text-xs text-gray-400">{describeCursor(cursor, steps)}</p>
              {(['csv', 'xlsx', 'parquet'] as const).map((format) => (
                <button
                  key={format}
                  role="menuitem"
                  className="menu-item"
                  onClick={() => { setExportOpen(false); void exportDataset(displayDatasetId, wf.name, format) }}
                >
                  <FileDown size={14} aria-hidden /> Export {format.toUpperCase()}
                </button>
              ))}
            </div>
          )}
        </div>
        <span className="mx-1 h-5 w-px bg-surface-border" aria-hidden />
        {INSPECTORS.map(({ id, label, Icon, title }) => (
          <button
            key={id}
            className={clsx('btn-ghost px-2 py-1 text-xs', inspector === id && 'bg-surface-overlay text-gray-100')}
            onClick={() => setInspector((current) => current === id ? null : id)}
            aria-pressed={inspector === id}
            title={title}
          >
            <Icon size={14} aria-hidden />
            <span className="hidden xl:inline">{label}</span>
          </button>
        ))}
        <button
          className="btn-primary ml-1 px-4 py-1.5 text-xs disabled:cursor-not-allowed disabled:opacity-50"
          disabled={running || bindingBusy || Boolean(runDisabledReason)}
          onClick={() => void handleRunRef.current()}
          title={runDisabledReason ?? 'Run the workflow on the selected inputs (Ctrl+Enter)'}
        >
          {running || bindingBusy ? <Loader2 size={14} className="animate-spin" aria-hidden /> : <Play size={14} aria-hidden />}
          {running ? 'Running…' : bindingBusy ? 'Checking…' : 'Run'}
        </button>
      </div>
    </div>
  )

  const left = (
    <div className="flex h-full flex-col">
      {checklist.visible && <SampleChecklist done={checklist.done} onDismiss={() => checklist.setDismissed(true)} />}
      <InputsSection
        primaryId={primaryId}
        references={inputs.references}
        referenceIds={referenceIds}
        projectDatasets={projectDatasets}
        loadedDatasets={datasets}
        disabled={running || bindingBusy}
        selected={cursor.kind === 'input' && mode !== 'transform'}
        onShowInput={() => showCursor({ kind: 'input' })}
        onSelectPrimary={(id) => inputs.setPrimary(id || null)}
        onSelectReference={inputs.setReference}
        onImport={(ref) => void importInputFile(ref)}
      />
      {pendingNav && (
        <div className="mx-3 mt-3 rounded border border-warning/30 bg-warning/[0.08] px-3 py-2 text-xs" role="alertdialog" aria-labelledby="unsaved-title">
          <p id="unsaved-title" className="mb-1 font-semibold text-warning">Unsaved step changes</p>
          <p className="mb-2 text-gray-300">Save or discard them before leaving this step.</p>
          <div className="flex gap-2">
            <button
              className="btn-primary px-2 py-1 text-xs"
              onClick={async () => {
                if (pendingSpecRef.current && activeStep) {
                  // SAFETY: a TransformSpec (column/columns/op/params/outputColumn) is a valid
                  // step config; the backend decodes step configs into TransformSpec.
                  await updateStep(workflowId, activeStep.id, { config: pendingSpecRef.current as unknown as Record<string, unknown> })
                }
                const next = pendingNav
                setDirtyState(false)
                setPendingNav(null)
                next()
              }}
            >
              Save
            </button>
            <button
              className="btn-ghost px-2 py-1 text-xs"
              onClick={() => {
                const next = pendingNav
                setDirtyState(false)
                setPendingNav(null)
                next()
              }}
            >
              Discard
            </button>
            <button className="btn-ghost ml-auto px-2 py-1 text-xs" onClick={() => setPendingNav(null)}>Keep editing</button>
          </div>
        </div>
      )}
      <StepStack
        steps={steps}
        activeStepId={mode === 'transform' || cursor.kind === 'through' ? activeStep?.id ?? null : null}
        runActivity={runStream.stepActivity}
        activeRunStepId={runStream.activeStepId}
        metrics={stepMetrics}
        onSelect={selectStep}
        onAdd={() => { void addNewStep({ name: 'New step', config: {} }) }}
        onRemove={(id) => removeStep(workflowId, id)}
        onReorder={(id, dir) => {
          const sorted = [...steps].sort((a, b) => a.position - b.position)
          const idx = sorted.findIndex((s) => s.id === id)
          const swapIdx = dir === 'up' ? idx - 1 : idx + 1
          if (swapIdx < 0 || swapIdx >= sorted.length) return
          reorderStep(workflowId, id, sorted[swapIdx].position)
        }}
        onMove={(id, index) => guard(() => { void reorderStep(workflowId, id, index) })}
        onInsertAfter={(id) => guard(() => {
          const index = [...steps].sort((a, b) => a.position - b.position).findIndex((s) => s.id === id)
          void addNewStep({ name: 'New step', config: {} }).then((created) => reorderStep(workflowId, created.id, index + 1))
        })}
        onToggle={(id, enabled) => guard(() => {
          const step = steps.find((candidate) => candidate.id === id)
          if (step) setPendingToggle({ id, name: step.name, enabled })
        })}
        onRename={(stepId, name) => updateStep(workflowId, stepId, { name })}
      />
      <div className="space-y-2 px-3 pb-3">
        <button
          type="button"
          className="btn-ghost w-full justify-start text-xs"
          disabled={!primaryId || running || bindingBusy}
          onClick={() => guard(() => { setActiveStep(null); setCursor({ kind: 'end' }); setMode('transform') })}
        >Quick add corrections…</button>
        <button
          type="button"
          disabled={!primaryId}
          onClick={() => showCursor({ kind: 'end' })}
          className={clsx(
            'flex w-full items-center gap-2 rounded-lg border px-2.5 py-2 text-left transition-colors disabled:opacity-50',
            cursor.kind === 'end' && mode !== 'transform' ? 'border-brand/50 bg-brand/10' : 'border-surface-border bg-surface/40 hover:bg-surface-overlay/60',
          )}
        >
          <span className="flex h-8 w-8 flex-none items-center justify-center rounded-md bg-surface text-success">
            <FlagTriangleRight size={15} aria-hidden />
          </span>
          <span className="min-w-0">
            <span className="block text-xs font-semibold uppercase tracking-wider text-gray-400">Result</span>
            <span className="block truncate text-sm text-gray-100">
              {cursor.kind === 'end' && shownDataset
                ? `${shownDataset.rowCount.toLocaleString()} rows after ${enabledSteps} step${enabledSteps === 1 ? '' : 's'}`
                : enabledSteps === 1 ? 'After the step' : `After all ${enabledSteps} steps`}
            </span>
          </span>
        </button>
      </div>
    </div>
  )

  return (
    <>
    {inputImport && (
      <FileImportOptions key={inputImport.path} path={inputImport.path}
        initial={datasets[(inputImport.referenceId ? inputs.references[inputImport.referenceId] : primaryId) ?? '']?.source?.import}
        onClose={() => setInputImport(null)} onImport={async (source) => {
          const dataset = await importSource(source, wf.projectId)
          addProjectDataset(dataset)
          if (inputImport.referenceId) inputs.setReference(inputImport.referenceId, dataset.id)
          else inputs.setPrimary(dataset.id)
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
      topBar={topBar}
      left={left}
      center={renderCentre()}
      right={renderInspector()}
      rightPanelKey="workflow-inspector-width"
      bottomAuto
      bottom={run || runError ? (
        <>
          {runError && !run && (
            <div className="flex h-10 items-center gap-2 border-t border-danger/30 bg-danger/10 px-4 text-xs text-danger" role="alert">
              <span className="truncate" title={runError}>{runError}</span>
              <button type="button" className="icon-btn ml-auto h-6 w-6" onClick={() => setRunError(null)} aria-label="Dismiss"><X size={12} aria-hidden /></button>
            </div>
          )}
          {run && <RunBar run={run} rowsProcessed={runStream.rowsProcessed} onOpenDetails={() => setInspector('runs')} />}
        </>
      ) : null}
    />
    </>
  )
}

/** Per-step metrics of a run, keyed by step ID. */
function useMemoMetrics(run: Run | null): Record<string, StepMetrics> | undefined {
  return useMemo(() => {
    if (!run?.stepMetrics) return undefined
    return Object.fromEntries(run.stepMetrics.map((m) => [m.stepId, m]))
  }, [run])
}

function CentreMessage({ loading, error }: { loading: boolean; error: string | null }) {
  if (error) {
    return (
      <div className="flex h-full items-center justify-center p-6">
        <div className="max-w-md rounded-lg border border-danger/30 bg-danger/10 p-3 text-xs text-danger" role="alert">
          <p className="font-semibold">Could not compute the data at this point</p>
          <p className="mt-1 break-words text-gray-300">{error}</p>
          <p className="mt-2 text-gray-400">Fix or disable the failing step, or choose a different input.</p>
        </div>
      </div>
    )
  }
  return (
    <div className="flex h-full items-center justify-center gap-2 text-sm text-gray-400">
      <Loader2 size={14} className={loading ? 'animate-spin' : ''} aria-hidden /> Preparing data…
    </div>
  )
}

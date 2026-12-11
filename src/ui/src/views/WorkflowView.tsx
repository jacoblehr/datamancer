import { useEffect, useRef, useState } from 'react'
import { open as openDialog, save as saveDialog } from '@tauri-apps/plugin-dialog'
import {
  Activity,
  AlertTriangle,
  ArrowLeft,
  BarChart3,
  CheckCircle2,
  ChevronDown,
  ChevronUp,
  Database,
  Download,
  FileDown,
  Loader2,
  Pencil,
  Play,
  Table2,
  Upload,
  XCircle,
} from 'lucide-react'
import { Layout } from '../components/Layout'
import { StepStack } from '../components/StepStack'
import { ProfileView } from './ProfileView'
import { TransformView } from './TransformView'
import { GridView } from './GridView'
import { ChartView } from './ChartView'
import { BindingReview } from '../components/BindingReview'
import { RunSummary } from '../components/RunSummary'
import { RunHistory } from '../components/RunHistory'
import { ContractEditor } from '../components/ContractEditor'
import { useWorkflowStore } from '../store/workflowStore'
import { useDatasetStore } from '../store/datasetStore'
import { useProjectStore } from '../store/projectStore'
import { useRunStore } from '../store/runStore'
import { useTabStore } from '../store/tabStore'
import { useRunStream } from '../hooks/useRunStream'
import { workflowApi } from '../api/workflow'
import { checkRunInputs, referenceInputIds } from './workflow/runInputs'
import { ReferenceInputPicker } from './workflow/ReferenceInputPicker'
import { useToast } from '../components/ToastProvider'
import type { InputBinding, Run, TransformSpec, WorkflowStep } from '../types'

type PanelMode = 'grid' | 'profile' | 'transform' | 'chart' | 'binding' | 'contract'

interface Props {
  workflowId: string
  /** When provided, a Back button is shown in the toolbar. Omit when used as a workspace tab. */
  onBack?: () => void
}

function formatDuration(ns: number): string {
  const ms = ns / 1_000_000
  if (ms < 1000) return `${Math.round(ms)}ms`
  return `${(ms / 1000).toFixed(1)}s`
}

function formatPhase(phase: Run['phase']): string {
  return phase.replace(/_/g, ' ')
}

/**
 * Main workbench view. Left: step list. Center: mode-specific panel.
 * Bottom: run status bar (when a run is active or completed).
 */
export function WorkflowView({ workflowId, onBack }: Props) {
  const {
    activeWorkflow, loadWorkflow, addStep, removeStep, reorderStep, updateStep, setActiveWorkflow,
  } = useWorkflowStore()
  const { loadDataset, importFile, datasets } = useDatasetStore()
  const { addProjectDataset, projectDatasets } = useProjectStore()
  const { updateTabTitle } = useTabStore()
  // Each WorkflowView instance tracks its own active dataset so multiple tabs
  // can work with independent datasets simultaneously.
  const [localDatasetId, setLocalDatasetId] = useState<string | null>(null)
  const { startRun, pollUntilDone, pruneRuns } = useRunStore()
  const toast = useToast()

  const [mode, setMode] = useState<PanelMode>('grid')
  const [activeStep, setActiveStep] = useState<WorkflowStep | null>(null)
  const [running, setRunning] = useState(false)
  const [run, setRun] = useState<Run | null>(null)
  const [runResultDatasetId, setRunResultDatasetId] = useState<string | null>(null)
  const [showRunResult, setShowRunResult] = useState(false)
  const [referenceSelections, setReferenceSelections] = useState<Map<string, string>>(() => new Map())
  const referenceIds = referenceInputIds(activeWorkflow?.steps ?? [])
  const references = referenceIds.map((id) => [id, referenceSelections.get(id) ?? ''] as const)
  const [pendingBindings, setPendingBindings] = useState<InputBinding[] | null>(null)
  const reviewIndex = pendingBindings?.findIndex((b) => b.status !== 'ready') ?? -1
  const activeBinding = pendingBindings?.[reviewIndex]
  const [bindingBusy, setBindingBusy] = useState(false)
  const [contractSelection, setContractSelection] = useState('')
  const inputContext = JSON.stringify([workflowId, localDatasetId, references])
  const inputContextRef = useRef(inputContext)
  inputContextRef.current = inputContext
  const displayDatasetId = showRunResult && runResultDatasetId ? runResultDatasetId : localDatasetId

  useEffect(() => {
    setPendingBindings(null)
    setMode((current) => current === 'binding' ? 'grid' : current)
    setRunResultDatasetId(null)
    setShowRunResult(false)
    setRun(null)
    setRunError(null)
  }, [inputContext])
  useEffect(() => {
    setReferenceSelections(new Map())
    setContractSelection('')
  }, [workflowId])
  const [runError, setRunError] = useState<string | null>(null)
  const [editingName, setEditingName] = useState(false)
  const [nameValue, setNameValue] = useState('')
  const [exportOpen, setExportOpen] = useState(false)
  const [logsOpen, setLogsOpen] = useState(false)
  const [historyOpen, setHistoryOpen] = useState(false)
  const [datasetPickerOpen, setDatasetPickerOpen] = useState(false)
  const logsEndRef = useRef<HTMLDivElement>(null)

  const pendingSpecRef = useRef<TransformSpec | null>(null)
  const [pendingStepId, setPendingStepId] = useState<string | null>(null)
  const [pendingTarget, setPendingTarget] = useState<WorkflowStep | null>(null)

  const runStream = useRunStream(run?.id ?? null)

  useEffect(() => {
    loadWorkflow(workflowId)
  }, [workflowId, loadWorkflow])

  useEffect(() => {
    if (activeWorkflow) setNameValue(activeWorkflow.name)
  }, [activeWorkflow])

  useEffect(() => {
    if (localDatasetId && !datasets[localDatasetId]) loadDataset(localDatasetId)
  }, [localDatasetId, datasets, loadDataset])

  // Auto-open log panel when run starts, auto-scroll as logs arrive.
  useEffect(() => {
    if (running) setLogsOpen(true)
  }, [running])

  useEffect(() => {
    if (logsOpen) logsEndRef.current?.scrollIntoView({ behavior: 'smooth' })
  }, [runStream.logs, logsOpen])

  // Stable refs for keyboard handler so no deps needed on the effect.
  const handleRunRef = useRef<() => Promise<void>>(() => Promise.resolve())
  const shortcutStateRef = useRef({ running, localDatasetId, mode: 'grid' as PanelMode })
  shortcutStateRef.current = { running: running || bindingBusy, localDatasetId, mode }

  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      const ctrl = e.ctrlKey || e.metaKey
      const tag = (e.target as HTMLElement)?.tagName
      if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return
      const { running: r, localDatasetId: dsId, mode: m } = shortcutStateRef.current
      if (ctrl && e.key === 'Enter' && m !== 'transform' && m !== 'binding') {
        e.preventDefault()
        if (!r && dsId) void handleRunRef.current()
      }
      if (ctrl && e.key === '1') { e.preventDefault(); setMode('grid') }
      if (ctrl && e.key === '2') { e.preventDefault(); setMode('profile') }
      if (ctrl && e.key === '3') { e.preventDefault(); setMode('chart') }
      if (e.key === 'Escape' && m === 'transform') setMode('grid')
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

  if (activeWorkflow?.id !== workflowId) {
    return (
      <div className="flex items-center justify-center h-full text-gray-400 text-sm">
        Loading workflow…
      </div>
    )
  }

  /** Execute only approvals tied to this workflow's selected inputs. */
  async function executeRun([primary, ...lookups]: InputBinding[]) {
    const isCurrent = () => inputContextRef.current === inputContext
    if (!isCurrent() || !localDatasetId || primary.datasetId !== localDatasetId) return
    const files = { ...Object.fromEntries(references), [primary.contractId]: localDatasetId }
    const approvals = lookups.length ? Object.fromEntries(lookups.map((b) => [b.contractId, b])) : undefined
    setRunning(true)
    setRunError(null)
    setRun(null)
    setRunResultDatasetId(null)
    try {
      const started = await startRun(workflowId, files, primary, approvals)
      if (isCurrent()) setRun(started)
      const completed = await pollUntilDone(started.id, (r) => { if (isCurrent()) setRun({ ...r }) })
      if (!isCurrent()) return
      setRun({ ...completed })
      pruneRuns()

      if (completed.status === 'succeeded') {
        const tableArtifact = completed.artifacts?.find(
          (a) => a.type === 'table' && a.meta?.datasetId,
        )
        if (tableArtifact?.meta?.datasetId) {
          const dsId = tableArtifact.meta.datasetId as string
          await loadDataset(dsId)
          if (!isCurrent()) return
          setRunResultDatasetId(dsId)
          setShowRunResult(true)
          setMode('grid')
          toast.success(`Run complete — ${completed.metrics.rowsOut.toLocaleString()} rows out in ${formatDuration(completed.metrics.duration)}`)
        }
      } else {
        const message = completed.error || `Run ${completed.status}`
        setRunError(message)
        toast.error(message)
      }
    } catch (err) {
      if (!isCurrent()) return
      const msg = err instanceof Error ? err.message : String(err)
      setRunError(msg)
      toast.error(msg)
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
    setMode('grid')
    await executeRun(bindings)
  }

  async function handleRun() {
    if (activeWorkflow?.id !== workflowId || running || bindingBusy || !localDatasetId) return
    setRunError(null)
    setBindingBusy(true)
    try {
      const bindings = await checkRunInputs(workflowId, localDatasetId, references)
      if (inputContextRef.current !== inputContext) return
      void loadWorkflow(workflowId)
      await reviewOrRun(bindings)
    } catch (err) {
      if (inputContextRef.current === inputContext) setRunError(err instanceof Error ? err.message : String(err))
    } finally {
      setBindingBusy(false)
    }
  }
  handleRunRef.current = handleRun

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

  async function handleSaveName() {
    setEditingName(false)
    if (!activeWorkflow || !nameValue.trim()) {
      setNameValue(activeWorkflow?.name ?? '')
      return
    }
    const updated = await workflowApi.update(activeWorkflow.id, { name: nameValue.trim() })
    updateTabTitle(activeWorkflow.id, updated.name)
    loadWorkflow(workflowId)
  }

  async function handleExport(format: 'csv' | 'xlsx' | 'parquet') {
    if (!activeWorkflow || !displayDatasetId) return
    setExportOpen(false)
    const savePath = await saveDialog({
      defaultPath: `${activeWorkflow.name}.${format}`,
      filters: [{ name: format.toUpperCase(), extensions: [format] }],
    })
    if (!savePath) return
    try {
      await workflowApi.exportDataset(displayDatasetId, savePath)
      toast.success(`Exported to ${savePath.split('/').pop() ?? savePath}`)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : String(err))
    }
  }

  async function handleExportWorkflow() {
    if (!activeWorkflow) return
    const savePath = await saveDialog({
      defaultPath: `${activeWorkflow.name}.recipe.yaml`,
      filters: [{ name: 'YAML recipe', extensions: ['yaml', 'yml'] }],
    })
    if (!savePath) return
    if (!/\.ya?ml$/i.test(savePath)) {
      toast.error('Choose a recipe filename ending in .yaml or .yml.')
      return
    }
    try {
      await workflowApi.exportWorkflow(activeWorkflow.id, savePath)
      toast.success(`Recipe exported to ${savePath.split('/').pop() ?? savePath}`)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : String(err))
    }
  }

  function selectReference(inputId: string, datasetId: string) {
    setReferenceSelections((current) => new Map(current).set(inputId, datasetId))
  }

  function openFilePicker() {
    return importInputFile()
  }

  async function importInputFile(referenceId?: string) {
    try {
      const selected = await openDialog({
        multiple: false,
        filters: [{ name: 'Data files', extensions: ['csv', 'xlsx', 'json', 'parquet'] }],
      })
      if (typeof selected !== 'string') return
      const dataset = await importFile(selected, activeWorkflow?.projectId)
      addProjectDataset(dataset)
      await loadDataset(dataset.id)
      if (inputContextRef.current !== inputContext) return
      if (referenceId) selectReference(referenceId, dataset.id)
      else setLocalDatasetId(dataset.id)
      toast.success(`Loaded "${dataset.name}"`)
    } catch (err) {
      if (inputContextRef.current === inputContext) setRunError(err instanceof Error ? err.message : String(err))
    }
  }

  const TAB_LABELS: Partial<Record<PanelMode, string>> = {
    grid: 'Data',
    profile: 'Profile',
    chart: 'Charts',
  }
  const TAB_ICONS: Partial<Record<PanelMode, typeof Table2>> = {
    grid: Table2,
    profile: Activity,
    chart: BarChart3,
  }

  /**
   * Called from ProfileView when user clicks "Apply fix" on an issue.
   * Adds a pre-configured step and opens it in TransformView.
   */
  async function handleApplyFix(spec: TransformSpec) {
    const label = `Fix: ${spec.op}${spec.column ? ` (${spec.column})` : ''}`
    const newStep = await addStep({
      type: 'transform',
      name: label,
      enabled: true,
      config: {
        column: spec.column,
        op: spec.op,
        ...(spec.params ? { params: spec.params } : {}),
        ...(spec.outputColumn ? { outputColumn: spec.outputColumn } : {}),
      },
    })
    setActiveStep(newStep)
    setMode('transform')
  }

  const centerContent = (() => {
    if (mode === 'binding' && activeBinding) {
      return (
        <BindingReview
          key={activeBinding.contractId}
          inputLabel={referenceIds.length > 0 ? activeBinding.contractId : undefined}
          binding={activeBinding}
          availableColumns={(datasets[activeBinding.datasetId] ?? projectDatasets.find((d) => d.id === activeBinding.datasetId))?.columns.map((column) => column.name)}
          busy={bindingBusy || running}
          onUpdateMapping={(expectedName, actualName) => {
            if (!activeBinding) return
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
            toast.info('Schema review cancelled — run not started.')
          }}
        />
      )
    }
    if (mode === 'contract') {
      const contracts = activeWorkflow.inputContracts ?? []
      const contract = contracts.find((input) => input.id === contractSelection)
        ?? contracts.find((input) => !referenceIds.includes(input.id)) ?? contracts[0]
      if (!contract) {
        return (
          <p className="p-4 text-xs text-gray-500">
            No input contract yet. The first run or schema check captures it from the selected input.
          </p>
        )
      }
      return (
        <div className="flex min-h-0 flex-1 flex-col overflow-auto">
          {contracts.length > 1 && (
            <label className="px-4 pt-3 text-xs text-gray-400">
              Input contract{' '}
              <select className="input text-xs" value={contract.id} onChange={(e) => setContractSelection(e.target.value)}>
                {contracts.map((input) => <option key={input.id} value={input.id}>{input.id}</option>)}
              </select>
            </label>
          )}
          <ContractEditor
            key={`${activeWorkflow.id}:${activeWorkflow.version}:${contract.id}`}
            contract={contract}
            onSave={async (schema) => {
              const updated = await workflowApi.updateContractSchema(activeWorkflow.id, contract.id, schema)
              setActiveWorkflow(updated)
              toast.success('Input contract saved')
            }}
          />
        </div>
      )
    }
    if (mode === 'profile' && displayDatasetId) {
      return (
        <ProfileView
          datasetId={displayDatasetId}
          onNavigateToTransform={handleApplyFix}
        />
      )
    }
    if (mode === 'transform' && activeStep && localDatasetId) {
      return (
        <TransformView
          datasetId={localDatasetId}
          step={activeStep}
          onUpdateStep={async (patch) => {
            await updateStep(activeStep.id, patch)
            setActiveStep((current) =>
              current?.id === activeStep.id ? { ...current, ...patch } : current,
            )
          }}
          onSpecChange={(spec) => { pendingSpecRef.current = spec }}
        />
      )
    }
    if (mode === 'chart' && displayDatasetId) {
      return <ChartView datasetId={displayDatasetId} />
    }
    if (displayDatasetId) {
      return <GridView datasetId={displayDatasetId} />
    }
    return (
      <div className="flex flex-col items-center justify-center h-full gap-4 text-gray-500 px-6 text-center">
        <div className="flex h-16 w-16 items-center justify-center rounded-xl border border-surface-border bg-surface-raised text-gray-500">
          <Upload size={30} aria-hidden />
        </div>
        <div className="text-center">
          <p className="text-sm font-semibold text-gray-300">No dataset loaded</p>
          <p className="text-xs text-gray-600 mt-1">Import a data file to preview rows, profile columns, and run transforms.</p>
        </div>
        <button className="btn-primary text-xs" onClick={openFilePicker}>
          <Upload size={14} aria-hidden />
          Import file
        </button>
        {projectDatasets.length > 0 && (
          <div className="w-full max-w-xs">
            <p className="text-2xs text-gray-600 mb-2">or use a project dataset</p>
            <div className="flex flex-col gap-1 max-h-48 overflow-y-auto">
              {projectDatasets.map((d) => (
                <button
                  key={d.id}
                  className="flex items-center gap-2 px-3 py-2 rounded text-left text-xs bg-surface border border-surface-border hover:bg-white/5 transition-colors"
                  onClick={async () => {
                    await loadDataset(d.id)
                    setLocalDatasetId(d.id)
                  }}
                >
                  <Database size={13} className="text-info shrink-0" aria-hidden />
                  <span className="flex-1 truncate text-gray-300">{d.name}</span>
                  <span className="text-2xs text-gray-600 tabular-nums whitespace-nowrap">{d.rowCount.toLocaleString()} rows</span>
                </button>
              ))}
            </div>
          </div>
        )}
      </div>
    )
  })()

  const activeDataset = localDatasetId ? datasets[localDatasetId] : null
  const enabledStepCount = (activeWorkflow.steps ?? []).filter((step) => step.enabled).length

  async function exportRunDataset(datasetId: string) {
    const savePath = await saveDialog({ defaultPath: 'output.csv', filters: [{ name: 'CSV', extensions: ['csv'] }] })
    if (!savePath) return
    try {
      await workflowApi.exportDataset(datasetId, savePath)
      toast.success('Exported run output')
    } catch (err) {
      toast.error(err instanceof Error ? err.message : String(err))
    }
  }

  async function openRunDataset(datasetId: string) {
    await loadDataset(datasetId)
    setShowRunResult(false)
    setLocalDatasetId(datasetId)
    setMode('grid')
  }

  const runPanel = run ? (
    <div className="flex flex-col text-xs min-w-0">
      {runError && (
        <div className="flex items-start gap-2 border-b border-danger/20 bg-danger/[0.08] px-4 py-2 text-xs">
          <AlertTriangle size={14} className="flex-none mt-0.5 text-danger" aria-hidden />
          <div className="flex-1 min-w-0">
            <span className="font-semibold text-danger">Run failed</span>
            <p className="mt-0.5 text-gray-400 break-words line-clamp-3">{runError}</p>
          </div>
        </div>
      )}
      {/* Status bar row */}
      <div className="flex h-10 items-center gap-3 px-4 min-w-0">
        <RunStatusBadge status={run.status} />
        <span className="h-5 w-px bg-surface-border" aria-hidden />
        <span className="rounded-full bg-surface px-2 py-0.5 text-gray-500 capitalize flex-shrink-0">{formatPhase(run.phase)}</span>
        {run.status === 'succeeded' && (
          <div className="flex items-center gap-3 min-w-0">
            <span className="text-gray-500 whitespace-nowrap">{run.metrics.rowsIn.toLocaleString()} rows in</span>
            <span className="text-gray-600">→</span>
            <span className="text-gray-200 font-medium whitespace-nowrap">{run.metrics.rowsOut.toLocaleString()} out</span>
            {run.metrics.rowsChanged > 0 && (
              <span className="text-warning whitespace-nowrap">{run.metrics.rowsChanged.toLocaleString()} changed</span>
            )}
            <span className="text-gray-600 whitespace-nowrap">{formatDuration(run.metrics.duration)}</span>
          </div>
        )}
        {run.status === 'failed' && (
          <span className="text-danger truncate" title={run.error || 'Run failed'}>
            {run.error || 'Run failed'}
          </span>
        )}
        {run.status === 'cancelled' && (
          <span className="text-gray-500 truncate">Run cancelled</span>
        )}
        {(run.status === 'pending' || run.status === 'running') && (
          <span className="inline-flex items-center gap-1.5 text-gray-400">
            <span className="live-dot" aria-hidden />
            <span>
              {runStream.rowsProcessed > 0
                ? `Processing · ${runStream.rowsProcessed.toLocaleString()} rows`
                : 'Running workflow…'}
            </span>
          </span>
        )}
        <div className="ml-auto flex items-center gap-2 flex-shrink-0">
          {run.status === 'succeeded' && runResultDatasetId && localDatasetId !== runResultDatasetId && (
            <button
              className="btn-ghost text-xs px-2.5 py-1 border border-surface-border"
              onClick={() => { setShowRunResult((value) => !value); setMode('grid') }}
            >
              {showRunResult ? 'View original input' : 'View output →'}
            </button>
          )}
          <button
            className="icon-btn h-7 w-7"
            onClick={() => setLogsOpen((o) => !o)}
            title={logsOpen ? 'Hide logs' : 'Show logs'}
            aria-label={logsOpen ? 'Collapse log panel' : 'Expand log panel'}
          >
            {logsOpen ? <ChevronDown size={13} aria-hidden /> : <ChevronUp size={13} aria-hidden />}
          </button>
        </div>
      </div>

      <RunSummary run={run} />

      {/* Expandable log panel */}
      {logsOpen && (
        <div className="border-t border-surface-border bg-surface/60 max-h-36 overflow-y-auto px-4 py-2 font-mono text-2xs text-gray-500 space-y-0.5 stream-card">
          {runStream.logs.length === 0 ? (
            <span className="text-gray-700 italic">No log output yet…</span>
          ) : (
            runStream.logs.map((line, i) => (
              <div
                key={i}
                className="stream-row whitespace-pre-wrap break-all text-gray-400"
                style={{ animationDelay: `${Math.min(i % 10, 9) * 0.02}s` }}
              >
                <span className="text-gray-700 select-none mr-2">{String(i + 1).padStart(3, '0')}</span>
                {line}
              </div>
            ))
          )}
          <div ref={logsEndRef} />
        </div>
      )}

      {/* Artifact list — shown after a succeeded run with multiple artifacts */}
      {run?.status === 'succeeded' && (run?.artifacts ?? []).length > 1 && (
        <div className="border-t border-surface-border px-4 py-2">
          <p className="text-2xs font-semibold text-gray-500 uppercase tracking-wider mb-2">Artifacts</p>
          <div className="flex flex-col gap-1">
            {(run.artifacts ?? []).map((artifact) => (
              <div key={artifact.id} className="flex items-center gap-2 text-xs">
                <span className="badge-info text-2xs">{artifact.type}</span>
                <span className="truncate flex-1 text-gray-300">{artifact.name}</span>
                {!!artifact.meta?.datasetId && (
                  <button
                    className="icon-btn h-6 w-6 flex-none"
                    title={`Download ${artifact.name}`}
                    aria-label={`Download ${artifact.name}`}
                    onClick={async () => {
                      const savePath = await saveDialog({
                        defaultPath: `${artifact.name}.csv`,
                        filters: [{ name: 'CSV', extensions: ['csv'] }],
                      })
                      if (!savePath) return
                      try {
                        await workflowApi.exportDataset(artifact.meta!.datasetId as string, savePath)
                        toast.success(`Exported ${artifact.name}`)
                      } catch (err) {
                        toast.error(err instanceof Error ? err.message : String(err))
                      }
                    }}
                  >
                    <Download size={12} aria-hidden />
                  </button>
                )}
              </div>
            ))}
          </div>
        </div>
      )}
    </div>
  ) : null

  return (
    <Layout
      topBar={
        <div className="flex items-center gap-2 h-full w-full min-w-0">
          {/* Left: back button (only in standalone mode) + workflow name */}
          <div className="flex items-center gap-2 shrink-0 min-w-0">
            {onBack && (
              <>
                <button className="btn-ghost text-xs px-2 py-1 flex-shrink-0" onClick={onBack}>
                  <ArrowLeft size={14} aria-hidden />
                  Back
                </button>
                <span className="h-6 w-px bg-surface-border" aria-hidden />
              </>
            )}

            {editingName ? (
              <form
                onSubmit={(e) => { e.preventDefault(); handleSaveName() }}
                className="flex items-center"
              >
                <input
                  autoFocus
                  className="field-input w-44 py-0.5"
                  value={nameValue}
                  onChange={(e) => setNameValue(e.target.value)}
                  onBlur={handleSaveName}
                  onKeyDown={(e) => {
                    if (e.key === 'Escape') {
                      e.preventDefault()
                      setNameValue(activeWorkflow?.name ?? '')
                      setEditingName(false)
                    }
                  }}
                />
              </form>
            ) : (
              <button
                className="group inline-flex max-w-[220px] items-center gap-1.5 truncate rounded px-1 py-0.5 text-sm font-semibold text-gray-100 hover:text-brand transition-colors"
                onClick={() => setEditingName(true)}
                title="Click to rename"
              >
                <span className="truncate">{activeWorkflow.name}</span>
                <Pencil size={12} className="text-gray-600 opacity-0 transition-opacity group-hover:opacity-100" aria-hidden />
              </button>
            )}
          </div>

          {/* Center: view tabs */}
          <div className="flex-1 flex justify-center min-w-0">
            <div className="tab-bar">
              {(['grid', 'profile', 'chart'] as PanelMode[]).map((m, i) => {
                const Icon = TAB_ICONS[m] ?? Table2
                return (
                  <button
                    key={m}
                    onClick={() => setMode(m)}
                    className={mode === m ? 'tab-item-active' : 'tab-item-inactive'}
                    title={`${TAB_LABELS[m] ?? m} (Ctrl+${i + 1})`}
                  >
                    <Icon size={14} aria-hidden />
                    {TAB_LABELS[m] ?? m}
                  </button>
                )
              })}
            </div>
          </div>

          {/* Right: actions */}
          <div className="flex items-center gap-2 shrink-0">
            {activeDataset && (
              <div className="flex max-w-[220px] items-center gap-2 rounded-md border border-surface-border bg-surface px-2.5 py-1.5 text-xs text-gray-500">
                <Database size={13} className="text-brand flex-shrink-0" aria-hidden />
                <span className="truncate text-gray-300">{activeDataset.name}</span>
                <span className="text-gray-600 tabular-nums whitespace-nowrap">{activeDataset.rowCount.toLocaleString()} rows</span>
              </div>
            )}
            {runError && (
              <span className="inline-flex max-w-[220px] items-center gap-1.5 rounded-md border border-danger/30 bg-danger/10 px-2 py-1 text-danger text-xs truncate" title={runError}>
                <AlertTriangle size={13} className="flex-none" aria-hidden />
                <span className="truncate">{runError}</span>
              </span>
            )}
            <div className="flex items-center gap-1 rounded-md bg-surface px-2 py-1 text-2xs text-gray-600">
              <span>{enabledStepCount} enabled</span>
            </div>
            {localDatasetId ? (
              <div
                className="relative"
                onBlur={(e) => {
                  if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setDatasetPickerOpen(false)
                }}
              >
                <button
                  className="btn-ghost text-xs px-2 py-1"
                  onClick={() => setDatasetPickerOpen((o) => !o)}
                  aria-haspopup="menu"
                  aria-expanded={datasetPickerOpen}
                >
                  <Upload size={14} aria-hidden />
                  Replace data
                  <ChevronDown size={13} aria-hidden />
                </button>
                {datasetPickerOpen && (
                  <div className="menu absolute left-0 top-full mt-1 min-w-52 z-20 max-h-64 overflow-y-auto">
                    <button className="menu-item" onClick={() => { setDatasetPickerOpen(false); openFilePicker() }}>
                      <Upload size={13} aria-hidden />
                      Import new file…
                    </button>
                    {projectDatasets.filter((d) => d.id !== localDatasetId).length > 0 && (
                      <>
                        <div className="px-2 py-1 text-2xs font-semibold text-gray-600 uppercase tracking-wider border-t border-surface-border mt-1 pt-1.5">Project datasets</div>
                        {projectDatasets
                          .filter((d) => d.id !== localDatasetId)
                          .map((d) => (
                            <button
                              key={d.id}
                              className="menu-item"
                              onClick={async () => {
                                setDatasetPickerOpen(false)
                                await loadDataset(d.id)
                                setLocalDatasetId(d.id)
                                setRunResultDatasetId(null)
                              }}
                            >
                              <Database size={13} className="text-info" aria-hidden />
                              <span className="flex-1 truncate">{d.name}</span>
                              <span className="text-2xs text-gray-600 tabular-nums whitespace-nowrap">{d.rowCount.toLocaleString()}r</span>
                            </button>
                          ))}
                      </>
                    )}
                  </div>
                )}
              </div>
            ) : (
              <div
                className="relative"
                onBlur={(e) => {
                  if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setDatasetPickerOpen(false)
                }}
              >
                <button
                  className="btn-ghost text-xs px-2 py-1"
                  onClick={() => {
                    if (projectDatasets.length > 0) setDatasetPickerOpen((o) => !o)
                    else openFilePicker()
                  }}
                  aria-haspopup={projectDatasets.length > 0 ? 'menu' : undefined}
                  aria-expanded={datasetPickerOpen}
                >
                  <Upload size={14} aria-hidden />
                  Import file
                  {projectDatasets.length > 0 && <ChevronDown size={13} aria-hidden />}
                </button>
                {datasetPickerOpen && projectDatasets.length > 0 && (
                  <div className="menu absolute left-0 top-full mt-1 min-w-52 z-20 max-h-64 overflow-y-auto">
                    <button className="menu-item" onClick={() => { setDatasetPickerOpen(false); openFilePicker() }}>
                      <Upload size={13} aria-hidden />
                      Import new file…
                    </button>
                    <div className="px-2 py-1 text-2xs font-semibold text-gray-600 uppercase tracking-wider border-t border-surface-border mt-1 pt-1.5">Project datasets</div>
                    {projectDatasets.map((d) => (
                      <button
                        key={d.id}
                        className="menu-item"
                        onClick={async () => {
                          setDatasetPickerOpen(false)
                          await loadDataset(d.id)
                          setLocalDatasetId(d.id)
                        }}
                      >
                        <Database size={13} className="text-info" aria-hidden />
                        <span className="flex-1 truncate">{d.name}</span>
                        <span className="text-2xs text-gray-600 tabular-nums whitespace-nowrap">{d.rowCount.toLocaleString()}r</span>
                      </button>
                    ))}
                  </div>
                )}
              </div>
            )}
            <div
              className="relative"
              onBlur={(e) => {
                if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setExportOpen(false)
              }}
            >
              <button
                className="btn-ghost text-xs px-2 py-1 disabled:opacity-40"
                disabled={!localDatasetId}
                onClick={() => setExportOpen((open) => !open)}
                aria-haspopup="menu"
                aria-expanded={exportOpen}
              >
                <Download size={14} aria-hidden />
                Export
                <ChevronDown size={13} aria-hidden />
              </button>
              {exportOpen && (
                <div className="menu absolute right-0 top-full mt-1 min-w-40 z-20">
                  <button
                    className="menu-item"
                    onClick={() => handleExport('csv')}
                  >
                    <FileDown size={14} aria-hidden />
                    Export CSV
                  </button>
                  <button
                    className="menu-item"
                    onClick={() => handleExport('xlsx')}
                  >
                    <FileDown size={14} aria-hidden />
                    Export XLSX
                  </button>
                  <button
                    className="menu-item"
                    onClick={() => handleExport('parquet')}
                  >
                    <FileDown size={14} aria-hidden />
                    Export Parquet
                  </button>
                </div>
              )}
            </div>
            <button
              className="btn-primary text-xs px-4 py-1.5 disabled:opacity-50 disabled:cursor-not-allowed"
              disabled={running || bindingBusy || !localDatasetId}
              onClick={handleRun}
              title={localDatasetId ? 'Run workflow (Ctrl+Enter)' : 'Import a dataset before running'}
            >
              {running ? <Loader2 size={14} className="animate-spin" aria-hidden /> : <Play size={14} aria-hidden />}
              {running ? 'Running…' : 'Run'}
            </button>
            <button
              className="btn-ghost text-xs px-2 py-1"
              onClick={() => setMode((m) => (m === 'contract' ? 'grid' : 'contract'))}
              aria-pressed={mode === 'contract'}
              title="Columns, types and aliases expected from each input"
            >
              Contract
            </button>
            <button
              className="btn-ghost text-xs px-2 py-1"
              onClick={() => setHistoryOpen((o) => !o)}
              aria-expanded={historyOpen}
              title="Past runs of this workflow"
            >
              History
            </button>
            <button
              type="button"
              className="btn-ghost text-xs px-2 py-1"
              onClick={handleExportWorkflow}
              title="Export workflow as a portable YAML recipe"
            >
              <FileDown size={13} aria-hidden />
              Export recipe
            </button>
          </div>
        </div>
      }
      left={
        <div className="flex flex-col h-full">
          <ReferenceInputPicker
            references={references}
            projectDatasets={projectDatasets}
            loadedDatasets={datasets}
            disabled={running || bindingBusy}
            onSelect={selectReference}
            onImport={(inputId) => void importInputFile(inputId)}
          />
          {pendingTarget && pendingStepId && (
            <div className="mx-2 mt-2 rounded border border-warning/30 bg-warning/[0.08] px-3 py-2 text-xs">
              <p className="font-semibold text-warning mb-1.5">Unsaved changes</p>
              <p className="text-gray-400 mb-2">Save or discard before switching steps.</p>
              <div className="flex gap-2">
                <button
                  className="btn-primary text-xs px-2 py-1"
                  onClick={async () => {
                    if (pendingSpecRef.current && pendingStepId) {
                      await updateStep(pendingStepId, { config: pendingSpecRef.current as unknown as Record<string, unknown> })
                    }
                    pendingSpecRef.current = null
                    setPendingStepId(null)
                    setActiveStep(pendingTarget)
                    setPendingTarget(null)
                    setMode('transform')
                  }}
                >
                  Save
                </button>
                <button
                  className="btn-ghost text-xs px-2 py-1"
                  onClick={() => {
                    pendingSpecRef.current = null
                    setPendingStepId(null)
                    setActiveStep(pendingTarget)
                    setPendingTarget(null)
                    setMode('transform')
                  }}
                >
                  Discard
                </button>
              </div>
            </div>
          )}
          <StepStack
            steps={activeWorkflow.steps ?? []}
            activeStepId={activeStep?.id ?? null}
            runActivity={runStream.stepActivity}
            activeRunStepId={runStream.activeStepId}
            onSelect={(step) => {
              if (
                pendingSpecRef.current &&
                activeStep &&
                activeStep.id !== step.id &&
                JSON.stringify(pendingSpecRef.current) !== JSON.stringify(activeStep.config)
              ) {
                setPendingStepId(activeStep.id)
                setPendingTarget(step)
                return
              }
              pendingSpecRef.current = null
              setActiveStep(step)
              setMode('transform')
            }}
            onAdd={async () => {
              const newStep = await addStep({
                type: 'transform',
                name: 'New step',
                enabled: true,
                config: {},
              })
              setActiveStep(newStep)
              setMode('transform')
            }}
            onRemove={(id) => removeStep(id)}
            onReorder={(id, dir) => {
              const sorted = [...(activeWorkflow.steps ?? [])].sort((a, b) => a.position - b.position)
              const idx = sorted.findIndex((s) => s.id === id)
              const swapIdx = dir === 'up' ? idx - 1 : idx + 1
              if (swapIdx < 0 || swapIdx >= sorted.length) return
              reorderStep(id, sorted[swapIdx].position)
            }}
            onToggle={(stepId, enabled) => updateStep(stepId, { enabled })}
            onRename={(stepId, name) => updateStep(stepId, { name })}
          />
        </div>
      }
      center={centerContent}
      right={null}
      bottom={runPanel || historyOpen ? (
        <div className="flex flex-col min-w-0">
          {runPanel}
          {historyOpen && (
            <div className="border-t border-surface-border">
              <RunHistory
                workflowId={activeWorkflow.id}
                refreshKey={run ? `${run.id}:${run.status}` : undefined}
                onOpenDataset={(id) => { void openRunDataset(id) }}
                onExportDataset={(id) => { void exportRunDataset(id) }}
              />
            </div>
          )}
        </div>
      ) : null}
    />
  )
}

function RunStatusBadge({ status }: { status: Run['status'] }) {
  if (status === 'succeeded') {
    return (
      <span className="badge-success gap-1 text-2xs">
        <CheckCircle2 size={12} aria-hidden />
        Succeeded
      </span>
    )
  }
  if (status === 'failed') {
    return (
      <span className="badge-error gap-1 text-2xs">
        <XCircle size={12} aria-hidden />
        Failed
      </span>
    )
  }
  if (status === 'cancelled') return <span className="badge text-gray-500 bg-surface-overlay text-2xs">Cancelled</span>
  return (
    <span className="badge-info gap-1 text-2xs">
      <Loader2 size={12} className="animate-spin" aria-hidden />
      Running
    </span>
  )
}

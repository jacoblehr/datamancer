import { useEffect, useState } from 'react'
import { open as openDialog } from '@tauri-apps/plugin-dialog'
import { Layout } from '../components/Layout'
import { StepStack } from '../components/StepStack'
import { ProfileView } from './ProfileView'
import { TransformView } from './TransformView'
import { GridView } from './GridView'
import { ChartView } from './ChartView'
import { BindingReview } from '../components/BindingReview'
import { useWorkflowStore } from '../store/workflowStore'
import { useDatasetStore } from '../store/datasetStore'
import { useRunStore } from '../store/runStore'
import { workflowApi } from '../api/workflow'
import type { Run, TransformSpec, WorkflowStep } from '../types'

type PanelMode = 'grid' | 'profile' | 'transform' | 'chart' | 'binding'

interface Props {
  workflowId: string
  onBack: () => void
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
    activeWorkflow, loadWorkflow, addStep, removeStep, reorderStep, updateStep,
    computeBinding, setBinding, activeBinding,
  } = useWorkflowStore()
  const { activeDatasetId, loadDataset, setActiveDataset, importFile } = useDatasetStore()
  const { startRun, pollUntilDone } = useRunStore()

  const [mode, setMode] = useState<PanelMode>('grid')
  const [activeStep, setActiveStep] = useState<WorkflowStep | null>(null)
  const [running, setRunning] = useState(false)
  const [run, setRun] = useState<Run | null>(null)
  const [runResultDatasetId, setRunResultDatasetId] = useState<string | null>(null)
  const [runError, setRunError] = useState<string | null>(null)
  const [editingName, setEditingName] = useState(false)
  const [nameValue, setNameValue] = useState('')
  const [exportOpen, setExportOpen] = useState(false)

  useEffect(() => {
    loadWorkflow(workflowId)
  }, [workflowId, loadWorkflow])

  useEffect(() => {
    if (activeWorkflow) setNameValue(activeWorkflow.name)
  }, [activeWorkflow])

  if (!activeWorkflow) {
    return (
      <div className="flex items-center justify-center h-full text-gray-400 text-sm">
        Loading workflow…
      </div>
    )
  }

  /** Actually execute the run — called after binding is confirmed or skipped. */
  async function executeRun() {
    if (!activeWorkflow || !activeDatasetId) return
    setRunning(true)
    setRunError(null)
    setRun(null)
    setRunResultDatasetId(null)
    try {
      const started = await startRun(activeWorkflow.id, { main: activeDatasetId })
      setRun(started)
      const completed = await pollUntilDone(started.id, (r) => setRun({ ...r }))
      setRun({ ...completed })

      if (completed.status === 'succeeded') {
        const tableArtifact = completed.artifacts?.find(
          (a) => a.type === 'table' && a.meta?.datasetId,
        )
        if (tableArtifact?.meta?.datasetId) {
          const dsId = tableArtifact.meta.datasetId as string
          await loadDataset(dsId)
          setRunResultDatasetId(dsId)
          setActiveDataset(dsId)
          setMode('grid')
        }
      }
    } catch (err) {
      setRunError(err instanceof Error ? err.message : String(err))
    } finally {
      setRunning(false)
    }
  }

  async function handleRun() {
    if (!activeWorkflow) return
    if (!activeDatasetId) {
      setRunError('Import or select a dataset before running.')
      return
    }
    setRunError(null)

    // If workflow has input contracts, check schema binding first.
    if (activeWorkflow.inputContracts.length > 0) {
      try {
        const b = await computeBinding(activeDatasetId)
        if (b.status === 'needs_review' || b.status === 'blocked') {
          setMode('binding')
          return
        }
      } catch {
        // No contracts or binding failed — proceed without.
      }
    }

    await executeRun()
  }

  /** Called when user confirms schema binding and wants to proceed with the run. */
  async function handleBindingConfirm() {
    setMode('grid')
    await executeRun()
  }

  async function handleSaveName() {
    if (!activeWorkflow || !nameValue.trim()) return
    await workflowApi.update(activeWorkflow.id, { name: nameValue.trim() })
    setEditingName(false)
    loadWorkflow(workflowId)
  }

  async function handleExport(format: 'csv' | 'xlsx') {
    if (!activeWorkflow || !activeDatasetId) return
    setRunError(null)
    setExportOpen(false)
    try {
      await workflowApi.exportDataset(activeDatasetId, `/tmp/${activeWorkflow.name}.${format}`)
    } catch (err) {
      setRunError(err instanceof Error ? err.message : String(err))
    }
  }

  async function openFilePicker() {
    const selected = await openDialog({
      multiple: false,
      filters: [{ name: 'Data files', extensions: ['csv', 'xlsx', 'json'] }],
    })
    if (selected && typeof selected === 'string') {
      try {
        const dataset = await importFile(selected)
        await loadDataset(dataset.id)
        setActiveDataset(dataset.id)
      } catch (err) {
        setRunError(err instanceof Error ? err.message : String(err))
      }
    }
  }

  const TAB_LABELS: Partial<Record<PanelMode, string>> = {
    grid: 'Data',
    profile: 'Profile',
    chart: 'Charts',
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
          binding={activeBinding}
          onUpdateMapping={(expectedName, actualName) => {
            if (!activeBinding) return
            const updated = activeBinding.columnMappings.map((m) =>
              m.expectedName === expectedName ? { ...m, actualName } : m,
            )
            setBinding({ ...activeBinding, columnMappings: updated })
          }}
          onConfirm={handleBindingConfirm}
        />
      )
    }
    if (mode === 'profile' && activeDatasetId) {
      return (
        <ProfileView
          datasetId={activeDatasetId}
          onNavigateToTransform={handleApplyFix}
        />
      )
    }
    if (mode === 'transform' && activeStep && activeDatasetId) {
      return (
        <TransformView
          datasetId={activeDatasetId}
          step={activeStep}
        />
      )
    }
    if (mode === 'chart' && activeDatasetId) {
      return <ChartView datasetId={activeDatasetId} />
    }
    if (activeDatasetId) {
      return <GridView datasetId={activeDatasetId} />
    }
    return (
      <div className="flex flex-col items-center justify-center h-full gap-4 text-gray-500">
        <svg xmlns="http://www.w3.org/2000/svg" width="40" height="40" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" className="text-gray-600">
          <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" />
          <polyline points="17 8 12 3 7 8" />
          <line x1="12" y1="3" x2="12" y2="15" />
        </svg>
        <div className="text-center">
          <p className="text-sm text-gray-400">No dataset loaded</p>
          <p className="text-xs text-gray-600 mt-1">Use the Import file button above to get started</p>
        </div>
      </div>
    )
  })()

  const runPanel = run ? (
    <div className="flex h-full items-center gap-3 px-4 text-xs min-w-0">
      <RunStatusBadge status={run.status} />
      <span className="text-surface-border select-none">│</span>
      <span className="text-gray-500 capitalize flex-shrink-0">{formatPhase(run.phase)}</span>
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
      {(run.status === 'pending' || run.status === 'running') && (
        <span className="text-gray-400 animate-pulse truncate">Running workflow…</span>
      )}
      {run.status === 'succeeded' && runResultDatasetId && activeDatasetId !== runResultDatasetId && (
        <button
          className="btn-ghost text-xs px-2.5 py-1 ml-auto flex-shrink-0 border border-surface-border"
          onClick={() => { setActiveDataset(runResultDatasetId); setMode('grid') }}
        >
          View output →
        </button>
      )}
    </div>
  ) : null

  return (
    <Layout
      topBar={
        <div className="flex items-center gap-2 h-full w-full min-w-0">
          {/* Left: back + workflow name */}
          <div className="flex items-center gap-2 shrink-0 min-w-0">
            <button className="btn-ghost text-xs px-2 py-1 flex-shrink-0" onClick={onBack}>
              ← Back
            </button>
            <span className="text-surface-border select-none text-lg font-thin">│</span>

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
                />
              </form>
            ) : (
              <button
                className="text-sm font-semibold text-gray-100 hover:text-brand transition-colors truncate max-w-[200px]"
                onClick={() => setEditingName(true)}
                title="Click to rename"
              >
                {activeWorkflow.name}
              </button>
            )}
          </div>

          {/* Center: view tabs */}
          <div className="flex-1 flex justify-center">
            <div className="tab-bar">
              {(['grid', 'profile', 'chart'] as PanelMode[]).map((m) => (
                <button
                  key={m}
                  onClick={() => setMode(m)}
                  className={mode === m ? 'tab-item-active' : 'tab-item-inactive'}
                >
                  {TAB_LABELS[m] ?? m}
                </button>
              ))}
            </div>
          </div>

          {/* Right: actions */}
          <div className="flex items-center gap-2 shrink-0">
            {runError && (
              <span className="text-danger text-xs max-w-[200px] truncate" title={runError}>
                ⚠ {runError}
              </span>
            )}
            {!activeDatasetId && (
              <button className="btn-ghost text-xs px-2 py-1" onClick={openFilePicker}>
                Import file
              </button>
            )}
            <div
              className="relative"
              onBlur={(e) => {
                if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setExportOpen(false)
              }}
            >
              <button
                className="btn-ghost text-xs px-2 py-1 disabled:opacity-40"
                disabled={!activeDatasetId}
                onClick={() => setExportOpen((open) => !open)}
                aria-haspopup="menu"
                aria-expanded={exportOpen}
              >
                Export ▾
              </button>
              {exportOpen && (
                <div className="absolute right-0 top-full mt-1 min-w-36 bg-surface-overlay border border-surface-border rounded-md shadow-lg z-20 overflow-hidden">
                  <button
                    className="block w-full text-left px-4 py-2 text-xs hover:bg-surface-border transition-colors"
                    onClick={() => handleExport('csv')}
                  >
                    Export CSV
                  </button>
                  <button
                    className="block w-full text-left px-4 py-2 text-xs hover:bg-surface-border transition-colors"
                    onClick={() => handleExport('xlsx')}
                  >
                    Export XLSX
                  </button>
                </div>
              )}
            </div>
            <button
              className="btn-primary text-xs px-4 py-1.5 disabled:opacity-50 disabled:cursor-not-allowed"
              disabled={running || !activeDatasetId}
              onClick={handleRun}
              title={activeDatasetId ? 'Run workflow' : 'Import a dataset before running'}
            >
              {running ? 'Running…' : 'Run'}
            </button>
          </div>
        </div>
      }
      left={
        <StepStack
          steps={activeWorkflow.steps ?? []}
          activeStepId={activeStep?.id ?? null}
          onSelect={(step) => {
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
        />
      }
      center={centerContent}
      right={null}
      bottom={runPanel}
    />
  )
}

function RunStatusBadge({ status }: { status: Run['status'] }) {
  if (status === 'succeeded') return <span className="badge-success text-2xs">✓ Succeeded</span>
  if (status === 'failed') return <span className="badge-error text-2xs">✕ Failed</span>
  if (status === 'cancelled') return <span className="badge text-gray-500 bg-surface-overlay text-2xs">Cancelled</span>
  return <span className="badge-info text-2xs animate-pulse">◉ Running</span>
}

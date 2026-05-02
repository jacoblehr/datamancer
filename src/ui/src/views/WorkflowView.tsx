import { useEffect, useState } from 'react'
import { Layout } from '../components/Layout'
import { StepStack } from '../components/StepStack'
import { ProfileView } from './ProfileView'
import { TransformView } from './TransformView'
import { GridView } from './GridView'
import { ChartView } from './ChartView'
import { BindingReview } from '../components/BindingReview'
import { useWorkflowStore } from '../store/workflowStore'
import { useDatasetStore } from '../store/datasetStore'
import { workflowApi } from '../api/workflow'
import type { WorkflowStep } from '../types'

type PanelMode = 'grid' | 'profile' | 'transform' | 'chart' | 'binding'

interface Props {
  workflowId: string
  onBack: () => void
}

/**
 * Main workbench view. Left: step list. Center: mode-specific panel.
 */
export function WorkflowView({ workflowId, onBack }: Props) {
  const { activeWorkflow, loadWorkflow, addStep, removeStep, reorderStep, startRun, activeBinding } =
    useWorkflowStore()
  const { activeDatasetId } = useDatasetStore()
  const [mode, setMode] = useState<PanelMode>('grid')
  const [activeStep, setActiveStep] = useState<WorkflowStep | null>(null)
  const [running, setRunning] = useState(false)
  const [runError, setRunError] = useState<string | null>(null)
  const [editingName, setEditingName] = useState(false)
  const [nameValue, setNameValue] = useState('')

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

  async function handleRun() {
    if (!activeWorkflow) return
    setRunning(true)
    setRunError(null)
    try {
      if (activeDatasetId) {
        await startRun({ main: activeDatasetId })
      }
    } catch (err) {
      setRunError(err instanceof Error ? err.message : String(err))
    } finally {
      setRunning(false)
    }
  }

  async function handleSaveName() {
    if (!activeWorkflow || !nameValue.trim()) return
    await workflowApi.update(activeWorkflow.id, { name: nameValue.trim() })
    setEditingName(false)
    loadWorkflow(workflowId)
  }

  async function handleExport(format: 'csv' | 'xlsx') {
    if (!activeWorkflow || !activeDatasetId) return
    await workflowApi.exportDataset(activeDatasetId, `/tmp/${activeWorkflow.name}.${format}`)
  }

  const centerContent = (() => {
    if (mode === 'binding' && activeBinding) {
      return (
        <BindingReview
          binding={activeBinding}
          onUpdateMapping={() => {}}
          onConfirm={handleRun}
        />
      )
    }
    if (mode === 'profile' && activeDatasetId) {
      return <ProfileView datasetId={activeDatasetId} />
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
      <div className="flex items-center justify-center h-full text-gray-500 text-sm">
        Import a file to begin
      </div>
    )
  })()

  return (
    <Layout
      topBar={
        <div className="flex items-center gap-3 h-full px-4">
          <button className="btn-ghost text-xs px-2 py-1" onClick={onBack}>
            ← Back
          </button>
          <div className="h-4 w-px bg-surface-border" />

          {/* Editable workflow name */}
          {editingName ? (
            <form
              onSubmit={(e) => { e.preventDefault(); handleSaveName() }}
              className="flex items-center gap-2"
            >
              <input
                autoFocus
                className="bg-surface-overlay border border-brand/60 rounded px-2 py-0.5 text-sm text-gray-100"
                value={nameValue}
                onChange={(e) => setNameValue(e.target.value)}
                onBlur={handleSaveName}
              />
            </form>
          ) : (
            <button
              className="text-sm font-semibold text-gray-100 hover:text-brand transition-colors"
              onClick={() => setEditingName(true)}
            >
              {activeWorkflow.name}
            </button>
          )}

          {/* Mode tabs */}
          <div className="flex items-center gap-1 ml-4">
            {(['grid', 'profile', 'chart'] as PanelMode[]).map((m) => (
              <button
                key={m}
                onClick={() => setMode(m)}
                className={`text-xs px-2.5 py-1 rounded transition-colors capitalize ${
                  mode === m
                    ? 'bg-brand text-white'
                    : 'text-gray-400 hover:text-gray-200'
                }`}
              >
                {m}
              </button>
            ))}
          </div>

          <div className="ml-auto flex items-center gap-2">
            {runError && <span className="text-danger text-xs">{runError}</span>}
            <div className="relative group">
              <button className="btn-ghost text-xs px-2 py-1">Export ▾</button>
              <div className="absolute right-0 top-full mt-1 bg-surface-overlay border border-surface-border rounded-md shadow-lg hidden group-hover:block z-20">
                <button
                  className="block w-full text-left px-4 py-2 text-xs hover:bg-surface-border"
                  onClick={() => handleExport('csv')}
                >
                  Export CSV
                </button>
                <button
                  className="block w-full text-left px-4 py-2 text-xs hover:bg-surface-border"
                  onClick={() => handleExport('xlsx')}
                >
                  Export XLSX
                </button>
              </div>
            </div>
            <button
              className="btn-primary text-xs px-4 py-1.5"
              disabled={running || !activeDatasetId}
              onClick={handleRun}
            >
              {running ? 'Running…' : '▶ Run'}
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
            await addStep({
              type: 'transform',
              name: 'New step',
              enabled: true,
              config: {},
            })
          }}
          onRemove={(id) => removeStep(id)}
          onReorder={(id, dir) => {
            const sorted = [...(activeWorkflow.steps ?? [])].sort((a, b) => a.position - b.position)
            const idx = sorted.findIndex((s) => s.id === id)
            const swapIdx = dir === 'up' ? idx - 1 : idx + 1
            if (swapIdx < 0 || swapIdx >= sorted.length) return
            reorderStep(id, sorted[swapIdx].position)
          }}
          onToggle={async () => {}}
        />
      }
      center={centerContent}
      right={null}
      bottom={null}
    />
  )
}

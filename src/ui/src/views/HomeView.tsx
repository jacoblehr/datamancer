import { useEffect, useState } from 'react'
import { open as openDialog } from '@tauri-apps/plugin-dialog'
import { useWorkflowStore } from '../store/workflowStore'
import { useDatasetStore } from '../store/datasetStore'
import type { Workflow } from '../types'

interface Props {
  onOpenWorkflow: (workflowId: string) => void
  onNewWorkflow: (datasetId?: string) => void
}

/**
 * Home screen — recent workflows, new workflow CTA, drag-and-drop file import.
 */
export function HomeView({ onOpenWorkflow, onNewWorkflow }: Props) {
  const { workflows, loadWorkflows } = useWorkflowStore()
  const { importFile } = useDatasetStore()
  const [dragging, setDragging] = useState(false)
  const [loading, setLoading] = useState(false)
  const [importError, setImportError] = useState<string | null>(null)

  useEffect(() => {
    loadWorkflows()
  }, [loadWorkflows])

  async function handleDrop(e: React.DragEvent) {
    e.preventDefault()
    setDragging(false)
    // In Tauri v2, File objects from drag-drop don't carry an absolute path.
    // Use the Tauri drag-drop path list if available, else fall back to dialog.
    const dt = e.dataTransfer
    const tauriPaths = (dt as unknown as { paths?: string[] }).paths
    const firstPath = tauriPaths?.[0]
    if (firstPath) {
      await handleImport(firstPath)
    } else {
      await openFilePicker()
    }
  }

  async function openFilePicker() {
    const selected = await openDialog({
      multiple: false,
      filters: [{ name: 'Data files', extensions: ['csv', 'xlsx', 'json'] }],
    })
    if (selected && typeof selected === 'string') {
      await handleImport(selected)
    }
  }

  async function handleImport(filePath: string) {
    setLoading(true)
    setImportError(null)
    try {
      const dataset = await importFile(filePath)
      onNewWorkflow(dataset.id)
    } catch (err) {
      setImportError(err instanceof Error ? err.message : String(err))
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="min-h-screen bg-surface flex flex-col items-center px-6 py-12">
      <header className="mb-10 text-center">
        <h1 className="text-3xl font-bold text-gray-100 tracking-tight">Refinery</h1>
        <p className="text-gray-400 mt-2 text-sm">Local-first data workbench</p>
      </header>

      {/* Drop zone */}
      <div
        onDragOver={(e) => { e.preventDefault(); setDragging(true) }}
        onDragLeave={() => setDragging(false)}
        onDrop={handleDrop}
        className={`
          relative w-full max-w-lg border-2 border-dashed rounded-xl p-10 flex flex-col items-center gap-3
          transition-colors cursor-pointer
          ${dragging ? 'border-brand bg-brand/10' : 'border-surface-border hover:border-brand/60'}
        `}
      >
        <span className="text-3xl">📂</span>
        <p className="text-sm text-gray-300 text-center">
          Drop a CSV, XLSX, or JSON file here
          <br />
          <span className="text-gray-500 text-xs">to import and start a new workflow</span>
        </p>
        <button className="btn btn-ghost text-xs" onClick={openFilePicker}>
          Or browse…
        </button>
        {loading && (
          <div className="absolute inset-0 bg-surface/70 rounded-xl flex items-center justify-center text-sm text-gray-300">
            Importing…
          </div>
        )}
      </div>

      {importError && (
        <p className="mt-3 text-danger text-xs">{importError}</p>
      )}

      {/* Recent workflows */}
      <section className="mt-12 w-full max-w-lg">
        <div className="flex items-center justify-between mb-4">
          <h2 className="text-xs font-semibold uppercase tracking-wider text-gray-400">
            Recent workflows
          </h2>
          <button className="btn-primary text-xs px-3 py-1" onClick={() => onNewWorkflow()}>
            + New
          </button>
        </div>

        {workflows.length === 0 ? (
          <p className="text-gray-600 text-sm text-center py-8">No workflows yet</p>
        ) : (
          <ul className="space-y-2">
            {workflows.map((wf) => (
              <WorkflowCard key={wf.id} workflow={wf} onClick={() => onOpenWorkflow(wf.id)} />
            ))}
          </ul>
        )}
      </section>
    </div>
  )
}

function WorkflowCard({ workflow, onClick }: { workflow: Workflow; onClick: () => void }) {
  const stepCount = workflow.steps?.length ?? 0
  return (
    <li>
      <button
        className="w-full panel text-left hover:border-brand/40 transition-colors"
        onClick={onClick}
      >
        <div className="flex items-center justify-between">
          <span className="font-medium text-gray-100 text-sm">{workflow.name}</span>
          <span className="text-xs text-gray-500">{stepCount} step{stepCount !== 1 ? 's' : ''}</span>
        </div>
        <p className="text-xs text-gray-500 mt-0.5">
          Updated {new Date(workflow.updatedAt).toLocaleDateString()}
        </p>
      </button>
    </li>
  )
}

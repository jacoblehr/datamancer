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
    <div className="min-h-screen bg-surface flex flex-col items-center px-6 py-14">
      <header className="mb-10 text-center">
        <h1 className="text-3xl font-bold text-gray-100 tracking-tight">Refinery</h1>
        <p className="text-gray-500 mt-2 text-sm">Local-first data workbench</p>
      </header>

      {/* Drop zone */}
      <div
        onClick={openFilePicker}
        onDragOver={(e) => { e.preventDefault(); setDragging(true) }}
        onDragLeave={() => setDragging(false)}
        onDrop={handleDrop}
        className={`
          relative w-full max-w-lg border-2 border-dashed rounded-xl p-10 flex flex-col items-center gap-4
          transition-all cursor-pointer select-none
          ${dragging
            ? 'border-brand bg-brand/10 scale-[1.01]'
            : 'border-surface-border hover:border-brand/50 hover:bg-surface-raised/50'}
        `}
      >
        <UploadIcon dragging={dragging} />
        <div className="text-center">
          <p className="text-sm text-gray-300 font-medium">
            {dragging ? 'Drop to import' : 'Drop a CSV, XLSX, or JSON file here'}
          </p>
          <p className="text-xs text-gray-500 mt-1">or click anywhere to browse</p>
        </div>
        {loading && (
          <div className="absolute inset-0 bg-surface/70 rounded-xl flex items-center justify-center backdrop-blur-[1px]">
            <span className="inline-flex items-center gap-2 text-sm text-gray-300">
              <span className="h-2 w-2 rounded-full bg-brand animate-pulse" />
              Importing…
            </span>
          </div>
        )}
      </div>

      {importError && (
        <div className="mt-3 w-full max-w-lg bg-danger/10 border border-danger/30 rounded-lg px-3 py-2 text-xs text-danger">
          {importError}
        </div>
      )}

      {/* Recent workflows */}
      <section className="mt-12 w-full max-w-lg">
        <div className="flex items-center justify-between mb-4">
          <h2 className="text-xs font-semibold uppercase tracking-wider text-gray-500">
            Recent workflows
          </h2>
          <button className="btn-ghost text-xs px-2.5 py-1" onClick={() => onNewWorkflow()}>
            + New workflow
          </button>
        </div>

        {workflows.length === 0 ? (
          <div className="py-10 text-center rounded-lg border border-dashed border-surface-border">
            <p className="text-gray-500 text-sm">No workflows yet</p>
            <p className="text-xs text-gray-600 mt-1.5">Import a file above to get started</p>
          </div>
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

function UploadIcon({ dragging }: { dragging: boolean }) {
  return (
    <svg
      xmlns="http://www.w3.org/2000/svg"
      width="36"
      height="36"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.5"
      strokeLinecap="round"
      strokeLinejoin="round"
      className={`transition-colors ${dragging ? 'text-brand' : 'text-gray-500'}`}
    >
      <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" />
      <polyline points="17 8 12 3 7 8" />
      <line x1="12" y1="3" x2="12" y2="15" />
    </svg>
  )
}

function WorkflowCard({ workflow, onClick }: { workflow: Workflow; onClick: () => void }) {
  const stepCount = workflow.steps?.length ?? 0
  return (
    <li>
      <button
        className="w-full panel p-3 text-left hover:border-brand/40 hover:bg-surface-overlay/20 transition-all group"
        onClick={onClick}
      >
        <div className="flex items-center gap-3">
          <span className="font-medium text-gray-100 text-sm flex-1 truncate">{workflow.name}</span>
          <span className="text-xs text-gray-600 flex-shrink-0">
            {stepCount} step{stepCount !== 1 ? 's' : ''}
          </span>
          <span className="text-gray-600 group-hover:text-gray-400 transition-colors text-sm flex-shrink-0">›</span>
        </div>
        <p className="text-xs text-gray-600 mt-1">
          Updated {new Date(workflow.updatedAt).toLocaleDateString()}
        </p>
      </button>
    </li>
  )
}


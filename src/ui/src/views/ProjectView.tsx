import { useEffect, useRef, useState } from 'react'
import { open as openDialog } from '@tauri-apps/plugin-dialog'
import {
  ArrowLeft,
  ArrowRight,
  Database,
  FolderOpen,
  Pencil,
  Plus,
  Search,
  UploadCloud,
} from 'lucide-react'
import { ImportDatasetDialog } from '../components/ImportDatasetDialog'
import { useProjectStore } from '../store/projectStore'
import { useDatasetStore } from '../store/datasetStore'
import type { DatasetSource, Workflow } from '../types'

interface Props {
  projectId: string
  onOpenWorkflow: (workflowId: string) => void
  onBack: () => void
}

export function ProjectView({ projectId, onOpenWorkflow, onBack }: Props) {
  const {
    activeProject,
    loadProject,
    updateProject,
    projectWorkflows,
    loadProjectWorkflows,
    createWorkflowInProject,
    addProjectDataset,
  } = useProjectStore()
  const { importFile, importSource, setActiveDataset } = useDatasetStore()

  const [dragging, setDragging] = useState(false)
  const [loading, setLoading] = useState(false)
  const [importError, setImportError] = useState<string | null>(null)
  const [query, setQuery] = useState('')
  const [editingName, setEditingName] = useState(false)
  const [nameValue, setNameValue] = useState('')
  const [connectDialogOpen, setConnectDialogOpen] = useState(false)
  const sqlDraftRef = useRef<{ sourceType: 'sqlite' | 'mysql' | 'postgres'; dsn: string; filePath: string } | null>(null)

  useEffect(() => {
    loadProject(projectId)
    loadProjectWorkflows(projectId)
  }, [projectId, loadProject, loadProjectWorkflows])

  useEffect(() => {
    if (activeProject) setNameValue(activeProject.name)
  }, [activeProject])

  async function handleNewWorkflow() {
    const wf = await createWorkflowInProject(projectId, 'New Workflow')
    onOpenWorkflow(wf.id)
  }

  async function handleImport(filePath: string) {
    setLoading(true)
    setImportError(null)
    try {
      const dataset = await importFile(filePath, projectId)
      addProjectDataset(dataset)
      setActiveDataset(dataset.id)
      const wf = await createWorkflowInProject(projectId, dataset.name ?? 'New Workflow')
      onOpenWorkflow(wf.id)
    } catch (err) {
      setImportError(err instanceof Error ? err.message : String(err))
    } finally {
      setLoading(false)
    }
  }

  async function handleImportSource(source: DatasetSource) {
    setLoading(true)
    setImportError(null)
    try {
      const dataset = await importSource(source, projectId)
      addProjectDataset(dataset)
      setActiveDataset(dataset.id)
      const wf = await createWorkflowInProject(projectId, dataset.name ?? 'New Workflow')
      onOpenWorkflow(wf.id)
    } catch (err) {
      setImportError(err instanceof Error ? err.message : String(err))
      throw err
    } finally {
      setLoading(false)
    }
  }

  async function openFilePicker() {
    const selected = await openDialog({
      multiple: false,
      filters: [{ name: 'Data files', extensions: ['csv', 'xlsx', 'json', 'parquet'] }],
    })
    if (selected && typeof selected === 'string') {
      await handleImport(selected)
    }
  }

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

  async function commitNameEdit() {
    setEditingName(false)
    const trimmed = nameValue.trim()
    if (trimmed && trimmed !== activeProject?.name) {
      await updateProject(projectId, { name: trimmed })
    }
  }

  const sorted = [...projectWorkflows].sort(
    (a, b) => new Date(b.updatedAt).getTime() - new Date(a.updatedAt).getTime(),
  )
  const filtered = sorted.filter((wf) =>
    wf.name.toLowerCase().includes(query.trim().toLowerCase()),
  )

  return (
    <div className="min-h-screen bg-surface flex flex-col items-center px-6 py-10 overflow-y-auto">
      <header className="mb-8 w-full max-w-3xl">
        <button
          className="mb-4 inline-flex items-center gap-1.5 text-xs text-gray-500 hover:text-gray-300 transition-colors"
          onClick={onBack}
        >
          <ArrowLeft size={13} aria-hidden />
          All projects
        </button>

        <div className="flex items-center justify-between gap-4">
          <div className="min-w-0 flex-1">
            {editingName ? (
              <input
                autoFocus
                className="field-input text-2xl font-bold text-gray-100 bg-transparent border-b border-brand outline-none w-full"
                value={nameValue}
                onChange={(e) => setNameValue(e.target.value)}
                onBlur={commitNameEdit}
                onKeyDown={(e) => {
                  if (e.key === 'Enter') commitNameEdit()
                  if (e.key === 'Escape') { setEditingName(false); setNameValue(activeProject?.name ?? '') }
                }}
              />
            ) : (
              <div className="flex items-center gap-2 group">
                <h1 className="text-3xl font-bold text-gray-100 tracking-tight truncate">
                  {activeProject?.name ?? '…'}
                </h1>
                <button
                  className="opacity-0 group-hover:opacity-100 transition-opacity text-gray-600 hover:text-gray-300"
                  onClick={() => setEditingName(true)}
                  aria-label="Rename project"
                >
                  <Pencil size={14} aria-hidden />
                </button>
              </div>
            )}
            <p className="text-gray-500 mt-1 text-sm">
              {projectWorkflows.length} workflow{projectWorkflows.length !== 1 ? 's' : ''}
            </p>
          </div>
          <button className="btn-primary text-xs px-3 py-1.5" onClick={handleNewWorkflow}>
            <Plus size={14} aria-hidden />
            New workflow
          </button>
        </div>
      </header>

      {/* Drop zone */}
      <div
        onDragEnter={() => setDragging(true)}
        onDragOver={(e) => { e.preventDefault(); setDragging(true) }}
        onDragLeave={() => setDragging(false)}
        onDrop={handleDrop}
        className={`
          relative w-full max-w-3xl border border-dashed rounded-xl p-6 flex items-center gap-5
          transition-all select-none panel-soft
          ${dragging
            ? 'border-brand bg-brand/10 scale-[1.005] shadow-lg shadow-brand/10'
            : 'hover:border-brand/50 hover:bg-surface-raised/80'}
        `}
      >
        <div className={`flex h-12 w-12 flex-none items-center justify-center rounded-xl border transition-colors ${
          dragging ? 'border-brand/50 bg-brand/15 text-brand' : 'border-surface-border bg-surface-raised text-gray-400'
        }`}>
          <UploadCloud size={24} aria-hidden />
        </div>
        <div>
          <p className="text-sm text-gray-200 font-semibold">
            {dragging ? 'Drop to import' : 'Import a file into this project'}
          </p>
          <p className="text-xs text-gray-500 mt-0.5">CSV, XLSX, JSON, Parquet, or SQL — creates a new workflow automatically.</p>
          <div className="mt-3 flex items-center gap-2">
            <button className="btn-ghost border border-surface-border text-xs px-2.5 py-1.5" onClick={openFilePicker}>
              <UploadCloud size={13} aria-hidden />
              File
            </button>
            <button className="btn-ghost border border-surface-border text-xs px-2.5 py-1.5" onClick={() => setConnectDialogOpen(true)}>
              <Database size={13} aria-hidden />
              SQL
            </button>
          </div>
        </div>
        {loading && (
          <div className="absolute inset-0 bg-surface/70 rounded-xl flex items-center justify-center backdrop-blur-[1px]">
            <span className="inline-flex items-center gap-2 text-sm text-gray-300">
              <span className="h-2 w-2 rounded-full bg-brand animate-pulse" aria-hidden />
              Importing…
            </span>
          </div>
        )}
      </div>

      {importError && (
        <div className="mt-3 w-full max-w-3xl bg-danger/10 border border-danger/30 rounded-lg px-3 py-2 text-xs text-danger">
          {importError}
        </div>
      )}

      {/* Workflow list */}
      <section className="mt-8 w-full max-w-3xl">
        <div className="mb-4 flex items-center justify-between gap-3">
          <h2 className="text-xs font-semibold uppercase tracking-wider text-gray-500">Workflows</h2>
          {projectWorkflows.length > 4 && (
            <label className="relative block">
              <Search size={14} className="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-gray-600" aria-hidden />
              <input
                className="field-input w-52 pl-8"
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                placeholder="Search workflows"
              />
            </label>
          )}
        </div>

        {projectWorkflows.length === 0 ? (
          <div className="panel-soft py-10 text-center">
            <FolderOpen size={28} className="mx-auto mb-3 text-gray-600" aria-hidden />
            <p className="text-gray-400 text-sm font-medium">No workflows yet</p>
            <p className="text-xs text-gray-600 mt-1.5">Import a file above or create a blank workflow.</p>
          </div>
        ) : filtered.length === 0 ? (
          <div className="panel-soft py-10 text-center">
            <Search size={26} className="mx-auto mb-3 text-gray-600" aria-hidden />
            <p className="text-gray-400 text-sm font-medium">No matching workflows</p>
            <button className="btn-ghost mt-3 text-xs" onClick={() => setQuery('')}>Clear search</button>
          </div>
        ) : (
          <ul className="grid gap-2 sm:grid-cols-2">
            {filtered.map((wf) => (
              <WorkflowCard key={wf.id} workflow={wf} onClick={() => onOpenWorkflow(wf.id)} />
            ))}
          </ul>
        )}
      </section>

      <ImportDatasetDialog
        open={connectDialogOpen}
        onClose={() => setConnectDialogOpen(false)}
        onImport={handleImportSource}
        initialDraft={sqlDraftRef.current}
        onDraftChange={(d) => { sqlDraftRef.current = d }}
      />
    </div>
  )
}

function formatUpdatedAt(value: string) {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return 'recently'
  return date.toLocaleDateString(undefined, { month: 'short', day: 'numeric', year: 'numeric' })
}

function WorkflowCard({ workflow, onClick }: { workflow: Workflow; onClick: () => void }) {
  const stepCount = workflow.steps?.length ?? 0
  const enabledCount = workflow.steps?.filter((s) => s.enabled).length ?? 0
  return (
    <li>
      <button
        className="w-full panel p-4 text-left hover:border-brand/40 hover:bg-surface-overlay/20 transition-all group"
        onClick={onClick}
      >
        <div className="flex items-start gap-3 min-w-0">
          <span className="flex h-9 w-9 flex-none items-center justify-center rounded-lg border border-surface-border bg-surface text-gray-500 group-hover:border-brand/40 group-hover:text-brand transition-colors mt-0.5">
            <FolderOpen size={16} aria-hidden />
          </span>
          <div className="min-w-0 flex-1">
            <span className="block truncate text-sm font-semibold text-gray-100 group-hover:text-white transition-colors">{workflow.name}</span>
            <div className="mt-1.5 flex items-center gap-2 flex-wrap">
              <span className="rounded-full border border-surface-border bg-surface px-2 py-0.5 text-2xs font-medium text-gray-500">
                {stepCount} step{stepCount !== 1 ? 's' : ''}
                {stepCount > 0 && enabledCount < stepCount && (
                  <span className="ml-1 text-warning/70">· {enabledCount} on</span>
                )}
              </span>
              <span className="text-2xs text-gray-700">Updated {formatUpdatedAt(workflow.updatedAt)}</span>
            </div>
          </div>
          <ArrowRight size={15} className="flex-none text-gray-600 transition-all mt-0.5 group-hover:translate-x-0.5 group-hover:text-brand" aria-hidden />
        </div>
      </button>
    </li>
  )
}

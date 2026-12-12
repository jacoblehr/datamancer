import { useEffect, useRef, useState } from 'react'
import { open as openDialog } from '@tauri-apps/plugin-dialog'
import {
  ChevronDown,
  ChevronRight,
  Database,
  Layers,
  Loader2,
  Plus,
  Search,
  Trash2,
  UploadCloud,
  Workflow,
  X,
} from 'lucide-react'
import { ImportDatasetDialog } from './ImportDatasetDialog'
import { StorageStatus } from './StorageStatus'
import { useWorkflowStore } from '../store/workflowStore'
import { useToast } from './ToastProvider'
import { useProjectStore } from '../store/projectStore'
import { useDatasetStore } from '../store/datasetStore'
import type { Dataset, DatasetSource, Workflow as WorkflowType } from '../types'
import type { Tab } from '../store/tabStore'

interface Props {
  projectId: string
  onOpenTab: (tab: Tab) => void
  activeTabId: string | null
}

/**
 * Left-panel sidebar showing all workflows and datasets for the active project.
 * Clicking an item opens it as a tab in the workspace.
 */
export function ProjectSidebar({ projectId, onOpenTab, activeTabId }: Props) {
  const {
    activeProject,
    projectWorkflows,
    projectDatasets,
    loadProjectWorkflows,
    loadProjectDatasets,
    createWorkflowInProject,
    deleteWorkflowFromProject,
    deleteProjectDataset,
    addProjectDataset,
  } = useProjectStore()
  const { importFile, importSource } = useDatasetStore()
  const toast = useToast()

  const [workflowsOpen, setWorkflowsOpen] = useState(true)
  const [datasetsOpen, setDatasetsOpen] = useState(true)
  const [importing, setImporting] = useState(false)
  const [creatingWf, setCreatingWf] = useState(false)
  const [connectDialogOpen, setConnectDialogOpen] = useState(false)
  const sqlDraftRef = useRef<{ sourceType: 'sqlite' | 'mysql' | 'postgres'; dsn: string; filePath: string } | null>(null)
  const [searchQuery, setSearchQuery] = useState('')
  const [confirmDeleteWfId, setConfirmDeleteWfId] = useState<string | null>(null)
  const [confirmDeleteDsId, setConfirmDeleteDsId] = useState<string | null>(null)

  useEffect(() => {
    loadProjectWorkflows(projectId)
    loadProjectDatasets(projectId)
  }, [projectId, loadProjectWorkflows, loadProjectDatasets])

  useEffect(() => {
    setSearchQuery('')
  }, [activeTabId])

  async function handleNewWorkflow() {
    setCreatingWf(true)
    try {
      const wf = await createWorkflowInProject(projectId, 'New Workflow')
      onOpenTab({ id: wf.id, type: 'workflow', resourceId: wf.id, title: wf.name })
    } finally {
      setCreatingWf(false)
    }
  }

  async function handleDeleteWorkflow(wfId: string, wfName: string) {
    try {
      await deleteWorkflowFromProject(wfId)
      toast.success(`Deleted "${wfName}"`)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : String(err))
    } finally {
      setConfirmDeleteWfId(null)
    }
  }

  async function handleDeleteDataset(dsId: string, dsName: string) {
    try {
      await deleteProjectDataset(dsId)
      toast.success(`Deleted "${dsName}"`)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : String(err))
    } finally {
      setConfirmDeleteDsId(null)
    }
  }

  async function handleImportDataset() {
    const selected = await openDialog({
      multiple: false,
      filters: [{ name: 'Data files', extensions: ['csv', 'xlsx', 'json', 'parquet'] }],
    })
    if (!selected || typeof selected !== 'string') return
    setImporting(true)
    try {
      const ds = await importFile(selected, projectId)
      addProjectDataset(ds)
      onOpenTab({ id: ds.id, type: 'dataset', resourceId: ds.id, title: ds.name })
      toast.success(`Imported "${ds.name}"`)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : String(err))
    } finally {
      setImporting(false)
    }
  }

  async function handleImportSource(source: DatasetSource) {
    setImporting(true)
    try {
      const ds = await importSource(source, projectId)
      addProjectDataset(ds)
      onOpenTab({ id: ds.id, type: 'dataset', resourceId: ds.id, title: ds.name })
      toast.success(`Connected "${ds.name}"`)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : String(err))
    } finally {
      setImporting(false)
    }
  }

  function openWorkflow(wf: WorkflowType) {
    onOpenTab({ id: wf.id, type: 'workflow', resourceId: wf.id, title: wf.name })
  }

  function openDataset(ds: Dataset) {
    onOpenTab({ id: ds.id, type: 'dataset', resourceId: ds.id, title: ds.name })
  }

  // Workflow edits update the cache without reloading the project list.
  const cachedWorkflows = useWorkflowStore((s) => s.byId)
  const sortedWorkflows = projectWorkflows.map((wf) => {
    const cached = cachedWorkflows[wf.id]
    return cached && cached.version >= wf.version ? cached : wf
  }).sort(
    (a, b) => new Date(b.updatedAt).getTime() - new Date(a.updatedAt).getTime(),
  )
  const sortedDatasets = [...projectDatasets].sort(
    (a, b) => new Date(b.createdAt).getTime() - new Date(a.createdAt).getTime(),
  )
  const lowerSearch = searchQuery.toLowerCase().trim()
  const filteredWorkflows = lowerSearch
    ? sortedWorkflows.filter((wf) => wf.name.toLowerCase().includes(lowerSearch))
    : sortedWorkflows
  const filteredDatasets = lowerSearch
    ? sortedDatasets.filter((ds) => ds.name.toLowerCase().includes(lowerSearch))
    : sortedDatasets

  return (
    <div className="flex flex-col h-full text-xs select-none">
      {/* Project name */}
      <div className="px-3 py-3 border-b border-surface-border">
        <p className="text-2xs text-gray-500 uppercase tracking-wider font-semibold mb-0.5">Project</p>
        <p className="text-gray-200 font-semibold truncate">{activeProject?.name ?? '…'}</p>
      </div>

      {/* Search */}
      <div className="px-3 py-2 border-b border-surface-border">
        <div className="relative flex items-center">
          <Search size={10} className="absolute left-2 text-gray-500 pointer-events-none" aria-hidden />
          <input
            type="search"
            className="w-full h-6 pl-5 pr-6 text-xs bg-surface border border-surface-border/60 rounded text-gray-300 placeholder-gray-700 focus:outline-none focus:border-brand/50 focus:ring-1 focus:ring-brand/20"
            placeholder="Search…"
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            aria-label="Search workflows and datasets"
          />
          {searchQuery && (
            <button
              className="absolute right-1 top-1/2 -translate-y-1/2 text-gray-500 hover:text-gray-300 p-0.5"
              onClick={() => setSearchQuery('')}
              aria-label="Clear search"
            >
              <X size={10} aria-hidden />
            </button>
          )}
        </div>
      </div>

      <div className="flex-1 overflow-y-auto py-2">
        {/* Workflows section */}
        <SectionHeader
          icon={<Workflow size={13} />}
          label="Workflows"
          count={filteredWorkflows.length}
          open={workflowsOpen}
          onToggle={() => setWorkflowsOpen((o) => !o)}
          action={
            <button
              className="icon-btn h-5 w-5"
              onClick={(e) => { e.stopPropagation(); handleNewWorkflow() }}
              title="New workflow"
              disabled={creatingWf}
            >
              {creatingWf ? <Loader2 size={12} className="animate-spin" /> : <Plus size={12} />}
            </button>
          }
        />
        {workflowsOpen && (
          <div className="pb-1">
            {filteredWorkflows.length === 0 ? (
              <EmptyState
                icon={<Layers size={14} />}
                label={lowerSearch ? 'No matching workflows' : 'No workflows yet'}
                action={
                  !lowerSearch && (
                    <button className="btn-ghost text-2xs px-1.5 py-0.5 border border-surface-border mt-1" onClick={handleNewWorkflow}>
                      <Plus size={10} /> New
                    </button>
                  )
                }
              />
            ) : (
              filteredWorkflows.map((wf) => (
                <SidebarItem
                  key={wf.id}
                  icon={<Layers size={13} className="text-brand flex-none" />}
                  label={wf.name}
                  active={activeTabId === wf.id}
                  onClick={() => openWorkflow(wf)}
                  meta={`${(wf.steps ?? []).length} step${(wf.steps ?? []).length === 1 ? '' : 's'}`}
                  confirmingDelete={confirmDeleteWfId === wf.id}
                  onDeleteRequest={(e) => { e.stopPropagation(); setConfirmDeleteWfId(wf.id) }}
                  onConfirmDelete={() => handleDeleteWorkflow(wf.id, wf.name)}
                  onCancelDelete={() => setConfirmDeleteWfId(null)}
                />
              ))
            )}
          </div>
        )}

        {/* Datasets section */}
        <SectionHeader
          icon={<Database size={13} />}
          label="Datasets"
          count={filteredDatasets.length}
          open={datasetsOpen}
          onToggle={() => setDatasetsOpen((o) => !o)}
          action={
            <span className="inline-flex items-center gap-0.5">
              <button
                className="icon-btn h-5 w-5"
                onClick={(e) => { e.stopPropagation(); handleImportDataset() }}
                title="Import file"
                disabled={importing}
              >
                {importing ? <Loader2 size={12} className="animate-spin" /> : <UploadCloud size={12} />}
              </button>
              <button
                className="icon-btn h-5 w-5"
                onClick={(e) => { e.stopPropagation(); setConnectDialogOpen(true) }}
                title="Connect SQL"
                disabled={importing}
              >
                <Database size={12} />
              </button>
            </span>
          }
        />
        {datasetsOpen && (
          <div className="pb-1">
            {filteredDatasets.length === 0 ? (
              <EmptyState
                icon={<Database size={14} />}
                label={lowerSearch ? 'No matching datasets' : 'No datasets yet'}
                action={
                  !lowerSearch && (
                    <div className="mt-1 flex items-center gap-1">
                      <button className="btn-ghost text-2xs px-1.5 py-0.5 border border-surface-border" onClick={handleImportDataset}>
                        <UploadCloud size={10} /> File
                      </button>
                      <button className="btn-ghost text-2xs px-1.5 py-0.5 border border-surface-border" onClick={() => setConnectDialogOpen(true)}>
                        <Database size={10} /> SQL
                      </button>
                    </div>
                  )
                }
              />
            ) : (
              filteredDatasets.map((ds) => (
                <SidebarItem
                  key={ds.id}
                  icon={<Database size={13} className="text-info flex-none" />}
                  label={ds.name}
                  active={activeTabId === ds.id}
                  onClick={() => openDataset(ds)}
                  meta={`${ds.rowCount.toLocaleString()} rows · ${ds.columns.length} cols`}
                  confirmingDelete={confirmDeleteDsId === ds.id}
                  onDeleteRequest={(e) => { e.stopPropagation(); setConfirmDeleteDsId(ds.id) }}
                  onConfirmDelete={() => handleDeleteDataset(ds.id, ds.name)}
                  onCancelDelete={() => setConfirmDeleteDsId(null)}
                />
              ))
            )}
          </div>
        )}
      </div>
      <StorageStatus />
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

// ── Sub-components ──────────────────────────────────────────────────────────

function SectionHeader({
  icon,
  label,
  count,
  open,
  onToggle,
  action,
}: {
  icon: React.ReactNode
  label: string
  count: number
  open: boolean
  onToggle: () => void
  action?: React.ReactNode
}) {
  // A div row, not a button: the action slot holds its own buttons, and
  // <button> may not contain interactive content. The row handles mouse
  // clicks anywhere; the inner button provides keyboard focus/activation
  // (its click bubbles to the row, so it needs no handler of its own).
  return (
    <div
      className="group flex w-full cursor-pointer items-center gap-1.5 px-3 py-1.5 text-gray-500 transition-colors hover:bg-surface-overlay/50 hover:text-gray-300"
      onClick={onToggle}
    >
      <button
        type="button"
        className="flex flex-1 items-center gap-1.5 text-left"
        aria-expanded={open}
      >
        <span className="flex-none text-gray-500">{icon}</span>
        <span className="flex-1 font-semibold text-2xs uppercase tracking-wider">{label}</span>
        <span className="text-2xs text-gray-500 tabular-nums">{count}</span>
      </button>
      {action && (
        <span
          className="opacity-0 transition-opacity group-focus-within:opacity-100 group-hover:opacity-100"
          onClick={(e) => e.stopPropagation()}
        >
          {action}
        </span>
      )}
      {open ? <ChevronDown size={11} aria-hidden /> : <ChevronRight size={11} aria-hidden />}
    </div>
  )
}

function SidebarItem({
  icon,
  label,
  active,
  onClick,
  meta,
  confirmingDelete,
  onDeleteRequest,
  onConfirmDelete,
  onCancelDelete,
}: {
  icon: React.ReactNode
  label: string
  active: boolean
  onClick: () => void
  meta?: string
  confirmingDelete?: boolean
  onDeleteRequest?: (e: React.MouseEvent) => void
  onConfirmDelete?: () => void
  onCancelDelete?: () => void
}) {
  if (confirmingDelete) {
    return (
      <div className="mx-2 my-0.5 rounded border border-danger/30 bg-danger/[0.08] px-2.5 py-1.5 text-2xs">
        <p className="font-semibold text-danger mb-1 truncate">Delete "{label}"?</p>
        <div className="flex gap-1.5">
          <button
            className="btn-danger text-2xs px-2 py-0.5"
            onClick={(e) => { e.stopPropagation(); onConfirmDelete?.() }}
          >
            Delete
          </button>
          <button
            className="btn-ghost text-2xs px-2 py-0.5 border border-surface-border"
            onClick={(e) => { e.stopPropagation(); onCancelDelete?.() }}
          >
            Cancel
          </button>
        </div>
      </div>
    )
  }

  return (
    <div
      className={`
        group flex w-full items-center gap-2 transition-colors
        ${active
          ? 'bg-brand/10 text-gray-100 border-r-2 border-brand'
          : 'text-gray-400 hover:bg-surface-overlay/50 hover:text-gray-200'}
      `}
    >
      <button
        type="button"
        className="flex min-w-0 flex-1 items-center gap-2 py-1.5 pl-5 text-left"
        onClick={onClick}
        title={label}
      >
        {icon}
        <span className="min-w-0 flex-1">
          <span className="block truncate text-xs">{label}</span>
          {meta && <span className="block truncate text-xs tabular-nums text-gray-500">{meta}</span>}
        </span>
      </button>
      {onDeleteRequest && (
        <button
          type="button"
          aria-label={`Delete ${label}`}
          className="mr-1.5 flex h-5 w-5 flex-none items-center justify-center rounded text-gray-500 opacity-0 pointer-events-none transition-colors hover:bg-danger/20 hover:text-danger focus:opacity-100 focus:pointer-events-auto group-focus-within:opacity-100 group-focus-within:pointer-events-auto group-hover:opacity-100 group-hover:pointer-events-auto"
          onClick={onDeleteRequest}
        >
          <Trash2 size={11} aria-hidden />
        </button>
      )}
    </div>
  )
}

function EmptyState({
  icon,
  label,
  action,
}: {
  icon: React.ReactNode
  label: string
  action?: React.ReactNode
}) {
  return (
    <div className="flex flex-col items-center gap-1 px-3 py-4 text-center">
      <span className="text-gray-500">{icon}</span>
      <p className="text-2xs text-gray-500">{label}</p>
      {action}
    </div>
  )
}

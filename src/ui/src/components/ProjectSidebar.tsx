import { useEffect, useState } from 'react'
import { open as openDialog } from '@tauri-apps/plugin-dialog'
import {
  ChevronDown,
  ChevronRight,
  Database,
  Layers,
  Loader2,
  Plus,
  UploadCloud,
  Workflow,
} from 'lucide-react'
import { useProjectStore } from '../store/projectStore'
import { useDatasetStore } from '../store/datasetStore'
import type { Dataset, Workflow as WorkflowType } from '../types'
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
    addProjectDataset,
  } = useProjectStore()
  const { importFile } = useDatasetStore()

  const [workflowsOpen, setWorkflowsOpen] = useState(true)
  const [datasetsOpen, setDatasetsOpen] = useState(true)
  const [importing, setImporting] = useState(false)
  const [creatingWf, setCreatingWf] = useState(false)

  useEffect(() => {
    loadProjectWorkflows(projectId)
    loadProjectDatasets(projectId)
  }, [projectId, loadProjectWorkflows, loadProjectDatasets])

  async function handleNewWorkflow() {
    setCreatingWf(true)
    try {
      const wf = await createWorkflowInProject(projectId, 'New Workflow')
      onOpenTab({ id: wf.id, type: 'workflow', resourceId: wf.id, title: wf.name })
    } finally {
      setCreatingWf(false)
    }
  }

  async function handleImportDataset() {
    const selected = await openDialog({
      multiple: false,
      filters: [{ name: 'Data files', extensions: ['csv', 'xlsx', 'json'] }],
    })
    if (!selected || typeof selected !== 'string') return
    setImporting(true)
    try {
      const ds = await importFile(selected, projectId)
      addProjectDataset(ds)
      onOpenTab({ id: ds.id, type: 'dataset', resourceId: ds.id, title: ds.name })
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

  const sortedWorkflows = [...projectWorkflows].sort(
    (a, b) => new Date(b.updatedAt).getTime() - new Date(a.updatedAt).getTime(),
  )

  return (
    <div className="flex flex-col h-full text-xs select-none">
      {/* Project name */}
      <div className="px-3 py-3 border-b border-surface-border">
        <p className="text-2xs text-gray-600 uppercase tracking-wider font-semibold mb-0.5">Project</p>
        <p className="text-gray-200 font-semibold truncate">{activeProject?.name ?? '…'}</p>
      </div>

      <div className="flex-1 overflow-y-auto py-2">
        {/* Workflows section */}
        <SectionHeader
          icon={<Workflow size={13} />}
          label="Workflows"
          count={sortedWorkflows.length}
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
            {sortedWorkflows.length === 0 ? (
              <EmptyState
                icon={<Layers size={14} />}
                label="No workflows yet"
                action={
                  <button className="btn-ghost text-2xs px-1.5 py-0.5 border border-surface-border mt-1" onClick={handleNewWorkflow}>
                    <Plus size={10} /> New
                  </button>
                }
              />
            ) : (
              sortedWorkflows.map((wf) => (
                <SidebarItem
                  key={wf.id}
                  icon={<Layers size={13} className="text-brand flex-none" />}
                  label={wf.name}
                  active={activeTabId === wf.id}
                  onClick={() => openWorkflow(wf)}
                  meta={`${(wf.steps ?? []).length} steps`}
                />
              ))
            )}
          </div>
        )}

        {/* Datasets section */}
        <SectionHeader
          icon={<Database size={13} />}
          label="Datasets"
          count={projectDatasets.length}
          open={datasetsOpen}
          onToggle={() => setDatasetsOpen((o) => !o)}
          action={
            <button
              className="icon-btn h-5 w-5"
              onClick={(e) => { e.stopPropagation(); handleImportDataset() }}
              title="Import dataset"
              disabled={importing}
            >
              {importing ? <Loader2 size={12} className="animate-spin" /> : <UploadCloud size={12} />}
            </button>
          }
        />
        {datasetsOpen && (
          <div className="pb-1">
            {projectDatasets.length === 0 ? (
              <EmptyState
                icon={<Database size={14} />}
                label="No datasets yet"
                action={
                  <button className="btn-ghost text-2xs px-1.5 py-0.5 border border-surface-border mt-1" onClick={handleImportDataset}>
                    <UploadCloud size={10} /> Import
                  </button>
                }
              />
            ) : (
              projectDatasets.map((ds) => (
                <SidebarItem
                  key={ds.id}
                  icon={<Database size={13} className="text-info flex-none" />}
                  label={ds.name}
                  active={activeTabId === ds.id}
                  onClick={() => openDataset(ds)}
                  meta={`${ds.rowCount.toLocaleString()} rows`}
                />
              ))
            )}
          </div>
        )}
      </div>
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
  return (
    <button
      className="flex w-full items-center gap-1.5 px-3 py-1.5 text-gray-500 hover:text-gray-300 hover:bg-surface-overlay/50 transition-colors group"
      onClick={onToggle}
    >
      <span className="flex-none text-gray-600">{icon}</span>
      <span className="flex-1 text-left font-semibold text-2xs uppercase tracking-wider">{label}</span>
      <span className="text-2xs text-gray-700 tabular-nums">{count}</span>
      {action && (
        <span
          className="opacity-0 group-hover:opacity-100 transition-opacity"
          onClick={(e) => e.stopPropagation()}
        >
          {action}
        </span>
      )}
      {open ? <ChevronDown size={11} /> : <ChevronRight size={11} />}
    </button>
  )
}

function SidebarItem({
  icon,
  label,
  active,
  onClick,
  meta,
}: {
  icon: React.ReactNode
  label: string
  active: boolean
  onClick: () => void
  meta?: string
}) {
  return (
    <button
      className={`
        flex w-full items-center gap-2 pl-5 pr-3 py-1.5 text-left transition-colors
        ${active
          ? 'bg-brand/10 text-gray-100 border-r-2 border-brand'
          : 'text-gray-400 hover:bg-surface-overlay/50 hover:text-gray-200'}
      `}
      onClick={onClick}
      title={label}
    >
      {icon}
      <span className="flex-1 truncate text-xs">{label}</span>
      {meta && <span className="text-2xs text-gray-700 tabular-nums flex-none">{meta}</span>}
    </button>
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
      <span className="text-gray-700">{icon}</span>
      <p className="text-2xs text-gray-600">{label}</p>
      {action}
    </div>
  )
}

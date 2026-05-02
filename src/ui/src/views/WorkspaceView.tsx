import { useEffect, useState } from 'react'
import { open as openDialog } from '@tauri-apps/plugin-dialog'
import {
  ArrowLeft,
  Database,
  Layers,
  Pencil,
  Plus,
  UploadCloud,
  X,
} from 'lucide-react'
import { WorkflowView } from './WorkflowView'
import { DatasetExplorer } from './DatasetExplorer'
import { ProjectSidebar } from '../components/ProjectSidebar'
import { useProjectStore } from '../store/projectStore'
import { useDatasetStore } from '../store/datasetStore'
import { useTabStore } from '../store/tabStore'
import type { Tab } from '../store/tabStore'

interface Props {
  projectId: string
  onBack: () => void
}

/**
 * Multi-tab workbench for a project.
 *
 * ┌─────────────────────────────────────────────────────────────────┐
 * │  [← Home]  Project Name                 [+ Workflow] [Import]  │
 * ├────────────┬────────────────────────────────────────────────────┤
 * │  Project   │  ╔══[Tab A]══[Tab B]══[Tab C]══[+]╗               │
 * │  Sidebar   │  ║                                 ║               │
 * │  Workflows │  ║  Tab content                    ║               │
 * │  Datasets  │  ║  (WorkflowView or DatasetExplorer)              │
 * │            │  ╚═════════════════════════════════╝               │
 * └────────────┴────────────────────────────────────────────────────┘
 */
export function WorkspaceView({ projectId, onBack }: Props) {
  const { activeProject, loadProject, updateProject, createWorkflowInProject } = useProjectStore()
  const { importFile, datasets } = useDatasetStore()
  const { tabs, activeTabId, openTab, closeTab, setActiveTab, closeAll } = useTabStore()
  const [editingName, setEditingName] = useState(false)
  const [nameValue, setNameValue] = useState('')
  const [importError, setImportError] = useState<string | null>(null)

  useEffect(() => {
    loadProject(projectId)
    // Reset tabs when switching projects.
    closeAll()
  }, [projectId, loadProject, closeAll])

  useEffect(() => {
    if (activeProject) setNameValue(activeProject.name)
  }, [activeProject])

  async function commitNameEdit() {
    setEditingName(false)
    const trimmed = nameValue.trim()
    if (trimmed && trimmed !== activeProject?.name) {
      await updateProject(projectId, { name: trimmed })
    }
  }

  async function handleNewWorkflow() {
    const wf = await createWorkflowInProject(projectId, 'New Workflow')
    openTab({ id: wf.id, type: 'workflow', resourceId: wf.id, title: wf.name })
  }

  async function handleImportDataset() {
    const selected = await openDialog({
      multiple: false,
      filters: [{ name: 'Data files', extensions: ['csv', 'xlsx', 'json'] }],
    })
    if (!selected || typeof selected !== 'string') return
    setImportError(null)
    try {
      const ds = await importFile(selected, projectId)
      openTab({ id: ds.id, type: 'dataset', resourceId: ds.id, title: ds.name })
    } catch (err) {
      setImportError(err instanceof Error ? err.message : String(err))
    }
  }

  const activeTab = tabs.find((t) => t.id === activeTabId) ?? null

  return (
    <div className="h-full flex flex-col overflow-hidden bg-surface">
      {/* ── Top bar ───────────────────────────────────────────────────── */}
      <header className="flex-none h-12 flex items-center gap-2 px-4 border-b border-surface-border bg-surface-raised/95 backdrop-blur-sm shadow-sm shadow-black/25 z-20">
        <button
          className="btn-ghost text-xs px-2 py-1 flex-shrink-0"
          onClick={onBack}
        >
          <ArrowLeft size={13} aria-hidden />
          Home
        </button>

        <span className="h-5 w-px bg-surface-border flex-none" aria-hidden />

        {editingName ? (
          <form
            onSubmit={(e) => { e.preventDefault(); commitNameEdit() }}
            className="flex items-center min-w-0"
          >
            <input
              autoFocus
              className="field-input w-40 py-0.5 text-sm font-semibold"
              value={nameValue}
              onChange={(e) => setNameValue(e.target.value)}
              onBlur={commitNameEdit}
              onKeyDown={(e) => {
                if (e.key === 'Escape') {
                  setEditingName(false)
                  setNameValue(activeProject?.name ?? '')
                }
              }}
            />
          </form>
        ) : (
          <button
            className="group inline-flex max-w-[200px] items-center gap-1.5 rounded px-1 py-0.5 text-sm font-semibold text-gray-100 hover:text-brand transition-colors min-w-0"
            onClick={() => setEditingName(true)}
            title="Click to rename project"
          >
            <span className="truncate">{activeProject?.name ?? '…'}</span>
            <Pencil size={11} className="text-gray-600 opacity-0 group-hover:opacity-100 transition-opacity flex-none" aria-hidden />
          </button>
        )}

        <div className="flex-1" />

        {importError && (
          <span className="text-xs text-danger truncate max-w-[200px]" title={importError}>
            {importError}
          </span>
        )}

        <button className="btn-ghost text-xs px-2 py-1" onClick={handleImportDataset}>
          <UploadCloud size={13} aria-hidden />
          Import dataset
        </button>
        <button className="btn-primary text-xs px-2.5 py-1.5" onClick={handleNewWorkflow}>
          <Plus size={13} aria-hidden />
          New workflow
        </button>
      </header>

      {/* ── Body: sidebar + content ───────────────────────────────────── */}
      <div className="flex flex-1 overflow-hidden">

        {/* Project sidebar */}
        <aside className="flex-none w-56 border-r border-surface-border overflow-y-auto bg-gradient-to-b from-surface-raised/40 to-surface/20">
          <ProjectSidebar
            projectId={projectId}
            onOpenTab={openTab}
            activeTabId={activeTabId}
          />
        </aside>

        {/* Tab area */}
        <div className="flex flex-col flex-1 overflow-hidden min-w-0">

          {/* Tab strip */}
          <div className="flex-none flex items-center border-b border-surface-border bg-surface-raised/50 overflow-x-auto">
            {tabs.map((tab) => (
              <TabButton
                key={tab.id}
                tab={tab}
                active={tab.id === activeTabId}
                datasets={datasets}
                onClick={() => setActiveTab(tab.id)}
                onClose={() => closeTab(tab.id)}
              />
            ))}
            {/* New tab shortcut buttons */}
            <div className="flex items-center gap-1 ml-1 px-2 border-l border-surface-border/50 flex-none">
              <button
                className="icon-btn h-6 w-6"
                onClick={handleNewWorkflow}
                title="New workflow tab"
              >
                <Plus size={12} aria-hidden />
              </button>
            </div>

            {/* Empty state hint when no tabs are open */}
            {tabs.length === 0 && (
              <div className="flex items-center gap-3 px-4 py-2 text-xs text-gray-600">
                <span>Open a workflow or dataset from the sidebar →</span>
              </div>
            )}
          </div>

          {/* Tab content */}
          <div className="flex-1 overflow-hidden">
            {!activeTab && (
              <EmptyWorkspace
                onNewWorkflow={handleNewWorkflow}
                onImportDataset={handleImportDataset}
              />
            )}
            {activeTab?.type === 'workflow' && (
              <WorkflowView
                key={activeTab.id}
                workflowId={activeTab.resourceId}
              />
            )}
            {activeTab?.type === 'dataset' && (
              <DatasetExplorer
                key={activeTab.id}
                datasetId={activeTab.resourceId}
              />
            )}
          </div>
        </div>
      </div>
    </div>
  )
}

// ── Sub-components ──────────────────────────────────────────────────────────

function TabButton({
  tab,
  active,
  datasets,
  onClick,
  onClose,
}: {
  tab: Tab
  active: boolean
  datasets: Record<string, { name: string }>
  onClick: () => void
  onClose: () => void
}) {
  const Icon = tab.type === 'dataset' ? Database : Layers
  const iconCls = tab.type === 'dataset' ? 'text-info' : 'text-brand'

  return (
    <button
      role="tab"
      aria-selected={active}
      className={`
        group flex items-center gap-1.5 px-3 py-2 text-xs font-medium border-r border-surface-border/50
        min-w-0 max-w-[180px] flex-none transition-colors
        ${active
          ? 'bg-surface text-gray-100 border-b-2 border-b-brand'
          : 'bg-surface-raised/30 text-gray-500 hover:text-gray-200 hover:bg-surface-raised/60'}
      `}
      onClick={onClick}
    >
      <Icon size={12} className={`${iconCls} flex-none`} aria-hidden />
      <span className="truncate flex-1">{tab.title}</span>
      <span
        role="button"
        tabIndex={0}
        aria-label={`Close ${tab.title}`}
        className="flex-none h-4 w-4 flex items-center justify-center rounded opacity-0 group-hover:opacity-100 hover:bg-surface-overlay transition-opacity"
        onClick={(e) => { e.stopPropagation(); onClose() }}
        onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); e.stopPropagation(); onClose() } }}
      >
        <X size={10} aria-hidden />
      </span>
    </button>
  )
}

function EmptyWorkspace({
  onNewWorkflow,
  onImportDataset,
}: {
  onNewWorkflow: () => void
  onImportDataset: () => void
}) {
  return (
    <div className="flex flex-col items-center justify-center h-full gap-6 text-gray-600 px-8">
      <div className="text-center max-w-xs">
        <p className="text-sm font-semibold text-gray-400 mb-1">Nothing open yet</p>
        <p className="text-xs text-gray-600">
          Select a workflow or dataset from the sidebar, or start fresh below.
        </p>
      </div>
      <div className="flex gap-3">
        <button className="btn-ghost border border-surface-border text-xs px-3 py-2" onClick={onNewWorkflow}>
          <Layers size={14} className="text-brand" aria-hidden />
          New workflow
        </button>
        <button className="btn-ghost border border-surface-border text-xs px-3 py-2" onClick={onImportDataset}>
          <UploadCloud size={14} className="text-info" aria-hidden />
          Import dataset
        </button>
      </div>
    </div>
  )
}

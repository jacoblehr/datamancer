import { Fragment, useCallback, useEffect, useRef, useState } from 'react'
import { open as openDialog } from '@tauri-apps/plugin-dialog'
import {
  ArrowLeft,
  ChevronDown,
  Columns3,
  Eye,
  Play,
  Database,
  FileDown,
  GraduationCap,
  Moon,
  PanelLeftClose,
  PanelLeftOpen,
  Sun,
  Layers,
  Pencil,
  Plus,
  Search,
  UploadCloud,
  X,
} from 'lucide-react'
import { WorkflowView } from './WorkflowView'
import { sampleTitle } from './HomeView'
import { DatasetExplorer } from './DatasetExplorer'
import { isTabKey } from '../lib/keys'
import { ProjectSidebar } from '../components/ProjectSidebar'
import { ImportDatasetDialog } from '../components/ImportDatasetDialog'
import { useProjectStore } from '../store/projectStore'
import { FileImportOptions, supportsImportPreview } from '../components/FileImportOptions'
import { useDatasetStore } from '../store/datasetStore'
import { useTabStore } from '../store/tabStore'
import { useToast } from '../components/ToastProvider'
import { workflowApi } from '../api/workflow'
import { projectApi } from '../api/project'
import { useResizable } from '../hooks/useResizable'
import { useNarrowWindow } from '../hooks/useNarrowWindow'
import { SettingsMenu } from '../components/SettingsMenu'
import { getThemePreference, setThemePreference } from '../lib/theme'
import { ConfirmDialog, Dialog } from '../components/Dialog'
import type { Dataset, DatasetSource, ProjectOverview, Workflow as WorkflowType, WorkflowHealth } from '../types'
import { RunHealth } from '../components/RunHealth'
import type { Tab } from '../store/tabStore'
import { errorMessage } from '../lib/errors'
import { matchesQuery, usePaletteStore, type PaletteCommand } from '../store/paletteStore'
import { matchStepTargets } from './workflow/stepDraftCommands'
import { datasetsDir } from '../lib/projectFolders'

interface Props {
  projectId: string
  initialTab?: Tab | null
  onBack: () => void
  /** Install and open the sample project. */
  onOpenSample?: () => Promise<void>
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
const MAX_VISIBLE_TABS = 8

export function WorkspaceView({ projectId, initialTab, onBack, onOpenSample }: Props) {
  const {
    activeProject,
    projectWorkflows,
    projectDatasets,
    loadProject,
    loadProjectWorkflows,
    loadProjectDatasets,
    updateProject,
    createWorkflowInProject,
    addProjectDataset,
  } = useProjectStore()
  const importFile = useDatasetStore((s) => s.importFile)
  const importSource = useDatasetStore((s) => s.importSource)
  const [importPreviewPath, setImportPreviewPath] = useState<string | null>(null)
  const { tabs, activeTabId, openTab, closeTab, setActiveTab, switchProject, pruneTabs, dirty } = useTabStore()
  const toast = useToast()
  const [editingName, setEditingName] = useState(false)
  const [nameValue, setNameValue] = useState('')
  const [connectDialogOpen, setConnectDialogOpen] = useState(false)
  const [commandOpen, setCommandOpen] = useState(false)
  const [overflowOpen, setOverflowOpen] = useState(false)
  const [importOpen, setImportOpen] = useState(false)
  const importButtonRef = useRef<HTMLButtonElement>(null)
  /** Escape closes the Import menu and returns focus to its button. */
  function closeImportOnEscape(e: React.KeyboardEvent) {
    if (e.key !== 'Escape' || !importOpen) return
    e.stopPropagation()
    setImportOpen(false)
    importButtonRef.current?.focus()
  }
  const [sidebarPreferCollapsed, setSidebarCollapsed] = useState(() => {
    try { return localStorage.getItem('workspace-sidebar-collapsed') === '1' } catch { return false }
  })
  // A narrow window gives the workbench the room: the sidebar starts hidden
  // there, and showing it lasts until the window widens again.
  const narrowWindow = useNarrowWindow()
  const [narrowSidebarOpen, setNarrowSidebarOpen] = useState(false)
  useEffect(() => { if (!narrowWindow) setNarrowSidebarOpen(false) }, [narrowWindow])
  const sidebarCollapsed = narrowWindow ? !narrowSidebarOpen : sidebarPreferCollapsed
  function toggleSidebar() {
    if (narrowWindow) { setNarrowSidebarOpen((open) => !open); return }
    setSidebarCollapsed((collapsed) => {
      try { localStorage.setItem('workspace-sidebar-collapsed', collapsed ? '0' : '1') } catch { /* preference only */ }
      return !collapsed
    })
  }
  const [confirmClose, setConfirmClose] = useState<Tab | null>(null)
  const initialTabRef = useRef<string | null>(null)
  const overflowRef = useRef<HTMLDivElement>(null)
  const sqlDraftRef = useRef<{ sourceType: 'sqlite'; dsn: string; filePath: string } | null>(null)
  const sidebar = useResizable({ storageKey: 'workspace-sidebar-width', initial: 224, min: 160, max: 360, axis: 'x', label: 'Resize project sidebar' })
  const sidebarWidth = sidebar.size

  useEffect(() => {
    // Each project keeps its own tabs; restore them, then open any requested tab.
    switchProject(projectId)
    if (initialTab && initialTabRef.current !== `${projectId}:${initialTab.id}`) {
      openTab(initialTab)
      initialTabRef.current = `${projectId}:${initialTab.id}`
    }
  }, [projectId, initialTab, switchProject, openTab])

  useEffect(() => {
    const load = new AbortController()
    const { signal } = load
    const restoredTabs = new Set(useTabStore.getState().tabs.map((tab) => tab.id))
    void loadProject(projectId, signal)
    const datasetsLoaded = loadProjectDatasets(projectId, signal)
    void loadProjectWorkflows(projectId, signal).then(async (workflows) => {
      // A failed load is not an empty project. Only prune tabs that existed
      // when this load started, not workflows opened or created meanwhile.
      if (signal.aborted || !workflows) return
      const workflowIds = new Set(workflows.map((workflow) => workflow.id))
      pruneTabs((tab) => tab.type !== 'workflow' || !restoredTabs.has(tab.id) || workflowIds.has(tab.resourceId))
      // A project with data and no workflow opens on its data, not an empty overview.
      await datasetsLoaded
      if (signal.aborted || workflows.length || useTabStore.getState().tabs.length) return
      const dataset = useProjectStore.getState().projectDatasets.find((d) => d.projectId === projectId)
      if (dataset) openTab({ id: dataset.id, type: 'dataset', resourceId: dataset.id, title: dataset.name })
    })
    return () => load.abort()
  }, [projectId, loadProject, loadProjectDatasets, loadProjectWorkflows, pruneTabs, openTab])

  /** Close a tab, asking first when it has unsaved step edits. */
  const requestCloseTab = useCallback((id: string) => {
    const tab = useTabStore.getState().tabs.find((t) => t.id === id)
    if (tab && useTabStore.getState().dirty[id]) setConfirmClose(tab)
    else closeTab(id)
  }, [closeTab])

  useEffect(() => {
    if (activeProject) setNameValue(activeProject.name)
  }, [activeProject])

  // ── Keyboard shortcuts ──────────────────────────────────────────────────
  useEffect(() => {
    function handleKey(e: KeyboardEvent) {
      const ctrl = e.ctrlKey || e.metaKey
      // A modal dialog owns the keyboard: no palette, tab switch or close behind it.
      if (document.querySelector('[aria-modal="true"]')) {
        if (ctrl && ['k', 'p', 'w'].includes(e.key.toLowerCase())) e.preventDefault()
        return
      }
      // Ignore if focus is inside a form field.
      const tag = (e.target as Element)?.tagName
      if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return

      if (ctrl && e.key === 'w') {
        e.preventDefault()
        if (activeTabId) requestCloseTab(activeTabId)
        return
      }
      if (ctrl && ['k', 'p'].includes(e.key.toLowerCase())) {
        e.preventDefault()
        setCommandOpen(true)
        return
      }
      if (ctrl && isTabKey(e)) {
        e.preventDefault()
        if (tabs.length < 2) return
        const idx = tabs.findIndex((t) => t.id === activeTabId)
        const next = e.shiftKey
          ? tabs[(idx - 1 + tabs.length) % tabs.length]
          : tabs[(idx + 1) % tabs.length]
        setActiveTab(next.id)
        return
      }
    }
    window.addEventListener('keydown', handleKey)
    return () => window.removeEventListener('keydown', handleKey)
  }, [tabs, activeTabId, requestCloseTab, setActiveTab])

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
      defaultPath: datasetsDir(activeProject),
      filters: [{ name: 'Data files', extensions: ['csv', 'tsv', 'xlsx', 'json', 'parquet'] }],
    })
    if (!selected || typeof selected !== 'string') return
    if (supportsImportPreview(selected)) {
      setImportPreviewPath(selected)
      return
    }
    try {
      const ds = await importFile(selected, projectId)
      addProjectDataset(ds)
      openTab({ id: ds.id, type: 'dataset', resourceId: ds.id, title: ds.name })
      toast.success(`Imported "${ds.name}"`)
    } catch (err) {
      toast.error(errorMessage(err))
    }
  }

  async function handleImportWorkflow() {
    const selected = await openDialog({
      multiple: false,
      filters: [{ name: 'Workflow recipes', extensions: ['yaml', 'yml'] }],
    })
    if (!selected || typeof selected !== 'string') return
    try {
      const wf = await workflowApi.importWorkflow(selected, projectId)
      openTab({ id: wf.id, type: 'workflow', resourceId: wf.id, title: wf.name })
      await loadProjectWorkflows(projectId)
      toast.success(`Imported workflow "${wf.name}"`)
    } catch (err) {
      toast.error(errorMessage(err))
    }
  }

  async function handleImportSource(source: DatasetSource) {
    try {
      const ds = await importSource(source, projectId)
      addProjectDataset(ds)
      openTab({ id: ds.id, type: 'dataset', resourceId: ds.id, title: ds.name })
      toast.success(`Connected "${ds.name}"`)
    } catch (err) {
      toast.error(errorMessage(err))
    }
  }

  const activeTab = tabs.find((t) => t.id === activeTabId) ?? null

  const visibleTabs = tabs.length > MAX_VISIBLE_TABS ? tabs.slice(0, MAX_VISIBLE_TABS - 1) : tabs
  const hiddenTabs = tabs.length > MAX_VISIBLE_TABS ? tabs.slice(MAX_VISIBLE_TABS - 1) : []

  return (
    <div className="h-full flex flex-col overflow-hidden bg-surface">
      {/* ── Header: project, tabs, actions (one row) ───────────────────── */}
      {/* Above the workbench's own header, so its menus (Import, tab overflow) are never drawn underneath it. */}
      <header className="relative z-40 flex-none flex h-10 items-stretch border-b border-surface-border bg-surface-raised">
        <div className="flex flex-none items-center gap-1 pl-2 pr-2" style={{ minWidth: sidebarCollapsed ? undefined : sidebarWidth, maxWidth: sidebarCollapsed ? 280 : Math.max(sidebarWidth, 340) }}>
          <button className="btn-ghost flex-none whitespace-nowrap px-1.5 py-1 text-xs" onClick={onBack}>
            <ArrowLeft size={14} aria-hidden />
            Back to Home
          </button>
          <button
            className="icon-btn flex-none"
            onClick={toggleSidebar}
            title={sidebarCollapsed ? 'Show project sidebar' : 'Hide project sidebar'}
            aria-label={sidebarCollapsed ? 'Show project sidebar' : 'Hide project sidebar'}
            aria-expanded={!sidebarCollapsed}
          >
            {sidebarCollapsed ? <PanelLeftOpen size={14} aria-hidden /> : <PanelLeftClose size={14} aria-hidden />}
          </button>
          {editingName ? (
            <form onSubmit={(e) => { e.preventDefault(); commitNameEdit() }} className="flex min-w-0 flex-1 items-center">
              <input
                autoFocus
                aria-label="Project name"
                className="field-input py-0.5 text-sm font-semibold"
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
              className="group inline-flex min-w-0 flex-1 items-center gap-1.5 rounded px-1 py-0.5 text-sm font-semibold text-gray-100 transition-colors hover:text-brand"
              onClick={() => setEditingName(true)}
              title={activeProject ? `${activeProject.name} (click to rename)` : 'Rename project'}
              aria-label={activeProject ? `Project ${activeProject.name}, rename` : 'Rename project'}
            >
              <span className="truncate">{activeProject ? (activeProject.sample ? sampleTitle(activeProject.name) : activeProject.name) : '…'}</span>
              <Pencil size={11} className="flex-none text-gray-500 opacity-0 transition-opacity group-hover:opacity-100 group-focus-visible:opacity-100" aria-hidden />
            </button>
          )}
        </div>

        <div className="flex min-w-0 flex-1 items-stretch overflow-x-auto border-l border-surface-border" role="tablist" aria-label="Open workflows and datasets">
          {visibleTabs.map((tab) => (
            <TabButton
              key={tab.id}
              tab={tab}
              active={tab.id === activeTabId}
              unsaved={Boolean(dirty[tab.id])}
              onClick={() => setActiveTab(tab.id)}
              onClose={() => requestCloseTab(tab.id)}
            />
          ))}
          {hiddenTabs.length > 0 && (
            <div
              ref={overflowRef}
              className="relative flex flex-none"
              onBlur={(e) => {
                if (!overflowRef.current?.contains(e.relatedTarget as Node | null)) setOverflowOpen(false)
              }}
            >
              <button
                className={`flex items-center gap-1 border-r border-surface-border/50 px-3 text-xs transition-colors ${
                  hiddenTabs.some((t) => t.id === activeTabId) ? 'bg-surface text-gray-100' : 'text-gray-400 hover:text-gray-200'
                }`}
                onClick={() => setOverflowOpen((o) => !o)}
                aria-haspopup="menu"
                aria-expanded={overflowOpen}
              >
                +{hiddenTabs.length} more
              </button>
              {overflowOpen && (
                <div className="menu absolute left-0 top-full z-30 mt-0.5 max-h-64 min-w-48 overflow-y-auto" role="menu">
                  {hiddenTabs.map((tab) => {
                    const Icon = tab.type === 'dataset' ? Database : Layers
                    return (
                      <button
                        key={tab.id}
                        role="menuitem"
                        className={`menu-item ${tab.id === activeTabId ? 'text-brand' : ''}`}
                        onClick={() => { setActiveTab(tab.id); setOverflowOpen(false) }}
                      >
                        <Icon size={12} aria-hidden />
                        <span className="truncate">{tab.title}</span>
                      </button>
                    )
                  })}
                </div>
              )}
            </div>
          )}
        </div>

        <div className="flex flex-none items-center gap-1 px-2">
          <SettingsMenu />
          <button className="btn-ghost px-2 py-1 text-xs" onClick={() => setCommandOpen(true)} title="Command palette (Ctrl+K)">
            <Search size={13} aria-hidden />
            <span className="hidden xl:inline">Search</span>
            <kbd className="kbd hidden xl:inline-flex">Ctrl K</kbd>
          </button>
          <div
            className="relative"
            onBlur={(e) => { if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setImportOpen(false) }}
          >
            <button ref={importButtonRef} className="btn-ghost px-2 py-1 text-xs" onKeyDown={closeImportOnEscape} onClick={() => setImportOpen((o) => !o)} aria-haspopup="menu" aria-expanded={importOpen}>
              <UploadCloud size={13} aria-hidden />
              <span className="hidden lg:inline">Import</span>
              <ChevronDown size={12} aria-hidden />
            </button>
            {importOpen && (
              <div className="menu absolute right-0 top-full z-30 mt-1 min-w-56" role="menu" tabIndex={-1} onKeyDown={closeImportOnEscape}>
                <button role="menuitem" className="menu-item" onClick={() => { setImportOpen(false); void handleImportDataset() }}>
                  <UploadCloud size={13} className="text-info" aria-hidden /> Data file (CSV, XLSX, JSON, Parquet)…
                </button>
                <button role="menuitem" className="menu-item" onClick={() => { setImportOpen(false); setConnectDialogOpen(true) }}>
                  <Database size={13} className="text-info" aria-hidden /> SQL table or query…
                </button>
                <button role="menuitem" className="menu-item" onClick={() => { setImportOpen(false); void handleImportWorkflow() }}>
                  <FileDown size={13} className="text-brand" aria-hidden /> Workflow recipe (YAML)…
                </button>
              </div>
            )}
          </div>
          <button className="btn-ghost border border-surface-border px-2.5 py-1 text-xs" onClick={handleNewWorkflow}>
            <Plus size={13} aria-hidden />
            <span className="hidden lg:inline">New workflow</span>
          </button>
        </div>
      </header>

      {/* ── Body: sidebar + content ───────────────────────────────────── */}
      <div className="flex flex-1 overflow-hidden">

        {/* Project sidebar — resizable, collapsible */}
        {!sidebarCollapsed && (<>
        <div
          className="flex-none border-r border-surface-border overflow-y-auto bg-surface-raised/30"
          style={{ width: sidebarWidth, minWidth: sidebarWidth }}
        >
          <ProjectSidebar
            projectId={projectId}
            onOpenTab={openTab}
            activeTabId={activeTabId}
          />
        </div>
        <div className="flex-none w-1 cursor-col-resize hover:bg-brand/40 focus-visible:bg-brand/60 focus-visible:outline-none active:bg-brand/60 transition-colors z-10" {...sidebar.handleProps} />
        </>)}

        {/* Tab area */}
        <div className="flex flex-col flex-1 overflow-hidden min-w-0">
          {/* Tab content */}
          <div className="flex-1 overflow-hidden">
            {!activeTab && (
              <EmptyWorkspace
                projectId={projectId}
                onOpenWorkflow={(wf) => openTab({ id: wf.id, type: 'workflow', resourceId: wf.id, title: wf.name })}
                onImportDataset={handleImportDataset}
                onConnectSQL={() => setConnectDialogOpen(true)}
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

      {importPreviewPath && (
        <FileImportOptions key={importPreviewPath} path={importPreviewPath} onClose={() => setImportPreviewPath(null)}
          onImport={async (source) => {
            const ds = await importSource(source, projectId)
            addProjectDataset(ds)
            openTab({ id: ds.id, type: 'dataset', resourceId: ds.id, title: ds.name })
            toast.success(`Imported "${ds.name}"`)
          }} />
      )}
      <ImportDatasetDialog
        open={connectDialogOpen}
        onClose={() => setConnectDialogOpen(false)}
        onImport={handleImportSource}
        initialDraft={sqlDraftRef.current}
        onDraftChange={(d) => { sqlDraftRef.current = d }}
      />
      <CommandPalette
        open={commandOpen}
        workflows={projectWorkflows}
        datasets={projectDatasets}
        activeTabId={activeTabId}
        onClose={() => setCommandOpen(false)}
        onOpenWorkflow={(workflow) => openTab({ id: workflow.id, type: 'workflow', resourceId: workflow.id, title: workflow.name })}
        onOpenDataset={(dataset) => openTab({ id: dataset.id, type: 'dataset', resourceId: dataset.id, title: dataset.name })}
        onNewWorkflow={handleNewWorkflow}
        onImportDataset={handleImportDataset}
        onConnectSQL={() => setConnectDialogOpen(true)}
        onImportWorkflow={handleImportWorkflow}
        onOpenSample={onOpenSample ? () => onOpenSample().catch((err: unknown) => toast.error(errorMessage(err))) : undefined}
        onCloseTab={() => { if (activeTabId) requestCloseTab(activeTabId) }}
      />
      {confirmClose && (
        <ConfirmDialog
          title={`Close "${confirmClose.title}"?`}
          body="This tab has unsaved step changes. Closing it discards them."
          confirmLabel="Discard and close"
          onConfirm={() => { closeTab(confirmClose.id); setConfirmClose(null) }}
          onCancel={() => setConfirmClose(null)}
        />
      )}
    </div>
  )
}

// ── Sub-components ──────────────────────────────────────────────────────────

function TabButton({
  tab,
  active,
  unsaved,
  onClick,
  onClose,
}: {
  tab: Tab
  active: boolean
  unsaved: boolean
  onClick: () => void
  onClose: () => void
}) {
  const Icon = tab.type === 'dataset' ? Database : Layers
  const iconCls = tab.type === 'dataset' ? 'text-info' : 'text-brand'
  const tabClasses = active
    ? 'bg-surface text-gray-100 shadow-[inset_0_-2px_0_0] shadow-brand'
    : 'text-gray-400 hover:text-gray-100 hover:bg-surface-overlay/50'

  return (
    <div
      className={`group flex min-w-0 max-w-[200px] flex-none items-center border-r border-surface-border/50 text-xs font-medium transition-colors ${tabClasses}`}
      onAuxClick={(e) => { if (e.button === 1) { e.preventDefault(); onClose() } }}
    >
      <button
        type="button"
        role="tab"
        aria-selected={active}
        className="flex min-w-0 flex-1 items-center gap-1.5 self-stretch px-3 text-left leading-none"
        onClick={onClick}
        title={unsaved ? `${tab.title} (unsaved step changes)` : `${tab.title} · middle-click to close`}
      >
        <Icon size={12} className={`${iconCls} flex-none`} aria-hidden />
        <span className="truncate flex-1">{tab.title}</span>
        {unsaved && <span className="h-1.5 w-1.5 flex-none rounded-full bg-warning" aria-label="unsaved changes" />}
      </button>
      <button
        type="button"
        aria-label={`Close ${tab.title}`}
        className={`mr-1 grid size-5 flex-none place-items-center rounded transition-opacity hover:bg-surface-overlay focus-visible:opacity-100 group-hover:opacity-100 ${active ? 'opacity-100' : 'opacity-0'}`}
        onClick={(e) => { e.stopPropagation(); onClose() }}
      >
        <X size={12} className="block" aria-hidden />
      </button>
    </div>
  )
}

function EmptyWorkspace({
  projectId,
  onOpenWorkflow,
  onImportDataset,
  onConnectSQL,
}: {
  projectId: string
  onOpenWorkflow: (workflow: WorkflowHealth) => void
  onImportDataset: () => void
  onConnectSQL: () => void
}) {
  const [overview, setOverview] = useState<ProjectOverview | null>(null)
  useEffect(() => {
    let current = true
    projectApi.overview(projectId).then((o) => { if (current) setOverview(o) }).catch(() => { /* best effort: cards fall back to counts */ })
    return () => { current = false }
  }, [projectId])
  const workflows = overview?.workflows ?? []
  return (
    <div className="h-full overflow-y-auto px-8 py-8">
      <div className="mx-auto max-w-4xl">
        <div className="flex flex-wrap items-center gap-3">
          <div className="min-w-0 flex-1">
            <h2 className="text-sm font-semibold text-gray-100">Project overview</h2>
            <p className="text-xs text-gray-400">See each workflow’s latest run. Open a workflow to inspect its results or run it on another dataset.</p>
          </div>
          <button className="btn-ghost border border-surface-border px-3 py-1.5 text-xs" onClick={onImportDataset}>
            <UploadCloud size={14} className="text-info" aria-hidden /> Import dataset
          </button>
          <button className="btn-ghost border border-surface-border px-3 py-1.5 text-xs" onClick={onConnectSQL}>
            <Database size={14} className="text-info" aria-hidden /> Import from SQLite
          </button>
        </div>
        {overview && workflows.length === 0 && (
          <div className="panel-soft mt-6 py-10 text-center">
            <Layers size={24} className="mx-auto mb-2 text-gray-500" aria-hidden />
            <p className="text-sm text-gray-300">No workflows yet</p>
            <p className="mt-1 text-xs text-gray-400">Use New workflow at the top, or open a dataset from the sidebar and choose “New workflow from this data”.</p>
          </div>
        )}
        {workflows.length > 0 && (
          <table className="mt-6 w-full text-sm">
            <thead className="text-left text-xs text-gray-400">
              <tr className="border-b border-surface-border">
                <th className="py-2 pr-3 font-medium">Workflow</th>
                <th className="py-2 pr-3 font-medium">Last input</th>
                <th className="py-2 pr-3 font-medium">Last run</th>
                <th className="py-2 text-right font-medium">Rows out</th>
              </tr>
            </thead>
            <tbody>
              {workflows.map((wf) => (
                <tr key={wf.id} className="border-b border-surface-border/60 hover:bg-surface-overlay/40">
                  <td className="py-2 pr-3">
                    <button className="text-left font-medium text-gray-100 hover:text-brand" onClick={() => onOpenWorkflow(wf)}>
                      {wf.name}
                    </button>
                    <span className="block text-xs text-gray-400">{wf.steps} step{wf.steps === 1 ? '' : 's'} · {wf.runs} run{wf.runs === 1 ? '' : 's'}</span>
                  </td>
                  <td className="py-2 pr-3 text-xs text-gray-300">{wf.lastRun?.input ?? '—'}</td>
                  <td className="py-2 pr-3"><RunHealth run={wf.lastRun} /></td>
                  <td className="py-2 text-right tabular-nums text-gray-300">{wf.lastRun?.status === 'succeeded' ? wf.lastRun.rowsOut.toLocaleString() : '—'}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
    </div>
  )
}

type CommandItem = {
  id: string
  /** Section heading; resources and actions fall back to commandGroup. */
  group?: string
  searchOnly?: boolean
  label: string
  meta: string
  keywords: string
  Icon: typeof Database
  tone: string
  run: () => void | Promise<void>
}

function CommandPalette({
  open,
  workflows,
  datasets,
  activeTabId,
  onClose,
  onOpenWorkflow,
  onOpenDataset,
  onNewWorkflow,
  onImportDataset,
  onConnectSQL,
  onImportWorkflow,
  onOpenSample,
  onCloseTab,
}: {
  open: boolean
  workflows: WorkflowType[]
  datasets: Dataset[]
  activeTabId: string | null
  onClose: () => void
  onOpenWorkflow: (workflow: WorkflowType) => void
  onOpenDataset: (dataset: Dataset) => void
  onNewWorkflow: () => void | Promise<void>
  onImportDataset: () => void | Promise<void>
  onConnectSQL: () => void
  onImportWorkflow: () => void | Promise<void>
  onOpenSample?: () => void | Promise<void>
  onCloseTab: () => void
}) {
  const [query, setQuery] = useState('')
  const [activeIndex, setActiveIndex] = useState(0)
  const [keyboardChoice, setKeyboardChoice] = useState(false)
  const inputRef = useRef<HTMLInputElement>(null)

  useEffect(() => {
    if (!open) return
    setQuery('')
    setActiveIndex(0)
    setKeyboardChoice(false)
    window.setTimeout(() => inputRef.current?.focus(), 0)
  }, [open])

  // The open workflow's commands (run, views, columns, steps), built when the palette opens.
  const provider = usePaletteStore((state) => state.provider)
  const [contextual, setContextual] = useState<PaletteCommand[]>([])
  useEffect(() => { setContextual(open && provider ? provider() : []) }, [open, provider])
  const kindIcon = { run: Play, view: Eye, column: Columns3, step: Plus } as const

  const items: CommandItem[] = [
    ...contextual.map((command) => ({
      id: command.id,
      group: command.group,
      searchOnly: command.searchOnly,
      label: command.label,
      meta: command.meta,
      keywords: command.keywords,
      Icon: kindIcon[command.kind],
      tone: command.kind === 'run' ? 'text-success' : 'text-brand',
      run: command.run,
    } satisfies CommandItem)),
    // Resources first, as the search placeholder promises; settings last.
    ...workflows.map((workflow) => ({
      id: `workflow:${workflow.id}`,
      label: workflow.name,
      meta: `${(workflow.steps ?? []).length} steps · workflow`,
      keywords: `${workflow.name} workflow steps transform pipeline`,
      Icon: Layers,
      tone: 'text-brand',
      run: () => onOpenWorkflow(workflow),
    })),
    ...datasets.map((dataset) => ({
      id: `dataset:${dataset.id}`,
      label: dataset.name,
      meta: `${dataset.rowCount.toLocaleString()} rows · ${dataset.columns.length} cols`,
      keywords: `${dataset.name} dataset table rows columns data`,
      Icon: Database,
      tone: 'text-info',
      run: () => onOpenDataset(dataset),
    })),
    {
      id: 'new-workflow',
      label: 'New workflow',
      meta: 'Create a reusable transform pipeline',
      keywords: 'create workflow pipeline transform',
      Icon: Plus,
      tone: 'text-brand',
      run: onNewWorkflow,
    },
    {
      id: 'import-dataset',
      label: 'Import dataset',
      meta: 'CSV, XLSX, JSON, or Parquet file',
      keywords: 'file csv xlsx json parquet upload data',
      Icon: UploadCloud,
      tone: 'text-info',
      run: onImportDataset,
    },
    {
      id: 'connect-sql',
      label: 'Import from SQLite',
      meta: 'SQLite table or query',
      keywords: 'database sql sqlite query table',
      Icon: Database,
      tone: 'text-info',
      run: onConnectSQL,
    },
    {
      id: 'import-workflow',
      label: 'Import workflow recipe',
      meta: 'Load a YAML recipe into this project',
      keywords: 'yaml json recipe workflow import',
      Icon: FileDown,
      tone: 'text-brand',
      run: onImportWorkflow,
    },
    ...(activeTabId ? [{
      id: 'close-tab',
      label: 'Close active tab',
      meta: 'Ctrl+W',
      keywords: 'tab close',
      Icon: X,
      tone: 'text-gray-500',
      run: onCloseTab,
    } satisfies CommandItem] : []),
    ...(onOpenSample ? [{
      id: 'open-sample',
      label: 'Open sample project',
      meta: 'Monthly orders tour of workflows, reruns and drift, as a new project',
      keywords: 'sample demo example tutorial walkthrough orders learn',
      Icon: GraduationCap,
      tone: 'text-brand',
      run: onOpenSample,
    } satisfies CommandItem] : []),
    ...(['dark', 'light', 'system'] as const).map((preference) => ({
      id: `theme-${preference}`,
      label: `Theme: ${preference === 'system' ? 'Match system' : preference === 'dark' ? 'Dark' : 'Light'}`,
      meta: preference === getThemePreference() ? 'Current' : 'Appearance',
      keywords: 'theme appearance dark light mode colour color system',
      Icon: preference === 'light' ? Sun : Moon,
      tone: 'text-gray-400',
      run: () => setThemePreference(preference),
    } satisfies CommandItem)),
  ]

  const needle = query.trim().toLowerCase()
  const stepCommands = contextual.flatMap((command) => command.stepTarget ? [{ ...command.stepTarget, id: command.id }] : [])
  const stepMatches = needle && stepCommands.length ? matchStepTargets(needle, stepCommands) : null
  const matchingIds = new Set(stepMatches?.map(({ id }) => id))
  const stepIds = new Set(stepCommands.map(({ id }) => id))
  // Typed steps lead; other commands and resources retain their normal search.
  const matches = needle ? items.filter((item) => stepMatches && stepIds.has(item.id)
    ? matchingIds.has(item.id)
    : matchesQuery(`${item.label} ${item.meta} ${item.keywords}`, needle)) : items.filter((item) => !item.searchOnly)
  if (matchingIds.size) matches.sort((a, b) => Number(matchingIds.has(b.id)) - Number(matchingIds.has(a.id)))
  const filtered = matches.slice(0, 60)
  const ambiguousStep = Boolean(needle) && matches.filter((item) => stepIds.has(item.id)).length > 1
  const mustChoose = ambiguousStep && !keyboardChoice && stepIds.has(filtered[activeIndex]?.id)

  useEffect(() => {
    setActiveIndex((idx) => Math.min(idx, Math.max(0, filtered.length - 1)))
  }, [filtered.length])

  if (!open) return null

  async function runItem(item: CommandItem) {
    onClose()
    await item.run()
  }

  return (
    <Dialog open onClose={onClose} title="Command palette" hideTitle placement="top" className="w-full max-w-2xl overflow-hidden">
      <div>
        <div className="relative border-b border-surface-border">
          <Search size={15} className="pointer-events-none absolute left-4 top-1/2 -translate-y-1/2 text-gray-500" aria-hidden />
          <input
            ref={inputRef}
            aria-label="Search workflows, datasets and actions"
            role="combobox"
            aria-expanded
            aria-controls="command-results"
            aria-activedescendant={!mustChoose && filtered[activeIndex] ? `command-${filtered[activeIndex].id}` : undefined}
            className="h-11 w-full bg-transparent pl-10 pr-4 text-sm text-gray-100 outline-none placeholder:text-gray-500"
            placeholder={contextual.length ? 'Run, add a step ("trim email"), go to a column, or open…' : 'Open dataset, workflow, or action...'}
            value={query}
            onChange={(event) => {
              setQuery(event.target.value)
              setActiveIndex(0)
              setKeyboardChoice(false)
            }}
            onKeyDown={(event) => {
              if (event.key === 'ArrowDown') {
                event.preventDefault()
                setKeyboardChoice(true)
                setActiveIndex((idx) => Math.max(0, Math.min(idx + (mustChoose ? 0 : 1), filtered.length - 1)))
              } else if (event.key === 'ArrowUp') {
                event.preventDefault()
                setKeyboardChoice(true)
                setActiveIndex((idx) => Math.max(idx - 1, 0))
              } else if (event.key === 'Enter' && filtered[activeIndex]) {
                event.preventDefault()
                if (!mustChoose) void runItem(filtered[activeIndex])
              }
            }}
          />
        </div>
        {ambiguousStep && <p className="px-4 pt-2 text-xs text-gray-400" role="status">Choose a step with the arrow keys or click it to preview.</p>}
        <div id="command-results" role="listbox" className="max-h-[55vh] overflow-y-auto p-1.5">
          {filtered.length === 0 ? (
            <div className="px-3 py-8 text-center text-xs text-gray-500">No commands or resources match.</div>
          ) : (
            filtered.map((item, index) => {
              const Icon = item.Icon
              const group = item.group ?? commandGroup(item.id)
              const previous = filtered[index - 1]
              const groupStarts = index === 0 || (previous.group ?? commandGroup(previous.id)) !== group
              return (
                <Fragment key={item.id}>
                {groupStarts && <div role="presentation" className="section-label px-3 pb-1 pt-2">{group}</div>}
                <button
                  id={`command-${item.id}`}
                  role="option"
                  aria-selected={!mustChoose && index === activeIndex}
                  tabIndex={-1}
                  data-focus-skip
                  className={`flex w-full items-center gap-3 rounded-md px-3 py-1.5 text-left transition-colors ${
                    !mustChoose && index === activeIndex ? 'bg-surface-overlay text-gray-100' : 'text-gray-400 hover:bg-surface-overlay/70 hover:text-gray-100'
                  }`}
                  onMouseEnter={() => setActiveIndex(index)}
                  onClick={() => void runItem(item)}
                >
                  <Icon size={15} className={`flex-none ${item.tone}`} aria-hidden />
                  <span className="min-w-0 flex-1">
                    <span className="block truncate text-sm font-medium">{item.label}</span>
                    <span className="block truncate text-2xs text-gray-400">{item.meta}</span>
                  </span>
                </button>
                </Fragment>
              )
            })
          )}
        </div>
        <div className="flex items-center gap-2 border-t border-surface-border bg-surface/70 px-3 py-2 text-2xs text-gray-500">
          <span className="kbd">Enter</span>
          Run
          <span className="kbd ml-2">↑↓</span>
          Move
          <span className="kbd ml-2">Esc</span>
          Close
        </div>
      </div>
    </Dialog>
  )
}

/** The palette's section for an item: resources by kind, then actions. */
function commandGroup(id: string): string {
  if (id.startsWith('workflow:')) return 'Workflows'
  if (id.startsWith('dataset:')) return 'Datasets'
  return 'Actions'
}

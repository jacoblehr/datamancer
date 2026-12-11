import { useCallback, useEffect, useRef, useState } from 'react'
import { open as openDialog } from '@tauri-apps/plugin-dialog'
import {
  ArrowLeft,
  Command,
  Database,
  FileDown,
  Layers,
  Pencil,
  Plus,
  Search,
  UploadCloud,
  X,
} from 'lucide-react'
import { WorkflowView } from './WorkflowView'
import { DatasetExplorer } from './DatasetExplorer'
import { ProjectSidebar } from '../components/ProjectSidebar'
import { ImportDatasetDialog } from '../components/ImportDatasetDialog'
import { useProjectStore } from '../store/projectStore'
import { useDatasetStore } from '../store/datasetStore'
import { useTabStore } from '../store/tabStore'
import { useToast } from '../components/ToastProvider'
import { workflowApi } from '../api/workflow'
import type { Dataset, DatasetSource, Workflow as WorkflowType } from '../types'
import type { Tab } from '../store/tabStore'

interface Props {
  projectId: string
  initialTab?: Tab | null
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
const MAX_VISIBLE_TABS = 8

export function WorkspaceView({ projectId, initialTab, onBack }: Props) {
  const {
    activeProject,
    projectWorkflows,
    projectDatasets,
    loadProject,
    loadProjectWorkflows,
    updateProject,
    createWorkflowInProject,
    addProjectDataset,
  } = useProjectStore()
  const { importFile, importSource } = useDatasetStore()
  const { tabs, activeTabId, openTab, closeTab, setActiveTab, closeAll } = useTabStore()
  const toast = useToast()
  const [editingName, setEditingName] = useState(false)
  const [nameValue, setNameValue] = useState('')
  const [connectDialogOpen, setConnectDialogOpen] = useState(false)
  const [commandOpen, setCommandOpen] = useState(false)
  const [overflowOpen, setOverflowOpen] = useState(false)
  const initialTabRef = useRef<string | null>(null)
  const overflowRef = useRef<HTMLDivElement>(null)
  const sidebarRef = useRef<HTMLDivElement>(null)
  const dragging = useRef(false)
  const startX = useRef(0)
  const startW = useRef(0)
  const sqlDraftRef = useRef<{ sourceType: 'sqlite' | 'mysql' | 'postgres'; dsn: string; filePath: string } | null>(null)
  const [sidebarWidth, setSidebarWidth] = useState(() => {
    try { return Math.max(160, Math.min(360, Number(localStorage.getItem('workspace-sidebar-width') || 224))) } catch { return 224 }
  })

  useEffect(() => {
    loadProject(projectId)
    // Reset tabs when switching projects.
    closeAll()
    if (initialTab && initialTabRef.current !== `${projectId}:${initialTab.id}`) {
      openTab(initialTab)
      initialTabRef.current = `${projectId}:${initialTab.id}`
    }
  }, [projectId, initialTab, loadProject, closeAll, openTab])

  useEffect(() => {
    if (activeProject) setNameValue(activeProject.name)
  }, [activeProject])

  // ── Keyboard shortcuts ──────────────────────────────────────────────────
  useEffect(() => {
    function handleKey(e: KeyboardEvent) {
      const ctrl = e.ctrlKey || e.metaKey
      // Ignore if focus is inside a form field.
      const tag = (e.target as Element)?.tagName
      if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return

      if (ctrl && e.key === 'w') {
        e.preventDefault()
        if (activeTabId) closeTab(activeTabId)
        return
      }
      if (ctrl && ['k', 'p'].includes(e.key.toLowerCase())) {
        e.preventDefault()
        setCommandOpen(true)
        return
      }
      if (ctrl && e.key === 'Tab') {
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
  }, [tabs, activeTabId, closeTab, setActiveTab])

  // ── Sidebar resize ──────────────────────────────────────────────────────
  const onSidebarMouseMove = useCallback((e: MouseEvent) => {
    if (!dragging.current) return
    const next = Math.max(160, Math.min(360, startW.current + (e.clientX - startX.current)))
    setSidebarWidth(next)
  }, [])

  const onSidebarMouseUp = useCallback(() => {
    if (!dragging.current) return
    dragging.current = false
    document.body.style.cursor = ''
    document.body.style.userSelect = ''
    setSidebarWidth((w) => {
      try { localStorage.setItem('workspace-sidebar-width', String(w)) } catch { /* ignore */ }
      return w
    })
  }, [])

  useEffect(() => {
    window.addEventListener('mousemove', onSidebarMouseMove)
    window.addEventListener('mouseup', onSidebarMouseUp)
    return () => {
      window.removeEventListener('mousemove', onSidebarMouseMove)
      window.removeEventListener('mouseup', onSidebarMouseUp)
      if (dragging.current) {
        document.body.style.cursor = ''
        document.body.style.userSelect = ''
        dragging.current = false
      }
    }
  }, [onSidebarMouseMove, onSidebarMouseUp])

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
      filters: [{ name: 'Data files', extensions: ['csv', 'xlsx', 'json', 'parquet'] }],
    })
    if (!selected || typeof selected !== 'string') return
    try {
      const ds = await importFile(selected, projectId)
      addProjectDataset(ds)
      openTab({ id: ds.id, type: 'dataset', resourceId: ds.id, title: ds.name })
      toast.success(`Imported "${ds.name}"`)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : String(err))
    }
  }

  async function handleImportWorkflow() {
    const selected = await openDialog({
      multiple: false,
      filters: [{ name: 'Workflow files', extensions: ['yaml', 'yml', 'json'] }],
    })
    if (!selected || typeof selected !== 'string') return
    try {
      const wf = await workflowApi.importWorkflow(selected, projectId)
      openTab({ id: wf.id, type: 'workflow', resourceId: wf.id, title: wf.name })
      await loadProjectWorkflows(projectId)
      toast.success(`Imported workflow "${wf.name}"`)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : String(err))
    }
  }

  async function handleImportSource(source: DatasetSource) {
    try {
      const ds = await importSource(source, projectId)
      addProjectDataset(ds)
      openTab({ id: ds.id, type: 'dataset', resourceId: ds.id, title: ds.name })
      toast.success(`Connected "${ds.name}"`)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : String(err))
    }
  }

  const activeTab = tabs.find((t) => t.id === activeTabId) ?? null

  return (
    <div className="h-full flex flex-col overflow-hidden bg-surface">
      {/* ── Top bar ───────────────────────────────────────────────────── */}
      <header className="flex-none h-12 flex items-center gap-2 overflow-x-auto px-4 border-b border-surface-border bg-surface-raised/95 backdrop-blur-sm shadow-sm shadow-black/25 z-20">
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

        <div className="min-w-2 flex-1" />

        <button className="btn-ghost text-xs px-2 py-1" onClick={handleImportDataset}>
          <UploadCloud size={13} aria-hidden />
          <span className="hidden xl:inline">Import dataset</span>
        </button>
        <button className="btn-ghost text-xs px-2 py-1" onClick={() => setConnectDialogOpen(true)}>
          <Database size={13} aria-hidden />
          <span className="hidden xl:inline">Connect SQL</span>
        </button>
        <button className="btn-ghost text-xs px-2 py-1" onClick={() => setCommandOpen(true)} title="Command palette (Ctrl+K)">
          <Command size={13} aria-hidden />
          <span className="hidden xl:inline">Command</span>
        </button>
        <button className="btn-ghost text-xs px-2 py-1" onClick={handleImportWorkflow}>
          <FileDown size={13} aria-hidden />
          <span className="hidden xl:inline">Import workflow</span>
        </button>
        <button className="btn-primary text-xs px-2.5 py-1.5" onClick={handleNewWorkflow}>
          <Plus size={13} aria-hidden />
          <span className="hidden lg:inline">New workflow</span>
        </button>
      </header>

      {/* ── Body: sidebar + content ───────────────────────────────────── */}
      <div className="flex flex-1 overflow-hidden">

        {/* Project sidebar — resizable */}
        <div
          ref={sidebarRef}
          className="flex-none border-r border-surface-border overflow-y-auto bg-gradient-to-b from-surface-raised/40 to-surface/20"
          style={{ width: sidebarWidth, minWidth: sidebarWidth }}
        >
          <ProjectSidebar
            projectId={projectId}
            onOpenTab={openTab}
            activeTabId={activeTabId}
          />
        </div>
        {/* Sidebar drag handle */}
        <div
          className="flex-none w-1 cursor-col-resize hover:bg-brand/40 active:bg-brand/60 transition-colors z-10"
          onMouseDown={(e) => {
            e.preventDefault()
            dragging.current = true
            startX.current = e.clientX
            startW.current = sidebarWidth
            document.body.style.cursor = 'col-resize'
            document.body.style.userSelect = 'none'
          }}
          aria-hidden
        />

        {/* Tab area */}
        <div className="flex flex-col flex-1 overflow-hidden min-w-0">

          {/* Tab strip */}
          <div className="flex-none flex items-center border-b border-surface-border bg-surface-raised/50 overflow-x-auto">
            {(tabs.length > MAX_VISIBLE_TABS ? tabs.slice(0, MAX_VISIBLE_TABS - 1) : tabs).map((tab) => (
              <TabButton
                key={tab.id}
                tab={tab}
                active={tab.id === activeTabId}
                onClick={() => setActiveTab(tab.id)}
                onClose={() => closeTab(tab.id)}
              />
            ))}
            {/* Overflow menu for 8+ tabs */}
            {tabs.length > MAX_VISIBLE_TABS && (() => {
              const hiddenTabs = tabs.slice(MAX_VISIBLE_TABS - 1)
              return (
                <div
                  ref={overflowRef}
                  className="relative flex-none"
                  onBlur={(e) => {
                    if (!overflowRef.current?.contains(e.relatedTarget as Node | null)) setOverflowOpen(false)
                  }}
                >
                  <button
                    className={`flex items-center gap-1 px-3 py-2 text-xs border-r border-surface-border/50 transition-colors ${
                      hiddenTabs.some((t) => t.id === activeTabId)
                        ? 'bg-surface text-gray-100 border-b-2 border-b-brand'
                        : 'bg-surface-raised/30 text-gray-500 hover:text-gray-200 hover:bg-surface-raised/60'
                    }`}
                    onClick={() => setOverflowOpen((o) => !o)}
                    aria-label={`${hiddenTabs.length} more tabs`}
                  >
                    +{hiddenTabs.length} more
                  </button>
                  {overflowOpen && (
                    <div className="menu absolute left-0 top-full mt-0.5 min-w-48 z-30 max-h-64 overflow-y-auto">
                      {hiddenTabs.map((tab) => {
                        const Icon = tab.type === 'dataset' ? Database : Layers
                        return (
                          <button
                            key={tab.id}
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
              )
            })()}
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
        onCloseTab={() => { if (activeTabId) closeTab(activeTabId) }}
      />
    </div>
  )
}

// ── Sub-components ──────────────────────────────────────────────────────────

function TabButton({
  tab,
  active,
  onClick,
  onClose,
}: {
  tab: Tab
  active: boolean
  onClick: () => void
  onClose: () => void
}) {
  const Icon = tab.type === 'dataset' ? Database : Layers
  const iconCls = tab.type === 'dataset' ? 'text-info' : 'text-brand'
  const tabClasses = active
    ? 'bg-surface text-gray-100 border-b-2 border-b-brand'
    : 'bg-surface-raised/30 text-gray-500 hover:text-gray-200 hover:bg-surface-raised/60'

  return (
    <div
      className={`group flex min-w-0 max-w-[180px] flex-none items-center border-r border-surface-border/50 text-xs font-medium transition-colors ${tabClasses}`}
      onAuxClick={(e) => { if (e.button === 1) { e.preventDefault(); onClose() } }}
    >
      <button
        type="button"
        role="tab"
        aria-selected={active}
        className="flex min-w-0 flex-1 items-center gap-1.5 px-3 py-2 text-left"
        onClick={onClick}
        title="Click to focus · Middle-click tab to close"
      >
        <Icon size={12} className={`${iconCls} flex-none`} aria-hidden />
        <span className="truncate flex-1">{tab.title}</span>
      </button>
      <button
        type="button"
        aria-label={`Close ${tab.title}`}
        className="mr-1 flex h-4 w-4 flex-none items-center justify-center rounded opacity-0 transition-opacity hover:bg-surface-overlay focus:opacity-100 group-hover:opacity-100"
        onClick={(e) => { e.stopPropagation(); onClose() }}
      >
        <X size={10} aria-hidden />
      </button>
    </div>
  )
}

function EmptyWorkspace({
  onNewWorkflow,
  onImportDataset,
  onConnectSQL,
}: {
  onNewWorkflow: () => void
  onImportDataset: () => void
  onConnectSQL: () => void
}) {
  return (
    <div className="flex flex-col items-center justify-center h-full gap-6 text-gray-600 px-8">
      <div className="text-center max-w-xs">
        <p className="text-sm font-semibold text-gray-400 mb-1">Nothing open yet</p>
        <p className="text-xs text-gray-600">
          Select a workflow or dataset from the sidebar, or start fresh below.
        </p>
      </div>
      <div className="flex flex-wrap justify-center gap-3">
        <button className="btn-ghost border border-surface-border text-xs px-3 py-2" onClick={onNewWorkflow}>
          <Layers size={14} className="text-brand" aria-hidden />
          New workflow
        </button>
        <button className="btn-ghost border border-surface-border text-xs px-3 py-2" onClick={onImportDataset}>
          <UploadCloud size={14} className="text-info" aria-hidden />
          Import dataset
        </button>
        <button className="btn-ghost border border-surface-border text-xs px-3 py-2" onClick={onConnectSQL}>
          <Database size={14} className="text-info" aria-hidden />
          Connect SQL
        </button>
      </div>
    </div>
  )
}

type CommandItem = {
  id: string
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
  onCloseTab: () => void
}) {
  const [query, setQuery] = useState('')
  const [activeIndex, setActiveIndex] = useState(0)
  const inputRef = useRef<HTMLInputElement>(null)

  useEffect(() => {
    if (!open) return
    setQuery('')
    setActiveIndex(0)
    window.setTimeout(() => inputRef.current?.focus(), 0)
  }, [open])

  const items: CommandItem[] = [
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
      label: 'Connect SQL',
      meta: 'SQLite, Postgres, or MySQL table/query',
      keywords: 'database sql sqlite postgres mysql query table',
      Icon: Database,
      tone: 'text-info',
      run: onConnectSQL,
    },
    {
      id: 'import-workflow',
      label: 'Import workflow',
      meta: 'Load a saved workflow JSON',
      keywords: 'json recipe workflow import',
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
  ]

  const needle = query.trim().toLowerCase()
  const filtered = needle
    ? items.filter((item) => `${item.label} ${item.meta} ${item.keywords}`.toLowerCase().includes(needle))
    : items

  useEffect(() => {
    setActiveIndex((idx) => Math.min(idx, Math.max(0, filtered.length - 1)))
  }, [filtered.length])

  if (!open) return null

  async function runItem(item: CommandItem) {
    onClose()
    await item.run()
  }

  return (
    <div className="fixed inset-0 z-50 flex items-start justify-center bg-black/45 px-4 pt-[12vh] backdrop-blur-sm" onMouseDown={onClose}>
      <div className="w-full max-w-2xl overflow-hidden rounded-lg border border-surface-border bg-surface-raised shadow-2xl shadow-black/50" onMouseDown={(e) => e.stopPropagation()}>
        <div className="relative border-b border-surface-border">
          <Search size={15} className="pointer-events-none absolute left-4 top-1/2 -translate-y-1/2 text-gray-600" aria-hidden />
          <input
            ref={inputRef}
            className="h-11 w-full bg-transparent pl-10 pr-4 font-mono text-sm text-gray-100 outline-none placeholder:text-gray-700"
            placeholder="Open dataset, workflow, or action..."
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            onKeyDown={(event) => {
              if (event.key === 'Escape') {
                event.preventDefault()
                onClose()
              } else if (event.key === 'ArrowDown') {
                event.preventDefault()
                setActiveIndex((idx) => Math.min(idx + 1, filtered.length - 1))
              } else if (event.key === 'ArrowUp') {
                event.preventDefault()
                setActiveIndex((idx) => Math.max(idx - 1, 0))
              } else if (event.key === 'Enter' && filtered[activeIndex]) {
                event.preventDefault()
                void runItem(filtered[activeIndex])
              }
            }}
          />
        </div>
        <div className="max-h-[55vh] overflow-y-auto p-1.5">
          {filtered.length === 0 ? (
            <div className="px-3 py-8 text-center text-xs text-gray-600">No commands or resources match.</div>
          ) : (
            filtered.map((item, index) => {
              const Icon = item.Icon
              return (
                <button
                  key={item.id}
                  className={`flex w-full items-center gap-3 rounded-md px-3 py-2.5 text-left transition-colors ${
                    index === activeIndex ? 'bg-surface-overlay text-gray-100' : 'text-gray-400 hover:bg-surface-overlay/70 hover:text-gray-100'
                  }`}
                  onMouseEnter={() => setActiveIndex(index)}
                  onClick={() => void runItem(item)}
                >
                  <Icon size={15} className={`flex-none ${item.tone}`} aria-hidden />
                  <span className="min-w-0 flex-1">
                    <span className="block truncate text-sm font-medium">{item.label}</span>
                    <span className="block truncate text-2xs text-gray-600">{item.meta}</span>
                  </span>
                </button>
              )
            })
          )}
        </div>
        <div className="flex items-center gap-2 border-t border-surface-border bg-surface/70 px-3 py-2 text-2xs text-gray-600">
          <span className="kbd">Enter</span>
          Run
          <span className="kbd ml-2">↑↓</span>
          Move
          <span className="kbd ml-2">Esc</span>
          Close
        </div>
      </div>
    </div>
  )
}

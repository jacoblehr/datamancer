import { useCallback, useEffect, useRef, useState } from 'react'
import { open as openDialog } from '@tauri-apps/plugin-dialog'
import {
  ArrowLeft,
  Database,
  FileDown,
  Layers,
  Pencil,
  Plus,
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
import type { DatasetSource } from '../types'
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
const MAX_VISIBLE_TABS = 8

export function WorkspaceView({ projectId, onBack }: Props) {
  const { activeProject, loadProject, updateProject, createWorkflowInProject } = useProjectStore()
  const { addProjectDataset } = useProjectStore()
  const { importFile, importSource } = useDatasetStore()
  const { tabs, activeTabId, openTab, closeTab, setActiveTab, closeAll } = useTabStore()
  const toast = useToast()
  const [editingName, setEditingName] = useState(false)
  const [nameValue, setNameValue] = useState('')
  const [connectDialogOpen, setConnectDialogOpen] = useState(false)
  const [overflowOpen, setOverflowOpen] = useState(false)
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
  }, [projectId, loadProject, closeAll])

  useEffect(() => {
    if (activeProject) setNameValue(activeProject.name)
  }, [activeProject])

  // ── Keyboard shortcuts ──────────────────────────────────────────────────
  useEffect(() => {
    function handleKey(e: KeyboardEvent) {
      const ctrl = e.ctrlKey || e.metaKey
      // Ignore if focus is inside an input/textarea
      const tag = (e.target as Element)?.tagName
      if (tag === 'INPUT' || tag === 'TEXTAREA') return

      if (ctrl && e.key === 'w') {
        e.preventDefault()
        if (activeTabId) closeTab(activeTabId)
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
      filters: [{ name: 'Workflow JSON', extensions: ['json'] }],
    })
    if (!selected || typeof selected !== 'string') return
    try {
      const wf = await workflowApi.importWorkflow(selected)
      openTab({ id: wf.id, type: 'workflow', resourceId: wf.id, title: wf.name })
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

        <button className="btn-ghost text-xs px-2 py-1" onClick={handleImportDataset}>
          <UploadCloud size={13} aria-hidden />
          Import dataset
        </button>
        <button className="btn-ghost text-xs px-2 py-1" onClick={() => setConnectDialogOpen(true)}>
          <Database size={13} aria-hidden />
          Connect SQL
        </button>
        <button className="btn-ghost text-xs px-2 py-1" onClick={handleImportWorkflow}>
          <FileDown size={13} aria-hidden />
          Import workflow
        </button>
        <button className="btn-primary text-xs px-2.5 py-1.5" onClick={handleNewWorkflow}>
          <Plus size={13} aria-hidden />
          New workflow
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
      onAuxClick={(e) => { if (e.button === 1) { e.preventDefault(); onClose() } }}
      title="Click to focus · Middle-click to close"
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
      <div className="flex gap-3">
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

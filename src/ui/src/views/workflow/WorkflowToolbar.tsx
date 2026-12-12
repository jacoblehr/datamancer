import { useEffect, useState } from 'react'
import clsx from 'clsx'
import { Activity, BarChart3, ChevronDown, Download, FileCode2, FileDown, FolderInput, History, Loader2, Pencil, Play, ScrollText, Settings2, Table2 } from 'lucide-react'
import type { Inspector, PanelMode, ViewMode } from './workbenchModes'

const VIEW_TABS: ReadonlyArray<{ mode: ViewMode; label: string; Icon: typeof Table2 }> = [
  { mode: 'grid', label: 'Data', Icon: Table2 },
  { mode: 'profile', label: 'Profile', Icon: Activity },
  { mode: 'chart', label: 'Charts', Icon: BarChart3 },
]

export const INSPECTORS: ReadonlyArray<{ id: Inspector; label: string; Icon: typeof Table2; title: string }> = [
  { id: 'contract', label: 'Contract', Icon: ScrollText, title: 'Columns, types and aliases expected from each input' },
  { id: 'runs', label: 'Runs', Icon: History, title: 'Latest run details and run history' },
  { id: 'automate', label: 'Automate', Icon: FolderInput, title: 'Run new files from a folder automatically, or on a schedule' },
  { id: 'recipe', label: 'Recipe', Icon: FileCode2, title: 'Export the YAML recipe and run it headless' },
]

export function WorkflowToolbar({ name, enabledSteps, mode, inspector, hasActiveStep, displayDatasetId, cursorLabel,
  running, bindingBusy, runDisabledReason, onRename, onShowView, onEditStep, onInspectorChange, onExport, onRun }: {
  name: string
  enabledSteps: number
  mode: PanelMode
  inspector: Inspector | null
  hasActiveStep: boolean
  displayDatasetId: string | null
  cursorLabel: string
  running: boolean
  bindingBusy: boolean
  runDisabledReason: string | null
  onRename: (name: string) => Promise<void>
  onShowView: (mode: ViewMode) => void
  onEditStep: () => void
  onInspectorChange: (inspector: Inspector | null) => void
  onExport: (format: 'csv' | 'xlsx' | 'parquet') => void
  onRun: () => void
}) {
  const [editingName, setEditingName] = useState(false)
  const [nameValue, setNameValue] = useState(name)
  const [exportOpen, setExportOpen] = useState(false)
  useEffect(() => { setNameValue(name) }, [name])

  async function saveName() {
    setEditingName(false)
    const next = nameValue.trim()
    if (!next || next === name) { setNameValue(name); return }
    await onRename(next)
  }

  // Labels drop out according to the toolbar's own width.
  return (
    <div className="@container h-full w-full min-w-0">
    <div className="flex h-full w-full min-w-0 items-center gap-2">
      {editingName ? (
        <form onSubmit={(e) => { e.preventDefault(); void saveName() }} className="flex items-center">
          <input
            autoFocus
            aria-label="Workflow name"
            className="field-input w-48 py-0.5 text-sm"
            value={nameValue}
            onChange={(e) => setNameValue(e.target.value)}
            onBlur={() => void saveName()}
            onKeyDown={(e) => {
              if (e.key === 'Escape') {
                e.preventDefault()
                setNameValue(name)
                setEditingName(false)
              }
            }}
          />
        </form>
      ) : (
        <button
          className="group inline-flex max-w-[240px] min-w-0 items-center gap-1.5 rounded px-1 py-0.5 text-sm font-semibold text-gray-100 transition-colors hover:text-brand"
          onClick={() => setEditingName(true)}
          title="Rename workflow"
        >
          <span className="truncate">{name}</span>
          <Pencil size={12} className="flex-none text-gray-500 opacity-0 transition-opacity group-hover:opacity-100 group-focus-visible:opacity-100" aria-hidden />
        </button>
      )}
      <span className="hidden whitespace-nowrap text-xs text-gray-400 @5xl:inline">{enabledSteps} step{enabledSteps === 1 ? '' : 's'}</span>

      <div className="flex min-w-0 flex-1 justify-center">
        <div className="tab-bar" role="tablist" aria-label="Data views">
          {VIEW_TABS.map(({ mode: m, label, Icon }, i) => (
            <button
              key={m}
              role="tab"
              aria-selected={mode === m}
              onClick={() => onShowView(m)}
              className={mode === m ? 'tab-item-active' : 'tab-item-inactive'}
              aria-label={label}
              title={`${label} (Ctrl+${i + 1})`}
            >
              <Icon size={14} aria-hidden />
              <span className="hidden @3xl:inline">{label}</span>
            </button>
          ))}
          {hasActiveStep && (
            <button
              role="tab"
              aria-selected={mode === 'transform'}
              onClick={() => onEditStep()}
              className={mode === 'transform' ? 'tab-item-active' : 'tab-item-inactive'}
              aria-label="Edit step"
              title="Edit the selected step"
            >
              <Settings2 size={14} aria-hidden />
              <span className="hidden @3xl:inline">Edit step</span>
            </button>
          )}
        </div>
      </div>

      <div className="flex flex-none items-center gap-1">
        <div
          className="relative"
          onBlur={(e) => { if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setExportOpen(false) }}
        >
          <button
            className="btn-ghost px-2 py-1 text-xs disabled:opacity-40"
            disabled={!displayDatasetId}
            onClick={() => setExportOpen((o) => !o)}
            aria-haspopup="menu"
            aria-expanded={exportOpen}
            aria-label="Export"
            title="Export the data shown"
          >
            <Download size={14} aria-hidden />
            <span className="hidden @6xl:inline">Export</span>
            <ChevronDown size={13} aria-hidden />
          </button>
          {exportOpen && displayDatasetId && (
            <div className="menu absolute right-0 top-full z-20 mt-1 min-w-52" role="menu">
              <p className="border-b border-surface-border px-3 py-1.5 text-xs text-gray-400">{cursorLabel}</p>
              {(['csv', 'xlsx', 'parquet'] as const).map((format) => (
                <button
                  key={format}
                  role="menuitem"
                  className="menu-item"
                  onClick={() => { setExportOpen(false); onExport(format) }}
                >
                  <FileDown size={14} aria-hidden /> Export {format.toUpperCase()}
                </button>
              ))}
            </div>
          )}
        </div>
        <span className="mx-1 h-5 w-px bg-surface-border" aria-hidden />
        {INSPECTORS.map(({ id, label, Icon, title }) => (
          <button
            key={id}
            className={clsx('btn-ghost px-2 py-1 text-xs', inspector === id && 'bg-surface-overlay text-gray-100')}
            onClick={() => onInspectorChange(inspector === id ? null : id)}
            aria-pressed={inspector === id}
            aria-label={label}
            title={title}
          >
            <Icon size={14} aria-hidden />
            <span className="hidden @6xl:inline">{label}</span>
          </button>
        ))}
        <button
          className="btn-primary ml-1 px-4 py-1.5 text-xs disabled:cursor-not-allowed disabled:opacity-50"
          disabled={running || bindingBusy || Boolean(runDisabledReason)}
          onClick={() => onRun()}
          title={runDisabledReason ?? 'Run the workflow on the selected inputs (Ctrl+Enter)'}
        >
          {running || bindingBusy ? <Loader2 size={14} className="animate-spin" aria-hidden /> : <Play size={14} aria-hidden />}
          {running ? 'Running…' : bindingBusy ? 'Checking…' : 'Run'}
        </button>
      </div>
    </div>
    </div>
  )
}

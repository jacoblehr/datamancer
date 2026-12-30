import { useEffect, useState } from 'react'
import { ignoreRepeatedEnter } from '../../lib/inputModality'
import clsx from 'clsx'
import { Activity, FileCode2, FolderInput, GitCompare, History, ListOrdered, Loader2, Pencil, Play, ScrollText, Table2 } from 'lucide-react'
import { RUN_TRACKING_DESCRIPTION_ID } from './RunTracking'
import type { Inspector, PanelMode, ViewMode } from './workbenchModes'

const VIEW_TABS: ReadonlyArray<{ mode: ViewMode; label: string; Icon: typeof Table2 }> = [
  { mode: 'grid', label: 'Data', Icon: Table2 },
  { mode: 'profile', label: 'Profile', Icon: Activity },
]

export const INSPECTORS: ReadonlyArray<{ id: Inspector; label: string; Icon: typeof Table2; title: string }> = [
  { id: 'contract', label: 'Contract', Icon: ScrollText, title: 'Columns, types and aliases expected from each input' },
  { id: 'runs', label: 'Runs', Icon: History, title: 'Latest run details and run history' },
  { id: 'automate', label: 'Automate', Icon: FolderInput, title: 'Run new files from a folder automatically' },
  { id: 'recipe', label: 'Recipe', Icon: FileCode2, title: 'Export the YAML recipe and run it headless' },
]

export function WorkflowToolbar({ name, mode, inspector, running, statusUnknown = false, bindingBusy, runDisabledReason,
  onRename, onShowView, onShowCompare, onInspectorChange, onRun, stepsHidden = false, onToggleSteps }: {
  name: string
  mode: PanelMode
  inspector: Inspector | null
  running: boolean
  statusUnknown?: boolean
  bindingBusy: boolean
  runDisabledReason: string | null
  onRename: (name: string) => Promise<void>
  onShowView: (mode: ViewMode) => void
  onShowCompare?: () => void
  onInspectorChange: (inspector: Inspector | null) => void
  onRun: () => void
  stepsHidden?: boolean
  onToggleSteps?: () => void
}) {
  // The step editor shows data (the step's input and preview), so Data stays selected.
  const shownView: PanelMode = mode === 'transform' ? 'grid' : mode
  const [editingName, setEditingName] = useState(false)
  const [nameValue, setNameValue] = useState(name)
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
      {onToggleSteps && (
        <button type="button" className="btn-ghost flex-none gap-1.5 px-2 py-1 text-xs" onClick={onToggleSteps}
          aria-label={stepsHidden ? 'Show steps' : 'Hide steps'} title={stepsHidden ? 'Show steps' : 'Hide steps'}>
          <ListOrdered size={14} aria-hidden />
          <span className="whitespace-nowrap">{stepsHidden ? 'Show steps' : 'Hide steps'}</span>
        </button>
      )}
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
          className="group inline-flex min-w-0 max-w-[min(440px,40%)] shrink items-center gap-1.5 rounded px-1 py-0.5 text-sm font-semibold text-gray-100 transition-colors hover:text-brand"
          onClick={() => setEditingName(true)}
          title={`${name} (click to rename)`}
        >
          <span className="truncate">{name}</span>
          <Pencil size={12} className="flex-none text-gray-500 opacity-0 transition-opacity group-hover:opacity-100 group-focus-visible:opacity-100" aria-hidden />
        </button>
      )}

      {/* Never narrower than its tabs: the name truncates first. */}
      <div className="flex flex-1 justify-center">
        <div className="tab-bar" role="tablist" aria-label="Data views">
          {VIEW_TABS.map(({ mode: m, label, Icon }, i) => (
            <button
              key={m}
              role="tab"
              aria-selected={shownView === m}
              onClick={() => onShowView(m)}
              className={shownView === m ? 'tab-item-active' : 'tab-item-inactive'}
              aria-label={label}
              title={`${label} (Ctrl+${i + 1})`}
            >
              <Icon size={14} aria-hidden />
              <span className="hidden @3xl:inline">{label}</span>
            </button>
          ))}
          {onShowCompare && <button type="button" role="tab" aria-selected={mode === 'compare'} aria-label="Compare" title="Compare"
            className={mode === 'compare' ? 'tab-item-active' : 'tab-item-inactive'} onClick={onShowCompare}>
            <GitCompare size={14} aria-hidden /><span className="hidden @3xl:inline">Compare</span>
          </button>}
        </div>
      </div>

      <div className="flex flex-none items-center gap-1">
        {/* Panels that open beside the data: one group, one at a time. */}
        <div className="tab-bar" role="group" aria-label="Panels">
          {INSPECTORS.map(({ id, label, Icon, title }) => (
            <button
              key={id}
              className={clsx(inspector === id ? 'tab-item-active' : 'tab-item-inactive', 'px-2 py-1')}
              onClick={() => onInspectorChange(inspector === id ? null : id)}
              aria-pressed={inspector === id}
              data-panel-toggle={id}
              aria-label={label}
              title={title}
            >
              <Icon size={14} aria-hidden />
              <span className="hidden @5xl:inline">{label}</span>
            </button>
          ))}
        </div>
        <button
          className="btn-primary ml-2 px-4 py-1.5 text-xs aria-disabled:cursor-not-allowed aria-disabled:opacity-60 disabled:cursor-not-allowed disabled:opacity-50"
          disabled={!running && Boolean(runDisabledReason)}
          aria-disabled={running || bindingBusy}
          aria-describedby={running ? RUN_TRACKING_DESCRIPTION_ID : undefined}
          onClick={() => { if (!running && !bindingBusy && !runDisabledReason) onRun() }}
          data-next-action="run"
          onKeyDown={ignoreRepeatedEnter}
          title={runDisabledReason ?? 'Run the workflow on the selected inputs (Ctrl+Enter)'}
        >
          {(running || bindingBusy) && !statusUnknown ? <Loader2 size={14} className="animate-spin" aria-hidden /> : <Play size={14} aria-hidden />}
          {statusUnknown ? 'Status unknown' : running ? 'Running…' : bindingBusy ? 'Checking…' : 'Run'}
        </button>
      </div>
    </div>
    </div>
  )
}

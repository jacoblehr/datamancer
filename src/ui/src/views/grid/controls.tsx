import { useState } from 'react'
import { VisibleWhitespace } from '../../components/VisibleWhitespace'
import {
  ArrowUp,
  ArrowDown,
  Search,
  X,
  Check,
  Square,
  CheckSquare,
  MinusSquare,
  Download,
} from 'lucide-react'
import type { FilterOption } from './filterOptions'
import { VALUE_LIST_LIMIT, type FilterDraft, type FilterPopupState, type SortDir } from './model'

export interface FilterPopoutProps {
  state: FilterPopupState
  draft: FilterDraft
  options: FilterOption[]
  totalOptionCount: number
  sortDir: SortDir | null
  onDraftChange: (draft: FilterDraft) => void
  onSort: (dir: SortDir) => void
  onApply: () => void
  onClear: () => void
  onClose: () => void
}

export function ExportButton({ onExport, heading }: {
  onExport: (format: 'csv' | 'xlsx' | 'parquet') => void
  /** Names the data exported, e.g. "Result of all steps". */
  heading?: string
}) {
  const [open, setOpen] = useState(false)
  return (
    <div
      className="relative"
      onBlur={(e) => {
        if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setOpen(false)
      }}
    >
      <button
        className="btn-ghost gap-1.5 px-2 py-0.5 text-xs"
        title="Save a copy of the data shown. This is not publishing."
        aria-label="Export"
        aria-haspopup="menu"
        aria-expanded={open}
        onClick={() => setOpen((o) => !o)}
      >
        <Download size={14} aria-hidden />
        <span className="hidden @md:inline">Export</span>
      </button>
      {open && (
        <div className="menu absolute bottom-full right-0 z-20 mb-1 min-w-44" role="menu">
          {heading && <p className="border-b border-surface-border px-3 py-1.5 text-xs text-gray-400">{heading}</p>}
          {(['csv', 'xlsx', 'parquet'] as const).map((fmt) => (
            <button
              key={fmt}
              role="menuitem"
              className="menu-item"
              onClick={() => { setOpen(false); onExport(fmt) }}
            >
              Export {fmt.toUpperCase()}
            </button>
          ))}
        </div>
      )}
    </div>
  )
}

export function FilterPopout({ state, draft, options, totalOptionCount, sortDir, onDraftChange, onSort, onApply, onClear, onClose }: FilterPopoutProps) {
  const visibleOptions = options.slice(0, VALUE_LIST_LIMIT)
  const visibleKeys = visibleOptions.map((option) => option.key)
  const visibleSelectedCount = visibleKeys.filter((key) => draft.selected.has(key)).length
  const allVisibleSelected = visibleKeys.length > 0 && visibleSelectedCount === visibleKeys.length
  const someVisibleSelected = visibleSelectedCount > 0 && !allVisibleSelected

  const setSelected = (selected: Set<string>) => onDraftChange({ ...draft, selected })
  const toggleVisible = () => {
    const next = new Set(draft.selected)
    if (allVisibleSelected) {
      for (const key of visibleKeys) next.delete(key)
    } else {
      for (const key of visibleKeys) next.add(key)
    }
    setSelected(next)
  }

  return (
    <div
      data-filter-popout="true"
      className="fixed z-50 max-h-[calc(100vh-12px)] w-[min(300px,calc(100vw-12px))] overflow-y-auto rounded-lg border border-surface-border bg-surface-raised shadow-2xl shadow-black/50"
      style={{ left: state.left, top: state.top }}
    >
      <div className="flex items-center justify-between border-b border-surface-border px-3 py-2">
        <div className="min-w-0">
          <p className="truncate font-mono text-xs font-semibold text-gray-200">{state.column}</p>
          <p className="text-2xs text-gray-500">{draft.selected.size.toLocaleString()} selected</p>
        </div>
        <button className="icon-btn h-6 w-6" onClick={onClose} aria-label="Close filter">
          <X size={12} aria-hidden />
        </button>
      </div>

      <div className="border-b border-surface-border/60 p-2">
        <button className="menu-item rounded-md" onClick={() => onSort('asc')}>
          <ArrowUp size={12} aria-hidden />
          Sort ascending
          {sortDir === 'asc' && <Check size={12} className="ml-auto text-brand" aria-hidden />}
        </button>
        <button className="menu-item rounded-md" onClick={() => onSort('desc')}>
          <ArrowDown size={12} aria-hidden />
          Sort descending
          {sortDir === 'desc' && <Check size={12} className="ml-auto text-brand" aria-hidden />}
        </button>
      </div>

      <div className="space-y-2 border-b border-surface-border/60 p-2">
        <label htmlFor="grid-filter-condition" className="field-label block">Condition</label>
        <input
          id="grid-filter-condition"
          className="field-input h-7 py-0 font-mono text-2xs"
          placeholder="contains text, >10, != blank"
          value={draft.condition}
          onChange={(event) => onDraftChange({ ...draft, condition: event.target.value })}
        />
      </div>

      <div className="p-2">
        <div className="relative mb-2">
          <Search size={11} className="pointer-events-none absolute left-2 top-1/2 -translate-y-1/2 text-gray-500" aria-hidden />
          <input
            className="field-input h-7 py-0 pl-6 pr-2 text-2xs"
            placeholder="Search values..."
            aria-label="Search values"
            value={draft.search}
            onChange={(event) => onDraftChange({ ...draft, search: event.target.value })}
            autoFocus
          />
        </div>

        <button className="mb-1 flex w-full items-center gap-2 rounded px-1.5 py-1 text-left text-xs text-gray-300 hover:bg-surface-overlay" onClick={toggleVisible}>
          {allVisibleSelected ? <CheckSquare size={13} aria-hidden /> : someVisibleSelected ? <MinusSquare size={13} aria-hidden /> : <Square size={13} aria-hidden />}
          <span className="flex-1">Select all shown</span>
          <span className="text-2xs text-gray-500">{visibleOptions.length.toLocaleString()}</span>
        </button>

        <div className="max-h-52 overflow-y-auto rounded border border-surface-border/50 bg-surface/50 p-1">
          {visibleOptions.length === 0 ? (
            <p className="px-2 py-4 text-center text-xs text-gray-500">No values found</p>
          ) : (
            visibleOptions.map((option) => {
              const selected = draft.selected.has(option.key)
              return (
                <button
                  key={option.key}
                  type="button"
                  aria-pressed={selected}
                  className="flex w-full items-center gap-2 rounded px-1.5 py-1 text-left text-xs text-gray-300 hover:bg-surface-overlay"
                  onClick={() => {
                    const next = new Set(draft.selected)
                    if (selected) next.delete(option.key)
                    else next.add(option.key)
                    setSelected(next)
                  }}
                >
                  {selected ? <CheckSquare size={13} aria-hidden /> : <Square size={13} aria-hidden />}
                  <span className="min-w-0 flex-1 truncate whitespace-pre font-mono"><VisibleWhitespace value={option.label} /></span>
                  {option.count > 0 && <span className="text-2xs tabular-nums text-gray-500">
                    {option.count.toLocaleString()}{option.scope === 'page' ? ' on page' : ''}
                  </span>}
                </button>
              )
            })
          )}
        </div>
        {options.length > VALUE_LIST_LIMIT && (
          <p className="mt-1 text-2xs text-gray-500">{VALUE_LIST_LIMIT.toLocaleString()} of {totalOptionCount.toLocaleString()} suggested values shown</p>
        )}
        <p className="mt-1 text-2xs text-gray-500">Common values and values on this page. Use Condition to match other values across all rows.</p>
      </div>

      <div className="flex items-center justify-between border-t border-surface-border bg-surface/70 px-3 py-2">
        <button className="text-xs text-gray-500 hover:text-gray-300" onClick={onClear}>Clear</button>
        <div className="flex items-center gap-2">
          <button className="btn-ghost px-2 py-1 text-xs" onClick={onClose}>Cancel</button>
          <button className="btn-primary px-2.5 py-1 text-xs" onClick={onApply}>Apply</button>
        </div>
      </div>
    </div>
  )
}

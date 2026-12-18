import { useEffect, useRef } from 'react'
import { Copy, Filter, FilterX, Plus } from 'lucide-react'
import { gridToSteps, type StepDraft } from './toSteps'
import type { ColumnFilterState } from './model'
import { valueKey } from './utils'

export interface CellMenuState {
  rowIndex: number
  column: string
  value: unknown
  x: number
  y: number
}

/** The grid condition that drops one value (or blanks) from a column. */
export function excludeCondition(value: unknown): string {
  return value == null || value === '' ? '!=blank' : `!=${String(value)}`
}

/** The column filter that keeps only one value (or blanks). */
export function onlyFilter(value: unknown): ColumnFilterState {
  return { selected: [valueKey(value)], condition: '' }
}

/** Steps that keep, or drop, the rows holding one value of a column. */
export function valueSteps(column: string, value: unknown, keep: boolean): StepDraft[] {
  const filter: ColumnFilterState = keep ? onlyFilter(value) : { selected: null, condition: excludeCondition(value) }
  const steps = gridToSteps({ [column]: filter }, null, 'asc')
  if (keep) return steps
  const shown = value == null || value === '' ? 'blank' : String(value)
  return steps.map((step) => ({ ...step, name: `Remove rows where ${column} is ${shown}` }))
}

/** Right-click (or Shift+F10) menu for one cell: filter by its value, make that a step, or copy it. */
export function CellMenu({ menu, onClose, onFilter, onMakeSteps, onCopy }: {
  menu: CellMenuState
  onClose: () => void
  onFilter: (column: string, filter: ColumnFilterState) => void
  onMakeSteps?: (steps: StepDraft[]) => void | Promise<void>
  onCopy: () => void
}) {
  const ref = useRef<HTMLDivElement>(null)
  useEffect(() => {
    ref.current?.querySelector<HTMLButtonElement>('[role="menuitem"]')?.focus()
    const onPointerDown = (event: PointerEvent) => {
      if (!ref.current?.contains(event.target as Node)) onClose()
    }
    const onKeyDown = (event: KeyboardEvent) => { if (event.key === 'Escape') onClose() }
    window.addEventListener('pointerdown', onPointerDown)
    window.addEventListener('keydown', onKeyDown)
    return () => {
      window.removeEventListener('pointerdown', onPointerDown)
      window.removeEventListener('keydown', onKeyDown)
    }
  }, [onClose])

  const { column, value } = menu
  const shown = value == null || value === '' ? 'blank' : String(value)
  const label = shown.length > 24 ? `${shown.slice(0, 24)}…` : shown
  const act = (action: () => unknown) => () => { onClose(); void action() }
  return (
    <div ref={ref} role="menu" aria-label={`Actions for ${column} = ${label}`} className="menu fixed z-40 min-w-56"
      style={{ left: Math.min(menu.x, window.innerWidth - 240), top: Math.min(menu.y, window.innerHeight - 200) }}>
      <p className="border-b border-surface-border px-3 py-1.5 text-xs text-gray-400">
        <span className="font-mono">{column}</span> = <span className="font-mono text-gray-200">{label}</span>
      </p>
      <button type="button" role="menuitem" className="menu-item" onClick={act(() => onFilter(column, onlyFilter(value)))}>
        <Filter size={12} aria-hidden /> Show only this value
      </button>
      <button type="button" role="menuitem" className="menu-item"
        onClick={act(() => onFilter(column, { selected: null, condition: excludeCondition(value) }))}>
        <FilterX size={12} aria-hidden /> Hide this value
      </button>
      {onMakeSteps && <>
        <button type="button" role="menuitem" className="menu-item" onClick={act(() => onMakeSteps(valueSteps(column, value, true)))}>
          <Plus size={12} aria-hidden /> Step: keep only rows with this value
        </button>
        <button type="button" role="menuitem" className="menu-item" onClick={act(() => onMakeSteps(valueSteps(column, value, false)))}>
          <Plus size={12} aria-hidden /> Step: remove rows with this value
        </button>
      </>}
      <button type="button" role="menuitem" className="menu-item" onClick={act(onCopy)}>
        <Copy size={12} aria-hidden /> Copy value
      </button>
    </div>
  )
}

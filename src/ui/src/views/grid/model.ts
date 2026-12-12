import type { Row } from '../../types'

export const DEFAULT_PAGE_SIZE = 100

export const PAGE_SIZE_OPTIONS = [50, 100, 250, 500, 1000] as const

/** Start of the last page, including when it contains fewer than pageSize rows. */
export function lastPageOffset(total: number, pageSize: number) {
  return Math.max(0, Math.ceil(total / pageSize) - 1) * pageSize
}

export function pageRange(offset: number, pageSize: number, total: number, visibleCount: number) {
  return {
    showingFrom: total === 0 ? 0 : offset + 1,
    showingTo: total === 0 ? 0 : Math.min(offset + visibleCount, total),
    currentPage: total === 0 ? 0 : Math.floor(offset / pageSize) + 1,
    totalPages: total === 0 ? 0 : Math.ceil(total / pageSize),
  }
}

export const ROW_HEADER_WIDTH = 76

export const DATA_COLUMN_WIDTH = 156

export const NULL_KEY = '__REFINERY_NULL__'

export const VALUE_LIST_LIMIT = 250

export type SortDir = 'asc' | 'desc'

export interface ColumnFilterState {
  selected: string[] | null
  condition: string
}

export interface FilterDraft {
  column: string
  search: string
  selected: Set<string>
  condition: string
}

export interface FilterPopupState {
  column: string
  left: number
  top: number
}

export type GridRow = Row & {
  __rowIndex: number
}

// ── MemoVirtualRow ────────────────────────────────────────────────────────────
// A memoised table row that only re-renders when its own data or active-cell
// state changes.  During scroll the vast majority of rows have no active state,
// so they bail out immediately without calling flexRender on every cell.

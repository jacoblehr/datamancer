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

export const ROW_HEADER_WIDTH = 60

/** Width of a column before rows arrive, and of a pinned column's fallback. */
export const DATA_COLUMN_WIDTH = 156
export const MIN_COLUMN_WIDTH = 96
export const MAX_COLUMN_WIDTH = 320
/** Approximate width of one monospace character at text-xs. */
const CHAR_WIDTH = 7.2
/** Header chrome around the name: type glyph, sort and filter buttons, padding. */
const HEADER_CHROME = 112
/** Cell chrome around the value: padding and the copy button. */
const CELL_CHROME = 40

/**
 * A column's width from its name and sample values: wide enough for the name
 * and for most values (90th percentile, so one long value doesn't widen it),
 * within MIN/MAX_COLUMN_WIDTH.
 */
export function columnWidth(name: string, values: readonly unknown[]): number {
  const lengths = values
    .map((value) => value == null ? 4 : (typeof value === 'object' ? JSON.stringify(value) : String(value)).length)
    .sort((a, b) => a - b)
  const typical = lengths.length ? lengths[Math.min(lengths.length - 1, Math.floor(lengths.length * 0.9))] : 0
  const width = Math.max(name.length * CHAR_WIDTH + HEADER_CHROME, typical * CHAR_WIDTH + CELL_CHROME)
  return Math.round(Math.min(MAX_COLUMN_WIDTH, Math.max(MIN_COLUMN_WIDTH, width)))
}

export const NULL_KEY = '__DATAMANCER_NULL__'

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

export interface GridRow {
  index: number
  values: Row
}

export interface GridCellAddress {
  rowIndex: number
  column: string
}

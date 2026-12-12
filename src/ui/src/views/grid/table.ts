import { columnVisibilityFeature, tableFeatures, type ColumnDef, type Row, type Table } from '@tanstack/react-table'
import type { GridRow } from './model'

// Paging, sorting and filtering run in the backend. The grid needs the core
// row model and the visible-cell accessors, so only column visibility is enabled.
export const gridFeatures = tableFeatures({ columnVisibilityFeature })
export type GridFeatures = typeof gridFeatures

export type GridColumnDef = ColumnDef<GridFeatures, GridRow>
export type GridTable = Table<GridFeatures, GridRow>
export type GridTableRow = Row<GridFeatures, GridRow>

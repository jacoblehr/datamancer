import type { PaletteCommand } from '../../store/paletteStore'
import type { TransformOp } from '../../types'
import { OP_LABELS } from './stepText'

/**
 * Operations the palette adds in one go: they need only a column, so the
 * step is complete (and valid) the moment it is created. Others need settings
 * and are added from the step editor.
 */
export const QUICK_COLUMN_OPS: readonly TransformOp[] = [
  'trim', 'lowercase', 'uppercase', 'titlecase', 'parse_number', 'parse_currency', 'parse_date', 'parse_boolean',
  'validate_email', 'validate_url', 'extract_domain',
]

const GROUP = 'This workflow'

export interface WorkflowCommandContext {
  /** Why Run is unavailable, or null when it can run. */
  runDisabledReason: string | null
  run: () => void
  showData: () => void
  showProfile: () => void
  /** Present when the workflow has a compare step. */
  showCompare?: () => void
  showInput: () => void
  showResult: () => void
  /** Columns of the data shown. */
  columns: readonly string[]
  /** The column of the selected cell or inspected column, if any. */
  focusedColumn: string | null
  goToColumn: (column: string) => void
  addColumnStep: (op: TransformOp, column: string) => void
  addDedupStep: () => void
}

/** The workflow's own commands for the Ctrl+K palette. */
export function workflowCommands(context: WorkflowCommandContext): PaletteCommand[] {
  const { columns, focusedColumn } = context
  const commands: PaletteCommand[] = []
  if (!context.runDisabledReason) {
    commands.push({ id: 'wf:run', label: 'Run workflow', meta: 'Ctrl+Enter', keywords: 'run execute start', group: GROUP, kind: 'run', run: context.run })
  }
  commands.push(
    { id: 'wf:data', label: 'Show data', meta: 'Ctrl+1', keywords: 'view grid table data rows', group: GROUP, kind: 'view', run: context.showData },
    { id: 'wf:profile', label: 'Show profile', meta: 'Ctrl+2', keywords: 'view profile statistics quality issues', group: GROUP, kind: 'view', run: context.showProfile },
  )
  if (context.showCompare) {
    commands.push({ id: 'wf:compare', label: 'Show compare findings', meta: 'Compare view', keywords: 'view compare findings differences', group: GROUP, kind: 'view', run: context.showCompare })
  }
  commands.push(
    { id: 'wf:input', label: 'Show input', meta: 'Data before any step', keywords: 'view input start source', group: GROUP, kind: 'view', run: context.showInput },
    { id: 'wf:result', label: 'Show result', meta: 'Data after every step', keywords: 'view result end output', group: GROUP, kind: 'view', run: context.showResult },
  )
  // The focused column's step commands lead; every other column's appear once the person types.
  const ordered = focusedColumn && columns.includes(focusedColumn) ? [focusedColumn, ...columns.filter((c) => c !== focusedColumn)] : [...columns]
  for (const column of ordered) {
    for (const op of QUICK_COLUMN_OPS) {
      commands.push({
        id: `wf:step:${op}:${column}`,
        label: `Add step: ${OP_LABELS[op]} · ${column}`,
        meta: column === focusedColumn ? 'Selected column' : 'Column step',
        keywords: `add step new ${op.replace(/_/g, ' ')} ${column}`,
        group: GROUP,
        kind: 'step',
        searchOnly: column !== focusedColumn,
        run: () => context.addColumnStep(op, column),
      })
    }
  }
  commands.push({ id: 'wf:dedup', label: `Add step: ${OP_LABELS.dedup_rows}`, meta: 'Whole rows', keywords: 'add step new dedup duplicates distinct', group: GROUP, kind: 'step', searchOnly: true, run: context.addDedupStep })
  for (const column of columns) {
    commands.push({ id: `wf:column:${column}`, label: `Go to column ${column}`, meta: 'Show it in the data and inspect it', keywords: `column jump go find ${column}`, group: GROUP, kind: 'column', searchOnly: true, run: () => context.goToColumn(column) })
  }
  return commands
}

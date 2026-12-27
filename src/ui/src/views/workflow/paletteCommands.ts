import type { PaletteCommand } from '../../store/paletteStore'
import { stepTargets, type StepTarget } from './stepDraftCommands'
import { OP_LABELS } from './stepText'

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
  draftStep: (target: StepTarget) => void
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
  for (const target of stepTargets(columns, focusedColumn)) {
    const { op, column, selected } = target
    commands.push({
      id: column ? `wf:step:${op}:${column}` : 'wf:dedup',
      label: `Add step: ${OP_LABELS[op]}${column ? ` · ${column}` : ''}`,
      meta: selected ? 'Selected column' : column ? 'Column step' : 'Whole rows',
      keywords: `add step new ${op.replace(/_/g, ' ')} ${column}`,
      group: GROUP,
      kind: 'step',
      searchOnly: !selected,
      stepTarget: target,
      run: () => context.draftStep(target),
    })
  }
  for (const column of columns) {
    commands.push({ id: `wf:column:${column}`, label: `Go to column ${column}`, meta: 'Show it in the data and inspect it', keywords: `column jump go find ${column}`, group: GROUP, kind: 'column', searchOnly: true, run: () => context.goToColumn(column) })
  }
  return commands
}

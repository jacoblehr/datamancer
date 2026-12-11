import type { ColumnStats, InputStats, Run } from '../../types'

export interface ColumnChange {
  name: string
  status: 'added' | 'removed' | 'kept'
  before?: ColumnStats
  after?: ColumnStats
  /** Values present now but not before (low-cardinality columns only). */
  newValues: string[]
  /** Values present before but not now. */
  goneValues: string[]
  /** Something worth a reader's attention changed. */
  changed: boolean
}

export interface InputComparison {
  input: string
  rows: [number | undefined, number | undefined]
  columns: ColumnChange[]
}

export interface StepComparison {
  stepId: string
  name: string
  rowsOut: [number | undefined, number | undefined]
  emptied: [number, number]
}

export interface RunComparison {
  inputs: InputComparison[]
  steps: StepComparison[]
  rowsOut: [number, number]
}

export function nullRate(stats: ColumnStats | undefined, rows: number | undefined): number | undefined {
  if (!stats || !rows) return undefined
  return stats.nulls / rows
}

function compareStats(input: string, before?: InputStats, after?: InputStats): InputComparison {
  const prev = new Map((before?.columns ?? []).map((c) => [c.name, c]))
  const next = new Map((after?.columns ?? []).map((c) => [c.name, c]))
  const names = [...new Set([...next.keys(), ...prev.keys()])]
  const columns = names.map((name): ColumnChange => {
    const b = prev.get(name)
    const a = next.get(name)
    const status = !b ? 'added' : !a ? 'removed' : 'kept'
    const trim = (values?: string[]) => new Set((values ?? []).map((v) => v.trim()))
    const bv = trim(b?.values)
    const av = trim(a?.values)
    const comparable = Boolean(b?.values && a?.values)
    const newValues = comparable ? [...av].filter((v) => !bv.has(v)) : []
    const goneValues = comparable ? [...bv].filter((v) => !av.has(v)) : []
    const rateBefore = nullRate(b, before?.rows) ?? 0
    const rateAfter = nullRate(a, after?.rows) ?? 0
    const changed = status !== 'kept' || newValues.length > 0 || goneValues.length > 0 ||
      Math.abs(rateAfter - rateBefore) >= 0.05 || b?.type !== a?.type
    return { name, status, before: b, after: a, newValues, goneValues, changed }
  })
  return { input, rows: [before?.rows, after?.rows], columns }
}

/** What changed between two runs: inputs (schema, values, null rates), each step, and the output size. */
export function compareRuns(older: Run, newer: Run): RunComparison {
  const inputs = [compareStats('primary input', older.inputStats, newer.inputStats)]
  const refs = [...new Set([...Object.keys(older.referenceInputs ?? {}), ...Object.keys(newer.referenceInputs ?? {})])].sort()
  for (const ref of refs) {
    inputs.push(compareStats(ref, older.referenceInputs?.[ref]?.stats, newer.referenceInputs?.[ref]?.stats))
  }
  const emptied = (m?: { newNulls?: Record<string, number> }) => Object.values(m?.newNulls ?? {}).reduce((a, n) => a + n, 0)
  const prevSteps = new Map((older.stepMetrics ?? []).map((m) => [m.stepId, m]))
  const nextSteps = new Map((newer.stepMetrics ?? []).map((m) => [m.stepId, m]))
  const stepIds = [...new Set([...(newer.stepMetrics ?? []).map((m) => m.stepId), ...(older.stepMetrics ?? []).map((m) => m.stepId)])]
  const steps = stepIds.map((stepId) => {
    const b = prevSteps.get(stepId)
    const a = nextSteps.get(stepId)
    return { stepId, name: (a ?? b)!.name, rowsOut: [b?.rowsOut, a?.rowsOut] as [number | undefined, number | undefined], emptied: [emptied(b), emptied(a)] as [number, number] }
  })
  return { inputs, steps, rowsOut: [older.metrics.rowsOut, newer.metrics.rowsOut] }
}

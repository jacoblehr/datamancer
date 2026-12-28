import { describe, expect, it } from 'vitest'
import { investigationReducer, initialInvestigationState, originStatusApplies, type InvestigationState } from './compareInvestigation'
import type { FindingRow, Run } from '../../types'

const finding: FindingRow = { id: 'finding-1', customer_id: '42', category: 'value_discrepancy', fieldResult: 'different', field: 'balance', expected: 100, actual: 90 }
const run = (id: string, patch: Partial<Run> = {}): Run => ({
  id, workflowId: 'workflow', status: 'succeeded', phase: 'publish', inputFiles: {},
  metrics: { rowsIn: 1, rowsOut: 1, duration: 0 },
  startedAt: '2026-01-01T00:00:00Z', compareSummaries: { compare: { stepId: 'compare', expectedRows: 1, actualRows: 1, expectedUniqueKeys: 1, actualUniqueKeys: 1, expectedDuplicateKeys: 0, actualDuplicateKeys: 0, expectedNullKeys: 0, actualNullKeys: 0, matched: 0, discrepant: 1, missing: 0, unexpected: 0, tolerated: 0, fieldsCompared: 1 } }, ...patch,
})

const state = (patch: Partial<InvestigationState> = {}): InvestigationState => ({ ...initialInvestigationState('inputs-a'), ...patch })

describe('compare investigation reducer', () => {
  it('selects submitted terminal runs and only retains a matching direct rerun origin', () => {
    const pending = investigationReducer(state({ originFinding: finding, originRunId: 'origin' }), {
      type: 'RERUN_REQUESTED', originFinding: finding, originRunId: 'origin', stepId: 'compare', inputContextKey: 'inputs-a',
    })
    const direct = investigationReducer(pending, { type: 'NEW_TERMINAL_RUN', source: 'submitted', run: run('rerun', { previousRunId: 'origin' }) })
    expect(direct.selectedCompareRun?.id).toBe('rerun')
    expect(direct.originFinding).toEqual(finding)
    expect(investigationReducer(pending, { type: 'NEW_TERMINAL_RUN', source: 'submitted', run: run('failed', { status: 'failed', previousRunId: 'other' }) }).originFinding).toBeNull()
    expect(investigationReducer(pending, { type: 'NEW_TERMINAL_RUN', source: 'submitted', run: run('unmatched', { compareSummaries: undefined }) }).selectedCompareRun?.id).toBe('unmatched')
  })

  it('does not attribute a discovered terminal run to the pending investigation', () => {
    const pending = investigationReducer(state({ selectedCompareRun: run('origin') }), {
      type: 'RERUN_REQUESTED', originFinding: finding, originRunId: 'origin', stepId: 'compare', inputContextKey: 'inputs-a',
    })
    const discovered = run('external', { status: 'failed', previousRunId: 'origin', compareSummaries: undefined })
    const next = investigationReducer(pending, { type: 'NEW_TERMINAL_RUN', source: 'discovered', run: discovered })
    expect(next.selectedCompareRun).toBe(discovered)
    expect(next.originFinding).toBeNull()
    expect(next.originRunId).toBeNull()
    expect(next.pendingRerun).toBeNull()
  })

  it('selects the exact historical run read-only and clears rerun context', () => {
    const next = investigationReducer(state({ originFinding: finding, originRunId: 'origin' }), { type: 'SELECT_HISTORICAL_RUN', run: run('older'), stepId: 'compare' })
    expect(next.selectedCompareRun?.id).toBe('older')
    expect(next.originFinding).toBeNull()
    expect(next.pendingRerun).toBeNull()
  })

  it('keeps the selected historical run when changing steps and clears origin if the step changes', () => {
    const selected = state({ selectedCompareRun: run('older'), selectedCompareStepId: 'compare', originFinding: finding, originRunId: 'origin' })
    const next = investigationReducer(selected, { type: 'SELECT_STEP', stepId: 'other', latestRun: run('latest') })
    expect(next.selectedCompareRun?.id).toBe('older')
    expect(next.selectedCompareStepId).toBe('other')
    expect(next.originFinding).toBeNull()
  })

  it('clears an origin when selecting the first explicit step context', () => {
    const next = investigationReducer(state({ originFinding: finding, originRunId: 'origin' }), { type: 'SELECT_STEP', stepId: 'other', latestRun: run('latest') })
    expect(next.originFinding).toBeNull()
    expect(next.originRunId).toBeNull()
  })

  it('invalidates all evidence and requests the default view when input context changes', () => {
    const next = investigationReducer(state({ selectedCompareRun: run('older'), originFinding: finding, originRunId: 'origin' }), { type: 'INPUT_CONTEXT_CHANGED', inputContextKey: 'inputs-b' })
    expect(next.selectedCompareRun).toBeNull()
    expect(next.originFinding).toBeNull()
    expect(next.pendingRerun).toBeNull()
    expect(next.resetToDefault).toBe(true)
  })

  it('records the exact origin and pending rerun context before save-and-run', () => {
    const next = investigationReducer(state(), { type: 'RERUN_REQUESTED', originFinding: finding, originRunId: 'origin', stepId: 'compare', inputContextKey: 'inputs-a' })
    expect(next.originRunId).toBe('origin')
    expect(next.pendingRerun).toEqual({ originRunId: 'origin', stepId: 'compare', inputContextKey: 'inputs-a' })
  })
})

describe('investigationForContext', () => {
  it('returns only context-valid reducer state during an input change', async () => {
    const { investigationForContext } = await import('./compareInvestigation')
    expect(typeof investigationForContext).toBe('function')
    if (typeof investigationForContext !== 'function') return
    const selected = state({ selectedCompareRun: run('historical'), originFinding: finding, originRunId: 'origin', pendingRerun: { originRunId: 'origin', stepId: 'compare', inputContextKey: 'inputs-a' } })
    expect(investigationForContext(selected, 'inputs-a')).toBe(selected)
    const invalid = investigationForContext(selected, 'inputs-b')
    expect(invalid.inputContextKey).toBe('inputs-b')
    expect(invalid.selectedCompareRun).toBeNull()
    expect(invalid.originFinding).toBeNull()
    expect(invalid.originRunId).toBeNull()
    expect(invalid.pendingRerun).toBeNull()
    expect(invalid.resetToDefault).toBe(true)
  })
})

describe('originStatusApplies', () => {
  it('requires the direct previous run, succeeded terminal state, and persisted compare evidence', () => {
    expect(originStatusApplies(run('rerun', { previousRunId: 'origin' }), 'origin', 'compare')).toBe(true)
    expect(originStatusApplies(run('other', { previousRunId: 'other' }), 'origin', 'compare')).toBe(false)
    expect(originStatusApplies(run('failed', { previousRunId: 'origin', status: 'failed' }), 'origin', 'compare')).toBe(false)
    expect(originStatusApplies(run('unmatched', { previousRunId: 'origin', compareSummaries: undefined }), 'origin', 'compare')).toBe(false)
  })
})

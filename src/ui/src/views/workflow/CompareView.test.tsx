import { describe, expect, it, vi } from 'vitest'
import { renderToStaticMarkup } from 'react-dom/server'
import { api } from '../../api/index'
import { workflowApi } from '../../api/workflow'
import { CompareView, requestOwns, valueClass } from './CompareView'
import { ComparedValues, earlierSteps, FindingDrawer, sideRows, SourceRecords } from './FindingDrawer'

vi.mock('../../api/index', () => ({ api: vi.fn() }))
import { alignSourceColumns, categoryDeltas, completeKey, findingIdentity, isCompleteKey, queryKeyIfComplete, rerunFindingStatus, rerunSummaryStatus, serializeCompleteKey, sourceGroupLabel, summaryCategories } from './compareFindings'
import type { CompareSummary, FindingRow, Run, WorkflowStep } from '../../types'

const summary: CompareSummary = { stepId: 'compare', expectedRows: 3, actualRows: 3, expectedUniqueKeys: 3, actualUniqueKeys: 3, expectedDuplicateKeys: 1, actualDuplicateKeys: 0, expectedNullKeys: 0, actualNullKeys: 0, matched: 1, discrepant: 1, missing: 1, unexpected: 0, tolerated: 0, fieldsCompared: 2 }
const step: WorkflowStep = { id: 'compare', type: 'transform', name: 'Compare', enabled: true, position: 0, config: { op: 'compare' } }
const run: Run = { id: 'run-1', workflowId: 'workflow', status: 'succeeded', phase: 'publish', inputFiles: {}, metrics: { rowsIn: 3, rowsOut: 3, duration: 0 }, startedAt: '2026-01-01T00:00:00Z', compareSummaries: { compare: summary } }

const finding: FindingRow = { id: '1', customer_id: '42', category: 'value_discrepancy', fieldResult: 'different', field: 'balance', expected: 100, actual: 90, delta: 10, tolerance: 0, expectedRowIds: ['expected:1'], actualRowIds: ['actual:2'] }

describe('compareFindings', () => {
  it('serializes complete keys and exact finding identities deterministically', () => {
    expect(completeKey(finding)).toEqual({ customer_id: '42' })
    expect(serializeCompleteKey({ z: '2', a: '1' })).toBe('{"a":"1","z":"2"}')
    expect(findingIdentity(finding)).toContain('value_discrepancy')
    expect(isCompleteKey({ customer_id: '42' }, ['customer_id'])).toBe(true)
    expect(isCompleteKey({}, ['customer_id'])).toBe(false)
  })
  it('classifies cleared, unchanged, and changed rerun findings', () => {
    expect(rerunFindingStatus(finding, [])).toBe('Cleared')
    expect(rerunFindingStatus(finding, [{ ...finding, id: 'new-finding-id' }])).toBe('Still present')
    expect(rerunFindingStatus(finding, [{ ...finding, actual: 95 }])).toBe('Changed')
    expect(rerunFindingStatus(finding, [{ ...finding, category: 'missing' }])).toBe('Changed')
  })
  it('fails closed when the rerun has not persisted findings', () => {
    expect((rerunFindingStatus as unknown as (original: FindingRow, next: FindingRow[], persisted: boolean) => string | null)(finding, [], false)).toBeNull()
  })
  it('does not call a rerun cleared while non-discrepancy findings remain', () => {
    for (const current of [
      { ...summary, discrepant: 0 },
      { ...summary, discrepant: 0, missing: 1 },
      { ...summary, discrepant: 0, missing: 0, unexpected: 1 },
      { ...summary, discrepant: 0, missing: 0, expectedDuplicateKeys: 1 },
    ]) {
      expect(rerunSummaryStatus(summary, current)).not.toBe('Cleared')
    }
    expect(rerunSummaryStatus(summary, { ...summary, discrepant: 0, missing: 0, expectedDuplicateKeys: 0 })).toBe('Cleared')
  })
  it('fails closed for unmatched rerun summaries', () => {
    expect(rerunSummaryStatus(null, summary)).toBeNull()
    expect(rerunSummaryStatus(summary, null)).toBeNull()
  })

  it('keeps every summary category visible, including zero counts', () => {
    expect(summaryCategories(summary).map((item) => item.label)).toEqual(['Different', 'Tolerated', 'Missing', 'Unexpected', 'Duplicate key'])
    expect(summaryCategories(summary).find((item) => item.id === 'unexpected')?.count).toBe(0)
  })
  it('computes category deltas for a persisted rerun', () => {
    expect(categoryDeltas(summary, { ...summary, discrepant: 0, missing: 2 })).toEqual({ value_discrepancy: -1, tolerated: 0, missing: 1, unexpected: 0, duplicate_key: 0 })
  })
  it('aligns mapped columns before one-sided source columns', () => {
    expect(alignSourceColumns({ id: 1, onlyExpected: 'x' }, { id: 1, onlyActual: 'y' }, ['id'])).toEqual(['id', 'onlyExpected', 'onlyActual'])
  })
  it('only serializes a complete composite key and labels bounded duplicate groups', () => {
    expect(queryKeyIfComplete({ account: 'a', region: '' }, ['account', 'region'])).toBeUndefined()
    expect(queryKeyIfComplete({ account: 'a', region: 'west' }, ['account', 'region'])).toEqual({ account: 'a', region: 'west' })
    expect(sourceGroupLabel({ category: 'duplicate_key', reason: 'null_key', rowCount: 53 })).toBe('null_key · 53 rows (showing up to 50)')
  })
})

describe('CompareView request ownership', () => {
  it('rejects a slower response after a newer list or detail request owns the context', () => {
    expect(requestOwns(1, 2)).toBe(false)
    expect(requestOwns(2, 2)).toBe(true)
  })
})

describe('CompareView', () => {
  it('shows an unavailable state until a compare run exists', () => {
    expect(renderToStaticMarkup(<CompareView run={null} step={step} />)).toContain('No comparison yet')
  })

  it('keeps a failed rerun distinct, shows its error, and never claims a finding status', () => {
    const html = renderToStaticMarkup(<CompareView run={{ ...run, id: 'rerun', status: 'failed', compareSummaries: undefined, error: 'reference input missing column balance' }} step={step}
      originFinding={finding} originRunId="run-1" onOpenRunDetails={() => undefined} onRunComparison={() => undefined} />)
    expect(html).toContain('Comparison run failed')
    expect(html).toContain('Run rerun failed before findings were recorded.')
    expect(html).toContain('reference input missing column balance')
    expect(html).toContain('role="alert"')
    expect(html).toContain('has not been checked')
    expect(html).toContain('View run details')
    expect(html).not.toContain('Cleared')
    expect(html).not.toContain('A successful compare run is required')
  })

  it('uses the readable red for the failed-run error', () => {
    const html = renderToStaticMarkup(<CompareView run={{ ...run, status: 'failed', compareSummaries: undefined, error: 'boom' }} step={step} />)
    expect(html).toMatch(/role="alert" class="[^"]*text-\[rgb\(248_113_113\)\]/)
  })

  it('distinguishes cancelled and in-progress runs from failures', () => {
    const cancelled = renderToStaticMarkup(<CompareView run={{ ...run, status: 'cancelled', compareSummaries: undefined }} step={step} />)
    expect(cancelled).toContain('Comparison run cancelled')
    expect(cancelled).not.toContain('role="alert"')
    expect(renderToStaticMarkup(<CompareView run={{ ...run, status: 'running' }} step={step} />)).toContain('Comparison running')
  })

  it('shows the exact unmatched-step message and run-details action without a status', () => {
    const html = renderToStaticMarkup(<CompareView run={{ ...run, id: 'unmatched-run', compareSummaries: undefined }} step={step} onOpenRunDetails={() => undefined} />)
    expect(html).toContain('compare step has no findings in this run')
    expect(html).toContain('View run details')
    expect(html).not.toContain('Cleared')
    expect(html).not.toContain('Still present')
    expect(html).not.toContain('Changed')
  })

  it('offers a findings export only when the workflow provides one', () => {
    expect(renderToStaticMarkup(<CompareView run={run} step={step} onExportFindings={() => undefined} />)).toContain('Export findings')
    expect(renderToStaticMarkup(<CompareView run={run} step={step} />)).not.toContain('Export findings')
  })

  it('labels a run with no earlier comparison without exposing a finding status', () => {
    const html = renderToStaticMarkup(<CompareView run={run} step={step} />)
    expect(html).toContain('No earlier comparison to compare against')
    expect(html).not.toContain('Cleared')
    expect(html).not.toContain('Still present')
    expect(html).not.toContain('Changed')
  })
  it('does not attribute a later unrelated run to an old originating finding', () => {
    const html = renderToStaticMarkup(<CompareView run={{ ...run, id: 'later', previousRunId: 'different-run' }} step={step} originFinding={finding} originRunId="origin-run" />)
    expect(html).toContain('Not comparable with the previous run')
    expect(html).not.toContain('Cleared')
    expect(html).not.toContain('Still present')
    expect(html).not.toContain('Changed')
  })
  it('renders the exact selected historical run without substituting another run', () => {
    const historical = { ...run, id: 'older-run' }
    const html = renderToStaticMarkup(<CompareView run={historical} step={step} />)
    expect(html).toContain('Run older-run')
    expect(html).not.toContain('Run run-1')
  })

  it('withholds stale findings in the render before passive input invalidation', async () => {
    const { investigationForContext } = await import('./compareInvestigation')
    expect(typeof investigationForContext).toBe('function')
    if (typeof investigationForContext !== 'function') return
    const invalid = investigationForContext({
      selectedCompareRun: { ...run, id: 'old-run' },
      historicalRunSelected: true,
      selectedCompareStepId: 'compare',
      originFinding: finding,
      originRunId: 'origin-run',
      inputContextKey: 'old-inputs',
      pendingRerun: null,
      resetToDefault: false,
    }, 'new-inputs')
    const html = renderToStaticMarkup(<CompareView run={invalid.selectedCompareRun} step={step} originFinding={invalid.originFinding} originRunId={invalid.originRunId ?? undefined} />)
    expect(invalid.selectedCompareRun).toBeNull()
    expect(html).not.toContain('Run old-run')
    expect(html).not.toContain('balance')
    expect(html).toContain('No comparison yet')
  })

  it('derives Different and Tolerated styling from normalized fieldResult metadata', () => {
    expect(valueClass({ ...finding, category: 'value_discrepancy', fieldResult: 'different' }, 'expected')).toContain('bg-danger')
    expect(valueClass({ ...finding, category: 'value_discrepancy', fieldResult: 'tolerated', delta: 1, tolerance: 2 }, 'expected')).toContain('bg-warning')
    expect(valueClass({ ...finding, category: 'value_discrepancy', fieldResult: 'tolerated' }, 'actual')).not.toContain('bg-danger')
  })

  it('uses normalized finding IDs for sourceRows and preserves returned source values', async () => {
    vi.mocked(api)
      .mockResolvedValueOnce({ summary: {}, page: { rows: [{ category: 'value_discrepancy', field_result: 'different', field: 'balance', expected_row_ids: ['expected:1'], actual_row_ids: ['actual:2'], expected: 125, actual: 150 }], total: 1, offset: 0, limit: 100 } })
      .mockResolvedValueOnce({ rows: { 'expected:1': { balance: 125 }, 'actual:2': { balance: 150 } }, totals: { expected: 1, actual: 1 } })

    const response = await workflowApi.findings('run-1', 'compare', {})
    const row = response.page.rows[0]
    const source = await workflowApi.sourceRows('run-1', 'compare', [...(row.expectedRowIds ?? []), ...(row.actualRowIds ?? [])])

    expect(row.fieldResult).toBe('different')
    expect(api).toHaveBeenLastCalledWith('GET', '/runs/run-1/compare/compare/source-rows?ids=expected%3A1%2Cactual%3A2')
    expect(source.rows['expected:1'].balance).toBe(125)
    expect(source.rows['actual:2'].balance).toBe(150)
    expect(valueClass(row, 'expected')).toContain('bg-danger')
    expect(renderToStaticMarkup(<CompareView run={run} step={step} />)).toContain('Run comparison')
  })

  it('renders the full-width compare workbench shell for an eligible run', () => {
    const html = renderToStaticMarkup(<CompareView run={run} step={step} onRunComparison={() => undefined} />)
    expect(html).toContain('Run comparison')
    expect(html).toContain('Different')
    expect(html).toContain('Duplicate key')
    expect(html).toContain('aria-label="Filter findings"')
  })

  it('says input changes and emptied values in the summary only when they apply', () => {
    const noted = { ...run, drift: [{}, {}], stepMetrics: [{ stepId: 'x', newNulls: { email: 3 } }] } as unknown as typeof run
    const html = renderToStaticMarkup(<CompareView run={noted} step={step} />)
    expect(html).toContain('2 input changes')
    expect(html).toContain('3 values emptied')
    const quiet = renderToStaticMarkup(<CompareView run={run} step={step} />)
    expect(quiet).not.toMatch(/input change\b|input changes|emptied/)
  })

  it('says why a run failed after the comparison, with a link to its details', () => {
    const failed: Run = { ...run, status: 'failed', error: 'check "no_nulls" failed: 2 rows', checkFailure: { stepId: 'later' } as Run['checkFailure'] }
    const html = renderToStaticMarkup(<CompareView run={failed} step={step} onOpenRunDetails={() => undefined} />)
    expect(html).toContain('Could not verify')
    expect(html).toContain('no_nulls')
    expect(html).toMatch(/>Details<\/button>/)
    expect(renderToStaticMarkup(<CompareView run={run} step={step} />)).not.toContain('no_nulls')
  })

  it('disables the Run comparison action while workflow work is active', () => {
    const html = renderToStaticMarkup(<CompareView run={run} step={step} onRunComparison={() => undefined} busy />)
    expect(html).toMatch(/<button[^>]*aria-disabled="true"[^>]*>.*Run comparison/s)
  })
})

describe('FindingDrawer', () => {
  const dup: FindingRow = { id: 'd', customer_id: '7', category: 'duplicate_key', expectedRowIds: ['expected:1', 'expected:2', 'expected:3'], actualRowIds: ['actual:9'] }
  const source = {
    rows: { 'expected:1': { customer_id: '7', balance: 10 }, 'expected:2': { customer_id: '7', balance: 20 }, 'expected:3': { customer_id: '7', balance: 30 }, 'actual:9': { customer_id: '7', balance: 10 } },
    omitted: ['expected:4'],
    totals: { expected: 4, actual: 1 },
  }

  it('renders every returned row of a duplicate group with totals and omissions', () => {
    expect(sideRows(dup.expectedRowIds, source).map((entry) => entry.id)).toEqual(['expected:1', 'expected:2', 'expected:3'])
    const html = renderToStaticMarkup(<SourceRecords finding={dup} source={source} />)
    for (const value of ['>10<', '>20<', '>30<']) expect(html).toContain(value)
    expect(html).toContain('showing 3 of 4')
    expect(html).toContain('showing 1 of 1')
    expect(html).toContain('1 source rows omitted')
  })

  it('aligns a single expected/actual pair side by side', () => {
    const html = renderToStaticMarkup(<SourceRecords finding={finding} source={{ rows: { 'expected:1': { balance: 100 }, 'actual:2': { balance: 90 } }, totals: { expected: 1, actual: 1 } }} />)
    expect(html).toContain('Original records')
    expect(html).toContain('bg-danger/10')
  })

  it('leads with the compared values, so a transformed legacy value is not a dash', () => {
    const transformed: FindingRow = { id: 't', category: 'value_discrepancy', fieldResult: 'different', field: 'balance', expected: 'DOUBLE:250.0', expectedType: 'DOUBLE', actual: 'DOUBLE:275.00', actualType: 'DOUBLE', delta: '25.000', tolerance: '0.000', expectedRowIds: ['expected:1'], actualRowIds: ['actual:2'] }
    const html = renderToStaticMarkup(<FindingDrawer finding={transformed} source={{ rows: { 'expected:1': { balance_cents: 25000 }, 'actual:2': { balance: '275.00' } }, totals: { expected: 1, actual: 1 } }} loading={false} goToSteps={[]} onClose={() => undefined} onRetry={() => undefined} />)
    const [compared, records] = html.split('Original records')
    expect(compared).toContain('Compared values</caption>')
    expect(compared).toContain('>250.0</td>')
    expect(compared).toContain('>275.00</td>')
    expect(compared).toContain('>25</span>')
    expect(records).toContain('Values as they appear in each file.')
  })

  it.each([['missing', '>Present</td>.*>Absent</td>'], ['unexpected', '>Absent</td>.*>Present</td>']])('shows %s records as present or absent', (category, order) => {
    const html = renderToStaticMarkup(<ComparedValues finding={{ id: 'k', category }} />)
    expect(html).toMatch(new RegExp(order))
    expect(html).not.toContain('Delta')
  })

  it('offers only earlier steps for Go to step, in pipeline order', () => {
    const at = (id: string, position: number): WorkflowStep => ({ ...step, id, name: id, position, config: { op: 'filter' } })
    const compareStep = { ...step, position: 2 }
    expect(earlierSteps([at('later', 3), compareStep, at('b', 1), at('a', 0)], compareStep).map((s) => s.id)).toEqual(['a', 'b'])
  })

  it('renders the finding as a labelled modal drawer', () => {
    const html = renderToStaticMarkup(<FindingDrawer finding={finding} source={null} loading goToSteps={[]} onClose={() => undefined} onRetry={() => undefined} onGoToStep={() => undefined} />)
    expect(html).toContain('role="dialog"')
    expect(html).toContain('aria-modal="true"')
    expect(html).toContain('Original source rows')
    expect(html).toMatch(/<button[^>]*disabled=""[^>]*>Go to step…/)
  })
})

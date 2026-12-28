import { describe, expect, it } from 'vitest'
import { renderToStaticMarkup } from 'react-dom/server'
import type { FindingRow, Run } from '../../types'
import { blockingCompareStep, blockingFindingCount } from '../../lib/verification'
import { categoryLabel, comparePairs, findingCell, findingMeasure, pairSourceColumns, untagged } from './compareFindings'
import { FindingsTable, valueClass } from './CompareView'
import { SourceRecords } from './FindingDrawer'
import { RunBar } from './RunBar'

describe('findings table cells', () => {
  it('shows which side has a missing or unexpected record instead of absent on both', () => {
    const missing: FindingRow = { id: 'm', category: 'missing', customer_id: 'C-003' }
    const unexpected: FindingRow = { id: 'u', category: 'unexpected', customer_id: 'C-004' }
    expect([findingCell(missing, 'expected'), findingCell(missing, 'actual')]).toEqual(['Present', 'Absent'])
    expect([findingCell(unexpected, 'expected'), findingCell(unexpected, 'actual')]).toEqual(['Absent', 'Present'])
    expect(valueClass(missing, 'expected')).not.toContain('bg-danger')
    expect(valueClass(missing, 'actual')).toContain('bg-danger')
    expect(valueClass(unexpected, 'expected')).toContain('bg-danger')
    expect(valueClass(unexpected, 'actual')).not.toContain('bg-danger')
  })

  it('strips the engine type tag from compared values', () => {
    const row: FindingRow = { id: 'd', category: 'value_discrepancy', fieldResult: 'different', field: 'balance',
      expected: 'DOUBLE:250.0', actual: 'DECIMAL(5,2):275.00', expectedType: 'DOUBLE', actualType: 'DECIMAL(5,2)' }
    expect(findingCell(row, 'expected')).toBe('250.0')
    expect(findingCell(row, 'actual')).toBe('275.00')
    expect(untagged('VARCHAR:a:b', 'VARCHAR')).toBe('a:b')
    expect(untagged('DOUBLE:1', 'BIGINT')).toBe('DOUBLE:1')
    expect(untagged(null, 'DOUBLE')).toBeNull()
  })

  it('reports duplicate-key row counts per side', () => {
    const dup: FindingRow = { id: 'k', category: 'duplicate_key', expectedRowIds: ['e:1', 'e:2'], actualRowIds: [] }
    expect([findingCell(dup, 'expected'), findingCell(dup, 'actual')]).toEqual(['2 rows', 'None'])
  })
})

describe('source records', () => {
  const legacy = { customer_id: 'C-002', first_name: 'Grace', balance_cents: 25000 }
  const replacement = { external_id: 'C-002', full_name: 'Grace Hopper', balance: '275.00' }
  const pairs = comparePairs({ op: 'compare', params: { keys: [{ expected: 'customer_id', actual: 'external_id' }], fields: [{ expected: 'balance', actual: 'balance' }, { bad: true }] } })

  it('reads key and field pairs from the compare step, keys first', () => {
    expect(pairs).toEqual([{ expected: 'customer_id', actual: 'external_id' }, { expected: 'balance', actual: 'balance' }])
    expect(comparePairs(undefined)).toEqual([])
  })

  it('lines up mapped columns and leaves one-sided columns unjudged', () => {
    const lines = pairSourceColumns(legacy, replacement, pairs)
    expect(lines[0]).toEqual({ label: 'customer_id \u2194 external_id', expectedColumn: 'customer_id', actualColumn: 'external_id', compared: true })
    expect(lines.find((line) => line.label === 'balance')).toEqual({ label: 'balance', expectedColumn: undefined, actualColumn: 'balance', compared: false })
    expect(lines.map((line) => line.label)).toEqual(['customer_id \u2194 external_id', 'balance', 'first_name', 'balance_cents', 'full_name'])
    expect(lines.filter((line) => line.compared)).toHaveLength(1)
  })

  it('does not paint unmapped one-sided columns as differences', () => {
    const finding: FindingRow = { id: 'f', category: 'value_discrepancy', fieldResult: 'different', field: 'balance', expectedRowIds: ['e:1'], actualRowIds: ['a:1'] }
    const html = renderToStaticMarkup(<SourceRecords finding={finding} pairs={pairs} source={{ rows: { 'e:1': legacy, 'a:1': replacement }, totals: { expected: 1, actual: 1 } }} />)
    expect(html).toContain('customer_id \u2194 external_id')
    expect(html).not.toContain('bg-danger')
    expect(html).not.toContain('Absent')
  })

  it('names the side with no record for a missing finding', () => {
    const finding: FindingRow = { id: 'm', category: 'missing', expectedRowIds: ['e:1'] }
    const html = renderToStaticMarkup(<SourceRecords finding={finding} pairs={pairs} source={{ rows: { 'e:1': legacy }, totals: { expected: 1, actual: 0 } }} />)
    expect(html).toMatch(/Replacement<span[^>]*>\(no record\)/)
  })
})

describe('blocked compare runs', () => {
  const summary = { stepId: 'cmp', expectedRows: 3, actualRows: 3, expectedUniqueKeys: 3, actualUniqueKeys: 3, expectedDuplicateKeys: 0, actualDuplicateKeys: 0,
    expectedNullKeys: 0, actualNullKeys: 0, matched: 1, discrepant: 2, missing: 1, unexpected: 1, tolerated: 1, fieldsCompared: 2, gateFailed: true }
  const run = {
    id: 'run-1', workflowId: 'wf', status: 'failed', phase: 'done', startedAt: '2026-01-01T00:00:00Z',
    metrics: { rowsIn: 3, rowsOut: 0, duration: 1 }, compareSummaries: { cmp: summary },
    checkFailure: { stepId: 'cmp', stepName: 'Compare', check: 'compare', summary: 'compare findings matched fail_on', snapshotId: 's' },
    error: 'compare findings gate failed: run run-1: cmp/value_discrepancy=1',
  } as unknown as Run

  it('recognises a gate that held back output, and nothing else', () => {
    expect(blockingCompareStep(run)).toBe('cmp')
    expect(blockingCompareStep({ ...run, checkFailure: undefined })).toBeNull()
    expect(blockingCompareStep({ ...run, status: 'succeeded' })).toBeNull()
    expect(blockingFindingCount(summary)).toBe(3)
  })

  it('shows one outcome in the run bar, without Failed or the raw gate error', () => {
    const html = renderToStaticMarkup(<RunBar run={run} compareStepIds={['cmp']} onOpenDetails={() => undefined} onOpenFindings={() => undefined} />)
    expect(html).toContain('Verified with blockers')
    expect(html).toContain('3 findings held back the output')
    expect(html).toContain('Open findings')
    expect(html).not.toContain('Failed')
    expect(html).not.toContain('gate failed')
  })
})

describe('finding measures', () => {
  it('drops DECIMAL padding and shows a dash for none', () => {
    expect(findingMeasure('25.000000000000000000')).toBe('25')
    expect(findingMeasure('0.000000000000000000')).toBe('0')
    expect(findingMeasure('100.500')).toBe('100.5')
    expect(findingMeasure(null)).toBe('\u2014')
    expect(findingMeasure(3)).toBe('3')
  })
})

describe('findings table layout', () => {
  const long = 'A'.repeat(200)
  const keyColumns = ['company_code_identifier', 'invoice_document_number', 'fiscal_posting_period']
  const row = {
    category: 'value_discrepancy', field: 'amount', fieldResult: 'different', expected: long, actual: '',
    delta: null, tolerance: '0.010', company_code_identifier: 'AU01', invoice_document_number: 9001, fiscal_posting_period: null,
  } as unknown as FindingRow
  const html = renderToStaticMarkup(<FindingsTable rows={[row]} keyColumns={keyColumns} selected={null} onSelect={() => undefined} />)

  it('puts both values beside the finding under four column headers', () => {
    expect([...html.matchAll(/<th scope="col"[^>]*>([^<]*)<\/th>/g)].map((match) => match[1]))
      .toEqual(['Finding', 'Legacy', 'Replacement', 'Delta / tolerance'])
    expect(html).toContain('<caption class="sr-only">Compare findings</caption>')
    expect(html).not.toContain('min-w-[900px]')
    expect(html).not.toContain('truncate')
  })

  it('names each row by its field and keys, with one tab stop', () => {
    const header = html.slice(html.indexOf('<th scope="row"'), html.indexOf('<td'))
    for (const name of keyColumns) expect(header).toContain(`${name}: </span>`)
    expect(header).toContain('>AU01</span>')
    expect(header).toContain('>9001</span>')
    expect(header).toContain('>Absent</span>')
    expect(header).toContain('aria-label="Open finding: amount, key ')
    expect(html.match(/<button/g)).toHaveLength(1)
    expect(html).not.toContain('tabindex')
  })

  it('uses its own red and amber shades, which read on the selected row in both themes', () => {
    expect(valueClass(row, 'expected')).toContain('text-[rgb(248_113_113)] [[data-theme=light]_&]:text-[rgb(153_27_27)]')
    expect(valueClass({ ...row, fieldResult: 'tolerated' } as FindingRow, 'actual')).toContain('text-warning [[data-theme=light]_&]:text-[rgb(146_64_14)]')
    expect(html).not.toContain('text-danger')
  })

  it('clamps long values with the full text on hover, and keeps empty strings and missing measures', () => {
    expect(html).toContain(`title="${long}"><div class="line-clamp-4">${long}</div>`)
    expect(html).toContain('<div class="line-clamp-4"></div>')
    expect(html).toContain('Delta </span><span class="font-mono tabular-nums">\u2014</span>')
    expect(html).toContain('Tolerance </span><span class="font-mono tabular-nums">0.01</span>')
  })
})

describe('matched keys and field verdicts', () => {
  const legacy = { id: 1, amount: 10, note: 'a' }
  const replacement = { id: 1, amount: 12, note: 'b' }
  const pairs = [{ expected: 'id', actual: 'id' }, { expected: 'amount', actual: 'amount' }, { expected: 'note', actual: 'note' }]
  const drawer = (finding: FindingRow) => renderToStaticMarkup(<SourceRecords finding={finding} pairs={pairs}
    source={{ rows: { 'e:1': legacy, 'a:1': replacement }, totals: { expected: 1, actual: 1 } }} />)
  const ids = { expectedRowIds: ['e:1'], actualRowIds: ['a:1'] }

  it('never shows a matched key as absent and marks no field', () => {
    const match: FindingRow = { id: 'm', category: 'match', ...ids }
    expect([categoryLabel(match.category), findingCell(match, 'expected'), findingCell(match, 'actual')]).toEqual(['Key matched', 'Present', 'Present'])
    expect(valueClass(match, 'expected')).not.toMatch(/bg-(danger|warning)/)
    expect(drawer(match)).not.toMatch(/bg-(danger|warning)|Absent/)
  })

  it.each([['different', 'Different', 'bg-danger'], ['tolerated', 'Tolerated', 'bg-warning']] as const)('marks only the %s pair, with a text label', (fieldResult, label, tone) => {
    const html = drawer({ id: 'f', category: 'value_discrepancy', fieldResult, field: 'amount', ...ids })
    expect(html).toContain(`>${label}</span>`)
    // The label and the two values of the one pair.
    expect(html.split(`${tone}/10`)).toHaveLength(4)
  })
})

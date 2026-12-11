import { describe, expect, it } from 'vitest'
import { renderToStaticMarkup } from 'react-dom/server'
import { RunSummary } from '../RunSummary'
import type { Run } from '../../types'

const base: Run = {
  id: 'r2', workflowId: 'w', status: 'succeeded', phase: 'publish', inputFiles: { main: 'd' },
  metrics: { rowsIn: 10, rowsOut: 10, rowsChanged: 0, duration: 0, cacheHits: 0 }, startedAt: '2026-01-01T00:00:00Z',
  binding: {
    datasetId: 'd', contractId: 'main', confidence: 1, status: 'ready',
    columnMappings: [
      { expectedName: 'name', actualName: 'customer_name', confidence: 0.9, reason: 'alias_match', missing: false, typeMismatch: false },
      { expectedName: 'note', actualName: '', confidence: 0, reason: '', missing: true, typeMismatch: false },
    ],
  },
}

describe('RunSummary', () => {
  it('reports matched columns and a first run', () => {
    const html = renderToStaticMarkup(<RunSummary run={base} />)
    expect(html).toContain('Matched 1/2 columns')
    expect(html).toContain('First run')
  })
  it('reports drift since the previous run', () => {
    const html = renderToStaticMarkup(<RunSummary run={{ ...base, previousRunId: 'r1', drift: [
      { column: 'status', kind: 'new_enum_values', before: null, after: ['x'], message: '1 new value(s): x' },
    ] }} />)
    expect(html).toContain('1 change since the previous run')
  })
  it('reports no changes', () => {
    expect(renderToStaticMarkup(<RunSummary run={{ ...base, previousRunId: 'r1', drift: [] }} />)).toContain('No input drift detected since the previous run')
  })
  it('labels drift from the named reference input', () => {
    const html = renderToStaticMarkup(<RunSummary run={{ ...base, previousRunId: 'r1', drift: [
      { inputId: 'prices', column: '', kind: 'row_count_change', before: 1, after: 4, message: 'row count changed' },
    ] }} />)
    expect(html).toContain('prices')
  })
  it('does not claim no drift when a named input has no baseline', () => {
    const html = renderToStaticMarkup(<RunSummary run={{ ...base, previousRunId: 'r1', referenceInputs: {
      prices: { binding: { ...base.binding!, contractId: 'prices' }, compared: false },
    } }} />)
    expect(html).toContain('No baseline for: prices')
    expect(html).not.toContain('No input drift detected')
  })
  it('renders nothing for unfinished runs', () => {
    expect(renderToStaticMarkup(<RunSummary run={{ ...base, status: 'running' }} />)).toBe('')
  })
})

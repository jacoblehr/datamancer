import { beforeEach, describe, expect, it, vi } from 'vitest'
import { api } from '../index'
import { workflowApi } from '../workflow'

vi.mock('../index', () => ({ api: vi.fn() }))

describe('compare findings API', () => {
  beforeEach(() => vi.mocked(api).mockReset().mockResolvedValue({ summary: {}, page: { rows: [], total: 0, offset: 0, limit: 100 } }))

  it('serializes complete finding filters with the fixed page size', async () => {
    await workflowApi.findings('run/1', 'step 1', {
      category: 'value discrepancy', field: 'amount', key: { id: 'A&B', region: 'US' }, offset: 200,
    })
    expect(api).toHaveBeenCalledWith(
      'GET',
      `/runs/run%2F1/compare/step%201/findings?category=value%20discrepancy&field=amount&key=${encodeURIComponent('{"id":"A&B","region":"US"}')}&offset=200&limit=100`,
    )
  })

  it('normalizes the backend findings wire shape without losing row data', async () => {
    vi.mocked(api).mockResolvedValueOnce({
      summary: {},
      page: {
        rows: [{
          customer_id: 'C-001', category: 'value_discrepancy', field_result: 'different', field: 'balance',
          expected: 'number:125', actual: 'number:150', delta: -25, tolerance: 0,
          row_count: 1, expected_row_ids: ['expected:1'], actual_row_ids: ['actual:1'],
          expected_raw_key: '[\"C-001\"]', actual_raw_key: '[\"C-001\"]', expected_type: 'VARCHAR', actual_type: 'VARCHAR',
        }], total: 1, offset: 0, limit: 100,
      },
    })

    const response = await workflowApi.findings('run-1', 'compare', {})
    const row = response.page.rows[0]
    expect(row).toMatchObject({
      customer_id: 'C-001', fieldResult: 'different', rowCount: 1,
      expectedRowIds: ['expected:1'], actualRowIds: ['actual:1'],
      expectedRawKey: '[\"C-001\"]', actualRawKey: '[\"C-001\"]',
      expectedType: 'VARCHAR', actualType: 'VARCHAR',
    })
    expect(row.field_result).toBe('different')
    expect(row.expected).toBe('number:125')
  })

  it('keeps existing camelCase metadata unchanged when normalizing again', async () => {
    vi.mocked(api).mockResolvedValueOnce({
      summary: {},
      page: { rows: [{ id: '1', customer_id: 'C-001', fieldResult: 'tolerated', rowCount: 2, expectedRowIds: ['expected:1'], actualRowIds: ['actual:1'] }], total: 1, offset: 0, limit: 100 },
    })
    const response = await workflowApi.findings('run-1', 'compare', {})
    expect(response.page.rows[0]).toMatchObject({ fieldResult: 'tolerated', rowCount: 2, expectedRowIds: ['expected:1'], actualRowIds: ['actual:1'] })
  })

  it('serializes bounded side-qualified source IDs without exposing a dataset ID', async () => {
    await workflowApi.sourceRows('run-1', 'compare', ['expected:1', 'actual:2'])
    expect(api).toHaveBeenCalledWith('GET', '/runs/run-1/compare/compare/source-rows?ids=expected%3A1%2Cactual%3A2')
  })
})

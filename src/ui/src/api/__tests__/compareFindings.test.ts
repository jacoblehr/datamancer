import { beforeEach, describe, expect, it, vi } from 'vitest'
import { api } from '../index'
import { workflowApi } from '../workflow'

vi.mock('../index', () => ({ api: vi.fn() }))

describe('compare findings API', () => {
  beforeEach(() => vi.mocked(api).mockReset())

  it('serializes complete finding filters with the fixed page size', async () => {
    await workflowApi.findings('run/1', 'step 1', {
      category: 'value discrepancy', field: 'amount', key: { id: 'A&B', region: 'US' }, offset: 200,
    })
    expect(api).toHaveBeenCalledWith(
      'GET',
      `/runs/run%2F1/compare/step%201/findings?category=value%20discrepancy&field=amount&key=${encodeURIComponent('{"id":"A&B","region":"US"}')}&offset=200&limit=100`,
    )
  })

  it('serializes bounded side-qualified source IDs without exposing a dataset ID', async () => {
    await workflowApi.sourceRows('run-1', 'compare', ['expected:1', 'actual:2'])
    expect(api).toHaveBeenCalledWith('GET', '/runs/run-1/compare/compare/source-rows?ids=expected%3A1%2Cactual%3A2')
  })
})

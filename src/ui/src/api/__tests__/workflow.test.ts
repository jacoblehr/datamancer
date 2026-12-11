import { beforeEach, describe, expect, it, vi } from 'vitest'
import { api } from '../index'
import { workflowApi } from '../workflow'
import type { InputBinding } from '../../types'

vi.mock('../index', () => ({ api: vi.fn() }))

const approved: InputBinding = {
  datasetId: 'month-2', contractId: 'customers', status: 'ready', confidence: 1,
  columnMappings: [{ expectedName: 'name', actualName: 'Customer', confidence: 1, reason: 'manual', missing: false, typeMismatch: false }],
}

describe('schema-bound workflow API', () => {
  beforeEach(() => vi.mocked(api).mockReset())

  it('sends reviewed mappings back for authoritative validation', async () => {
    vi.mocked(api).mockResolvedValue(approved)
    await workflowApi.bind('workflow', 'month-2', approved.columnMappings)
    expect(api).toHaveBeenCalledWith('POST', '/bind', {
      workflowId: 'workflow', datasetId: 'month-2', columnMappings: approved.columnMappings,
    })
  })

  it('sends the approved dataset-bound mapping with the run', async () => {
    await workflowApi.run('workflow', { customers: 'month-2' }, approved)
    expect(api).toHaveBeenCalledWith('POST', '/workflows/workflow/run', {
      inputFiles: { customers: 'month-2' }, binding: approved,
    })
  })

  it('preserves an explicit empty mapping list for server validation', async () => {
    await workflowApi.bind('workflow', 'month-2', [])
    expect(api).toHaveBeenCalledWith('POST', '/bind', {
      workflowId: 'workflow', datasetId: 'month-2', columnMappings: [],
    })
  })
})

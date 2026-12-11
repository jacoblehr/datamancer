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

  it('sends reference reviews by contract ID for binding and execution', async () => {
    const reference = { ...approved, datasetId: 'lookup-file', contractId: 'prices' }
    await workflowApi.bind('workflow', reference.datasetId, reference.columnMappings, reference.contractId)
    expect(api).toHaveBeenCalledWith('POST', '/bind', {
      workflowId: 'workflow', datasetId: 'lookup-file', columnMappings: reference.columnMappings, inputId: 'prices',
    })
    await workflowApi.run('workflow', { customers: 'month-2', prices: 'lookup-file' }, approved, { prices: reference })
    expect(api).toHaveBeenCalledWith('POST', '/workflows/workflow/run', {
      inputFiles: { customers: 'month-2', prices: 'lookup-file' }, binding: approved, referenceBindings: { prices: reference },
    })
  })

  it('imports a YAML recipe into the current project and exports it by file path', async () => {
    await workflowApi.importWorkflow('/orders.recipe.yaml', 'orders-project')
    expect(api).toHaveBeenCalledWith('POST', '/workflows/import', {
      filePath: '/orders.recipe.yaml', projectId: 'orders-project',
    })
    await workflowApi.exportWorkflow('orders', '/export.recipe.yml')
    expect(api).toHaveBeenCalledWith('POST', '/workflows/orders/export', { outputPath: '/export.recipe.yml' })
  })

  it('preserves an explicit empty mapping list for server validation', async () => {
    await workflowApi.bind('workflow', 'month-2', [])
    expect(api).toHaveBeenCalledWith('POST', '/bind', {
      workflowId: 'workflow', datasetId: 'month-2', columnMappings: [],
    })
  })
})

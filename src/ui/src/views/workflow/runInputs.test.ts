import { afterEach, describe, expect, it, vi } from 'vitest'
import { workflowApi } from '../../api/workflow'
import type { InputBinding, WorkflowStep } from '../../types'
import { checkRunInputs, confirmRunInput, previewedReference, referenceInputIds, remapBinding } from './runInputs'

const primary: InputBinding = { datasetId: 'primary', contractId: 'orders', status: 'ready', confidence: 1, columnMappings: [] }
const prices: InputBinding = { ...primary, datasetId: 'lookup', contractId: 'prices', status: 'needs_review' }

function step(id: string, op: string, params: unknown, enabled = true): WorkflowStep {
  return { id, enabled, type: 'transform', name: id, position: 0, config: { op, params } }
}

describe('workflow input selection', () => {
  afterEach(() => vi.restoreAllMocks())

  it('asks for each distinct enabled named input, not fixed datasets', () => {
    expect(referenceInputIds([
      step('join', 'join', { input: 'prices', dataset: 'preview' }),
      step('union', 'union', { input: 'prices' }),
      step('disabled', 'join', { input: 'disabled' }, false),
      step('fixed', 'join', { dataset: 'fixed' }),
      step('trim', 'trim', { input: 'unrelated' }),
      step('fix', 'replace_from_input', { input: 'corrections' }),
      step('disabled-fix', 'replace_from_input', { input: 'unused' }, false),
    ])).toEqual(['corrections', 'prices'])
  })

  it('preflights the named selected snapshot separately from the primary', async () => {
    const bind = vi.spyOn(workflowApi, 'bind').mockResolvedValueOnce(primary).mockResolvedValueOnce(prices)
    expect(await checkRunInputs('workflow', 'primary', [['prices', 'lookup']])).toEqual([primary, prices])
    expect(bind).toHaveBeenNthCalledWith(1, 'workflow', 'primary', undefined, undefined, { prices: { datasetId: 'lookup' } })
    expect(bind).toHaveBeenNthCalledWith(2, 'workflow', 'lookup', undefined, 'prices')
  })

  it('checks the primary again against a reviewed reference, keeping reviewed primary mappings', async () => {
    const mapping = { expectedName: 'sku', actualName: 'code', confidence: 1, missing: false, typeMismatch: false, reason: 'manual' }
    const reviewedPrimary = { ...primary, columnMappings: [mapping] }
    const reviewedPrices: InputBinding = { ...prices, status: 'ready' }
    const rechecked: InputBinding = { ...reviewedPrimary, status: 'blocked' }
    const bind = vi.spyOn(workflowApi, 'bind').mockResolvedValueOnce(reviewedPrices).mockResolvedValueOnce(rechecked)
    expect(await confirmRunInput('workflow', [reviewedPrimary, prices], 1)).toEqual([rechecked, reviewedPrices])
    expect(bind).toHaveBeenNthCalledWith(2, 'workflow', 'primary', [mapping], 'orders', { prices: { datasetId: 'lookup', columnMappings: [] } })
  })

  it('does not capture any contracts before all required inputs are selected', async () => {
    const bind = vi.spyOn(workflowApi, 'bind')
    await expect(checkRunInputs('workflow', 'primary', [['prices', '']])).rejects.toThrow('Select a dataset')
    expect(bind).not.toHaveBeenCalled()
  })
})

describe('remapBinding', () => {
  const mapping = (expectedName: string, actualName: string) => ({ expectedName, actualName, confidence: 1, missing: false, typeMismatch: true, reason: 'alias' })
  const reviewed: InputBinding = {
    ...primary, status: 'ready',
    columnMappings: [mapping('sku', 'code'), mapping('qty', 'quantity')],
    problems: [{ kind: 'missing', message: 'x' }] as unknown as InputBinding['problems'],
  }

  it('changes only the chosen mapping and returns the input to review', () => {
    const next = remapBinding(reviewed, 'sku', 'item')
    expect(next.columnMappings[0]).toMatchObject({ expectedName: 'sku', actualName: 'item', missing: false, typeMismatch: false, reason: 'manual' })
    expect(next.columnMappings[1]).toEqual(reviewed.columnMappings[1])
    expect(next.status).toBe('needs_review')
    expect(next.problems).toEqual([])
    expect(reviewed.status).toBe('ready')
  })

  it('marks a column missing when the choice is cleared', () => {
    expect(remapBinding(reviewed, 'qty', '').columnMappings[1]).toMatchObject({ actualName: '', missing: true })
  })
})

describe('previewedReference', () => {
  it('pairs a named join or union with its preview dataset', () => {
    expect(previewedReference({ op: 'join', params: { input: 'prices', dataset: 'd1' } })).toEqual({ input: 'prices', datasetId: 'd1' })
    expect(previewedReference({ op: 'union', params: { input: 'more', dataset: 'd2' } })).toEqual({ input: 'more', datasetId: 'd2' })
  })

  it('has nothing to pick without a name or dataset, or for another operation', () => {
    expect(previewedReference({ op: 'join', params: { input: 'prices' } })).toBeNull()
    expect(previewedReference({ op: 'join', params: { dataset: 'd1' } })).toBeNull()
    expect(previewedReference({ op: 'compare', params: { input: 'a', dataset: 'd' } })).toBeNull()
  })
})

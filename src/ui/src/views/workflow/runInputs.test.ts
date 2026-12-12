import { afterEach, describe, expect, it, vi } from 'vitest'
import { workflowApi } from '../../api/workflow'
import type { InputBinding, WorkflowStep } from '../../types'
import { checkRunInputs, referenceInputIds } from './runInputs'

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
      step('fix', 'apply_corrections', { input: 'corrections' }),
      step('disabled-fix', 'apply_corrections', { input: 'unused' }, false),
    ])).toEqual(['corrections', 'prices'])
  })

  it('preflights the named selected snapshot separately from the primary', async () => {
    const bind = vi.spyOn(workflowApi, 'bind').mockResolvedValueOnce(primary).mockResolvedValueOnce(prices)
    expect(await checkRunInputs('workflow', 'primary', [['prices', 'lookup']])).toEqual([primary, prices])
    expect(bind).toHaveBeenNthCalledWith(1, 'workflow', 'primary')
    expect(bind).toHaveBeenNthCalledWith(2, 'workflow', 'lookup', undefined, 'prices')
  })

  it('does not capture any contracts before all required inputs are selected', async () => {
    const bind = vi.spyOn(workflowApi, 'bind')
    await expect(checkRunInputs('workflow', 'primary', [['prices', '']])).rejects.toThrow('Select a dataset')
    expect(bind).not.toHaveBeenCalled()
  })
})

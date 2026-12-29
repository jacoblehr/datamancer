import { describe, expect, it } from 'vitest'
import type { Run } from '../types'
import { missingColumns } from './missingColumns'

describe('missingColumns', () => {
  it('separates columns left out from those filled empty, naming the reference input', () => {
    const column = (expectedName: string, flags: object) => ({ expectedName, actualName: '', confidence: 0, missing: true, ...flags })
    const run = {
      binding: { columnMappings: [column('memo', { filledEmpty: true }), column('id', {})] },
      referenceInputs: { prices: { binding: { columnMappings: [column('notes', { unused: true }), column('tag', { filledEmpty: true })] } } },
    } as unknown as Run
    expect(missingColumns(run)).toEqual({ leftOut: ['prices.notes'], filledEmpty: ['memo', 'prices.tag'] })
  })
})

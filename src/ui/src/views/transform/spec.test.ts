import { describe, expect, it } from 'vitest'
import { makeSpec, pairsFromParams, savedColumns } from './spec'

const draft = { params: {}, columns: [], outputColumn: '', enumPairs: [], aggregations: [] }

describe('transform form spec', () => {
  it('round-trips the selected column order for a keep/drop step', () => {
    const columns = ['email', 'name']
    const spec = makeSpec({ ...draft, op: 'select_columns', columns, params: { mode: 'drop' } })
    expect(spec).toEqual({ column: '', op: 'select_columns', params: { mode: 'drop', columns } })
    expect(savedColumns({ ...spec })).toEqual(columns)
  })

  it('builds a pivot with trimmed names and an explicit blank category', () => {
    const spec = makeSpec({ ...draft, op: 'aggregate', columns: ['region'], params: { pivotBy: 'status' },
      aggregations: [{ fn: 'count', column: '', as: ' blank_status ' }] })
    expect(spec.params).toEqual({ groupBy: ['region'], pivotBy: 'status', aggregations: [{ fn: 'count', as: 'blank_status', equals: '' }] })
  })

  it('preserves an intentionally empty replacement and drops unfinished pairs', () => {
    const enumPairs = [...pairsFromParams({ mapping: { North: '' } }), { from: '', to: 'ignored' }]
    const spec = makeSpec({ ...draft, op: 'map_enum', columns: ['region'], enumPairs })
    expect(spec.params).toEqual({ mapping: { North: '' } })
  })
})

import { describe, expect, it } from 'vitest'
import { canPreviewForm, needsJoinChoice, makeSpec, pairsFromParams, paramsFor, savedColumns, stepConfigFromSpec } from './spec'
import type { TransformOp, TransformSpec } from '../../types'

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

  it('saves replace and fill as standalone operations with their own parameters', () => {
    const columns = ['label']
    const exact = { from: 'ha', to: 'HA', mode: 'exact' }
    const fill = { value: 'Unknown' }
    const replaceSpec = makeSpec({ ...draft, op: 'replace', columns, params: exact })
    const fillSpec = makeSpec({ ...draft, op: 'fill_null', columns, params: fill })
    expect(stepConfigFromSpec(replaceSpec, columns)).toEqual({ op: 'replace', column: 'label', columns, params: exact })
    expect(stepConfigFromSpec(fillSpec, columns)).toEqual({ op: 'fill_null', column: 'label', columns, params: fill })
  })

  it('preserves an intentionally empty replacement and drops unfinished pairs', () => {
    const enumPairs = [...pairsFromParams({ mapping: { North: '' } }), { from: '', to: 'ignored' }]
    const spec = makeSpec({ ...draft, op: 'map_enum', columns: ['region'], enumPairs })
    expect(spec.params).toEqual({ mapping: { North: '' } })
  })
})

describe('canPreviewForm', () => {
  const form = (over: Partial<Parameters<typeof canPreviewForm>[0]>) => ({
    op: 'trim' as TransformOp, columns: [] as string[], params: {} as Record<string, string>, enumPairs: [], outputColumn: '', aggregations: [], ...over,
  })
  it('needs a column for column ops and nothing for plain row ops', () => {
    expect(canPreviewForm(form({ op: 'trim' }))).toBe(false)
    expect(canPreviewForm(form({ op: 'trim', columns: ['a'] }))).toBe(true)
    for (const op of ['filter_rows', 'dedup_rows', 'sort_rows', 'slice_rows'] as TransformOp[]) expect(canPreviewForm(form({ op }))).toBe(true)
  })
  it('checks each op for what it cannot run without', () => {
    expect(canPreviewForm(form({ op: 'sql', params: { query: '  ' } }))).toBe(false)
    expect(canPreviewForm(form({ op: 'sql', params: { query: 'select 1' } }))).toBe(true)
    expect(canPreviewForm(form({ op: 'join', params: { dataset: 'd' } }))).toBe(false)
    expect(canPreviewForm(form({ op: 'join', params: { dataset: 'd', on: 'k' } }))).toBe(true)
    expect(canPreviewForm(form({ op: 'union' }))).toBe(false)
    expect(canPreviewForm(form({ op: 'union', params: { dataset: 'd' } }))).toBe(true)
    expect(canPreviewForm(form({ op: 'derived', params: { expression: 'x' } }))).toBe(false)
    expect(canPreviewForm(form({ op: 'derived', params: { expression: 'x' }, outputColumn: 'o' }))).toBe(true)
    expect(canPreviewForm(form({ op: 'select_columns' }))).toBe(false)
    expect(canPreviewForm(form({ op: 'select_columns', columns: ['a'] }))).toBe(true)
    expect(canPreviewForm(form({ op: 'rename_columns', enumPairs: [{ from: 'a', to: ' ' }] }))).toBe(false)
    expect(canPreviewForm(form({ op: 'rename_columns', enumPairs: [{ from: 'a', to: 'b' }] }))).toBe(true)
    expect(canPreviewForm(form({ op: 'cast', columns: ['a'] }))).toBe(false)
    expect(canPreviewForm(form({ op: 'cast', columns: ['a'], params: { type: 'integer' } }))).toBe(true)
  })
  it('validates aggregations, including a name for every pivoted output', () => {
    const agg = (over: object) => [{ fn: 'sum', column: '', as: '', ...over }]
    expect(canPreviewForm(form({ op: 'aggregate' }))).toBe(false)
    expect(canPreviewForm(form({ op: 'aggregate', aggregations: agg({}) }))).toBe(false)
    expect(canPreviewForm(form({ op: 'aggregate', aggregations: agg({ fn: 'count' }) }))).toBe(true)
    expect(canPreviewForm(form({ op: 'aggregate', aggregations: agg({ column: 'x' }) }))).toBe(true)
    expect(canPreviewForm(form({ op: 'aggregate', params: { pivotBy: 'p' }, aggregations: agg({ column: 'x' }) }))).toBe(false)
    expect(canPreviewForm(form({ op: 'aggregate', params: { pivotBy: 'p' }, aggregations: agg({ column: 'x', as: 'n' }) }))).toBe(true)
  })
  it('validates each assert kind', () => {
    expect(canPreviewForm(form({ op: 'assert' }))).toBe(false)
    expect(canPreviewForm(form({ op: 'assert', params: { check: 'unique' } }))).toBe(false)
    expect(canPreviewForm(form({ op: 'assert', params: { check: 'unique', columns: 'a' } }))).toBe(true)
    expect(canPreviewForm(form({ op: 'assert', params: { check: 'not_null', column: 'a' } }))).toBe(true)
    expect(canPreviewForm(form({ op: 'assert', params: { check: 'row_count' } }))).toBe(false)
    expect(canPreviewForm(form({ op: 'assert', params: { check: 'row_count', max: '5' } }))).toBe(true)
  })
})

describe('stepConfigFromSpec', () => {
  const spec = (over: Partial<TransformSpec> & { op: TransformOp }): TransformSpec => ({ column: '', ...over })
  it('keeps picked columns for column ops and drops them for whole-table ops', () => {
    expect(stepConfigFromSpec(spec({ op: 'trim' }), ['a'])).toEqual({ columns: ['a'], column: 'a', op: 'trim' })
    expect(stepConfigFromSpec(spec({ op: 'trim', outputColumn: 'o' }), ['a'])).toEqual({ columns: ['a'], column: 'a', op: 'trim', outputColumn: 'o' })
    expect(stepConfigFromSpec(spec({ op: 'trim', outputColumn: 'o' }), ['a', 'b'])).not.toHaveProperty('outputColumn')
    expect(stepConfigFromSpec(spec({ op: 'sort_rows', params: { column: 'a' } }), ['a'])).toEqual({ columns: [], column: '', op: 'sort_rows', params: { column: 'a' } })
    expect(stepConfigFromSpec(spec({ op: 'dedup_rows', params: {} }), ['k'])).toEqual({ columns: ['k'], column: '', op: 'dedup_rows', params: {} })
    expect(stepConfigFromSpec(spec({ op: 'derived', outputColumn: 'd', params: { expression: 'x' } }), ['a'])).toEqual({ columns: [], column: '', op: 'derived', params: { expression: 'x' }, outputColumn: 'd' })
  })
})

describe('paramsFor', () => {
  it('drops params the next operation does not read, including a same-named param with another meaning', () => {
    expect(paramsFor('fill_null', { from: 'a', to: 'b', value: '?' })).toEqual({ value: '?' })
    expect(paramsFor('replace', { mode: 'drop', from: 'a' })).toEqual({ mode: 'drop', from: 'a' })
    expect(paramsFor('trim', { mode: 'exact', from: 'a' })).toEqual({})
    expect(paramsFor('join', { input: 'prices', dataset: 'ds-1', query: 'x' })).toEqual({ input: 'prices', dataset: 'ds-1' })
  })
})

describe('needsJoinChoice', () => {
  it('requires a choice for a new join only', () => {
    expect(needsJoinChoice('join', undefined, {})).toBe(true)
    expect(needsJoinChoice('join', undefined, { op: 'filter_rows' })).toBe(true)
    expect(needsJoinChoice('join', undefined, { op: 'join' }, true)).toBe(true)
    expect(needsJoinChoice('join', 'left', {})).toBe(false)
    expect(needsJoinChoice('join', undefined, { op: 'join' })).toBe(false)
    expect(needsJoinChoice('union', undefined, {})).toBe(false)
  })
})

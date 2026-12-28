import { emptiedColumns, emptiedCount } from './EmptiedBadge'
import { describe, expect, it } from 'vitest'
import { compareRuns } from './compareRuns'
import type { Run } from '../../types'

const run = (over: Partial<Run>) => ({ metrics: { rowsIn: 0, rowsOut: 0, duration: 0 }, ...over } as Run)

describe('compareRuns', () => {
  it('reports schema, value and step changes between months', () => {
    const jan = run({
      metrics: { rowsIn: 39, rowsOut: 30, duration: 0 },
      inputStats: { rows: 39, columns: [
        { name: 'region', type: 'string', nulls: 0, distinct: 4, values: ['East', 'North ', 'South', 'West'] },
        { name: 'email', type: 'string', nulls: 1, distinct: 10 },
      ] },
      stepMetrics: [{ stepId: 'check', name: 'Blank out invalid emails', op: 'validate_email', rowsIn: 39, rowsOut: 39, newNulls: { email: 11 } }],
    })
    const feb = run({
      metrics: { rowsIn: 43, rowsOut: 31, duration: 0 },
      inputStats: { rows: 43, columns: [
        { name: 'region', type: 'string', nulls: 0, distinct: 5, values: ['Central', 'East', 'North', 'South', 'West'] },
        { name: 'email', type: 'string', nulls: 9, distinct: 10 },
        { name: 'coupon_code', type: 'string', nulls: 30, distinct: 1 },
      ] },
      stepMetrics: [{ stepId: 'check', name: 'Blank out invalid emails', op: 'validate_email', rowsIn: 43, rowsOut: 43, newNulls: { email: 10 } }],
    })
    const c = compareRuns(jan, feb)
    expect(c.rowsOut).toEqual([30, 31])
    const [primary] = c.inputs
    expect(primary.rows).toEqual([39, 43])
    const byName = Object.fromEntries(primary.columns.map((col) => [col.name, col]))
    expect(byName.coupon_code.status).toBe('added')
    expect(byName.region.newValues).toEqual(['Central'])
    expect(byName.region.goneValues).toEqual([])
    expect(byName.email.changed).toBe(true) // null rate 3% → 21%
    expect(c.steps[0]).toMatchObject({ name: 'Blank out invalid emails', rowsOut: [39, 43], emptied: [11, 10] })
  })
})

describe('emptied values from reference_steps', () => {
  it('are counted and named as the reference’s', () => {
    const metrics = { newNulls: { email: 1 }, referenceNewNulls: { amount: 2 } }
    expect(emptiedColumns(metrics)).toEqual([['email', 1], ['reference amount', 2]])
    expect(emptiedCount(metrics)).toBe(3)
  })
})

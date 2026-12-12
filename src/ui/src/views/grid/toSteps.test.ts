import { describe, expect, it } from 'vitest'
import { gridToSteps } from './toSteps'
import { NULL_KEY } from './model'
import { valueKey } from './utils'

describe('gridToSteps', () => {
  it('turns value selections, conditions and sort into steps', () => {
    const steps = gridToSteps(
      {
        region: { selected: ['North', "O'Neil", NULL_KEY], condition: '' },
        amount: { selected: null, condition: '>= 100' },
        email: { selected: null, condition: 'example' },
      },
      'amount',
      'desc',
    )
    expect(steps).toHaveLength(2)
    expect(steps[0].name).toBe("Keep rows where region is North or O'Neil or blank; amount >= 100; email example")
    expect((steps[0].config.params as { query: string }).query).toBe([
      'SELECT * FROM input',
      `WHERE (coalesce(CAST("region" AS VARCHAR), '') IN ('North', 'O''Neil') OR (coalesce(CAST("region" AS VARCHAR), '') = ''))`,
      `  AND (CASE WHEN TRY_CAST(NULLIF(coalesce(CAST("amount" AS VARCHAR), ''), '') AS DOUBLE) IS NOT NULL`
        + ` THEN TRY_CAST(NULLIF(coalesce(CAST("amount" AS VARCHAR), ''), '') AS DOUBLE) >= 100`
        + ` ELSE coalesce(CAST("amount" AS VARCHAR), '') >= '100' END)`,
      `  AND (contains(lower(coalesce(CAST("email" AS VARCHAR), '')), 'example'))`,
    ].join('\n'))
    expect(steps[1]).toEqual({ name: 'Sort by amount (descending)', config: { op: 'sort_rows', column: '', columns: [], params: { column: 'amount', direction: 'desc' } } })
  })

  it('returns nothing for an unfiltered, unsorted grid', () => {
    expect(gridToSteps({ a: { selected: null, condition: '  ' } }, null, 'asc')).toEqual([])
  })

  it('keeps a literal marker value distinct from blank', () => {
    const [step] = gridToSteps({ region: { selected: [valueKey(NULL_KEY)], condition: '' } }, null, 'asc')
    const query = (step.config.params as { query: string }).query
    expect(query).toContain(`IN ('${NULL_KEY}')`)
    expect(query).not.toContain("= ''")
  })
})

import fc from 'fast-check'
import { describe, expect, it } from 'vitest'
import { filterOptions } from './filterOptions'
import { NULL_KEY } from './model'
import { gridToSteps } from './toSteps'
import { keyValue, valueKey, valueLabel } from './utils'

const seed = Number(process.env.DATAMANCER_TEST_SEED ?? 131)
const numRuns = Number(process.env.DATAMANCER_PROPERTY_RUNS ?? 200)
const path = process.env.DATAMANCER_PROPERTY_PATH

// Text that includes the marker, escape characters and quotes, so collisions
// and SQL quoting are exercised often.
const cell = fc.oneof(
  fc.string({ maxLength: 8 }),
  fc.constantFrom('', NULL_KEY, `\u0001${NULL_KEY}`, '\u0001', "it's", "'", 'a\u0001b'),
  fc.constant(null),
  fc.constant(undefined),
)
const isBlank = (v: unknown) => v == null || v === ''
const options = { seed, numRuns, path }

describe('grid filter key properties', () => {
  it('maps every distinct non-blank value to its own key and back', () => {
    fc.assert(fc.property(cell, cell, (a, b) => {
      expect(valueKey(a) === NULL_KEY).toBe(isBlank(a))
      if (!isBlank(a)) expect(keyValue(valueKey(a))).toBe(String(a))
      if (!isBlank(a) && !isBlank(b)) expect(valueKey(a) === valueKey(b)).toBe(String(a) === String(b))
    }), options)
  })

  it('offers one option per distinct value and exactly one blank option', () => {
    fc.assert(fc.property(fc.array(cell, { maxLength: 20 }), (values) => {
      const offered = filterOptions(values)
      const distinct = new Set(values.map((v) => (isBlank(v) ? 'blank' : `value:${String(v)}`)))
      expect(offered).toHaveLength(distinct.size)
      expect(new Set(offered.map((o) => o.key)).size).toBe(offered.length)
      expect(offered.filter((o) => o.key === NULL_KEY).length).toBe(values.some(isBlank) ? 1 : 0)
      for (const option of offered) {
        if (option.key !== NULL_KEY) expect(option.label).toBe(keyValue(option.key))
        expect(valueLabel(option.key)).toBe(option.label)
      }
    }), options)
  })

  it('saves a selection as a step that lists exactly the selected values', () => {
    fc.assert(fc.property(fc.uniqueArray(cell.filter((v) => !isBlank(v)), { maxLength: 6, selector: (v) => String(v) }), fc.boolean(), (values, withBlank) => {
      const selected = values.map(valueKey)
      if (withBlank) selected.push(NULL_KEY)
      const steps = gridToSteps({ col: { selected, condition: '' } }, null, 'asc')
      expect(steps).toHaveLength(1)
      const query = (steps[0].config.params as { query: string }).query
      const column = `coalesce(CAST("col" AS VARCHAR), '')`
      const clauses = []
      if (values.length) {
        const quoted = values.map((value) => `'${String(value).split("'").join("''")}'`)
        clauses.push(`${column} IN (${quoted.join(', ')})`)
      }
      if (withBlank) clauses.push(`(${column} = '')`)
      expect(query).toBe(`SELECT * FROM input\nWHERE ${clauses.length ? `(${clauses.join(' OR ')})` : 'false'}`)
    }), options)
  })
})

it('keeps the property runs configurable', () => {
  expect(Number.isSafeInteger(numRuns) && numRuns > 0).toBe(true)
})

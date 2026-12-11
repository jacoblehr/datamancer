import { describe, expect, it } from 'vitest'
import { suggestMapping } from './valueClusters'

describe('suggestMapping', () => {
  it('merges the sample region codes and spellings', () => {
    const regions = [
      ['South', 8], ['North', 5], ['W', 4], ['N', 3], ['north', 2], ['West', 2], ['E', 2],
      ['east', 2], ['S', 1], ['NORTH', 1], ['west', 1], ['south', 1], ['East', 1],
    ].map(([value, count]) => ({ value: value as string, count: count as number }))
    expect(suggestMapping(regions)).toEqual({
      W: 'West', west: 'West',
      N: 'North', north: 'North', NORTH: 'North',
      E: 'East', east: 'East',
      S: 'South', south: 'South',
    })
  })

  it('trims padded values and leaves distinct values alone', () => {
    expect(suggestMapping([{ value: 'Paid ', count: 3 }, { value: 'refunded', count: 2 }])).toEqual({ 'Paid ': 'Paid' })
  })

  it('does not guess an ambiguous abbreviation', () => {
    // "S" could be "South" or "Sales": no suggestion for it.
    const mapping = suggestMapping([{ value: 'South', count: 2 }, { value: 'Sales', count: 2 }, { value: 'S', count: 1 }])
    expect(mapping).toEqual({})
  })
})

import { describe, expect, it } from 'vitest'
import { excludeCondition, onlyFilter, valueSteps } from './CellMenu'
import { NULL_KEY } from './model'

describe('cell menu filters', () => {
  it('keeps or drops one value, with blanks handled', () => {
    expect(onlyFilter('north')).toEqual({ selected: ['north'], condition: '' })
    expect(onlyFilter(null)).toEqual({ selected: [NULL_KEY], condition: '' })
    expect(excludeCondition('north')).toBe('!=north')
    expect(excludeCondition('')).toBe('!=blank')
  })

  it('turns the choice into a step that keeps the same rows', () => {
    const [keep] = valueSteps('region', 'north', true)
    expect(keep.name).toBe('Keep rows where region is north')
    expect(keep.config).toMatchObject({ op: 'sql', params: { query: expect.stringContaining(`IN ('north')`) } })
    const [drop] = valueSteps('region', 'north', false)
    expect(drop.name).toBe('Remove rows where region is north')
    expect(drop.config).toMatchObject({ op: 'sql', params: { query: expect.stringContaining(`!= 'north'`) } })
  })
})

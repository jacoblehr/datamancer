import fc from 'fast-check'
import { describe, expect, it } from 'vitest'
import { lastPageOffset, PAGE_SIZE_OPTIONS, pageRange } from './model'

const seed = Number(process.env.DATAMANCER_TEST_SEED ?? 131)
const numRuns = Number(process.env.DATAMANCER_PROPERTY_RUNS ?? 200)
const path = process.env.DATAMANCER_PROPERTY_PATH
if (!Number.isSafeInteger(seed) || seed < 0 || seed > 0xffffffff || !Number.isSafeInteger(numRuns) || numRuns < 1) {
  throw new Error('DATAMANCER_TEST_SEED must be an unsigned 32-bit integer and DATAMANCER_PROPERTY_RUNS a positive integer')
}

describe('grid pagination properties', () => {
  it('agrees with slicing ordered rows into pages', () => {
    fc.assert(fc.property(
      fc.integer({ min: 0, max: 4500 }),
      fc.constantFrom(...PAGE_SIZE_OPTIONS),
      fc.nat(4500),
      fc.nat(1000),
      (total, size, pageChoice, visibleChoice) => {
        // Chunk row numbers as an oracle rather than repeating the offset
        // arithmetic from the production helper.
        const pages: number[][] = []
        for (let row = 1; row <= total; row++) {
          if (pages.length === 0 || pages.at(-1)!.length === size) pages.push([])
          pages.at(-1)!.push(row)
        }
        const last = pages.at(-1)?.[0]
        expect(lastPageOffset(total, size)).toBe(last === undefined ? 0 : last - 1)
        if (pages.length === 0) {
          expect(pageRange(0, size, total, 0)).toEqual({ showingFrom: 0, showingTo: 0, currentPage: 0, totalPages: 0 })
          return
        }
        const selected = pageChoice % pages.length
        const page = pages[selected]
        const offset = page[0] - 1
        // During loading the renderer may have zero rows or may still have
        // more rows than the new last page; the count must stay bounded.
        const visibleCount = visibleChoice % (size + 1)
        const visible = page.slice(0, visibleCount)
        expect(pageRange(offset, size, total, visibleCount)).toEqual({
          showingFrom: page[0],
          showingTo: visible.at(-1) ?? offset,
          currentPage: selected + 1,
          totalPages: pages.length,
        })
      },
    ), { seed, numRuns, path })
  })
})

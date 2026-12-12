import { describe, expect, it } from 'vitest'
import { lastPageOffset, pageRange } from './model'

describe('grid pagination', () => {
  it('reports an empty filtered result without a page number', () => {
    expect(pageRange(200, 100, 0, 0)).toEqual({ showingFrom: 0, showingTo: 0, currentPage: 0, totalPages: 0 })
    expect(lastPageOffset(0, 100)).toBe(0)
  })

  it('caps the last page at the total, including a partial page', () => {
    const offset = lastPageOffset(207, 100)
    expect(offset).toBe(200)
    expect(pageRange(offset, 100, 207, 7)).toEqual({ showingFrom: 201, showingTo: 207, currentPage: 3, totalPages: 3 })
  })

  it('counts only visible rows while the page is loading', () => {
    expect(pageRange(100, 100, 207, 25)).toEqual({ showingFrom: 101, showingTo: 125, currentPage: 2, totalPages: 3 })
  })
})

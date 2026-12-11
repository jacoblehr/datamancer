import { describe, expect, it } from 'vitest'
import { dropIndex } from '../StepStack'

describe('dropIndex', () => {
  it('accounts for removing the dragged step first', () => {
    // Steps A B C D; drag A (0) into the gap before D (3): A lands at index 2.
    expect(dropIndex(0, 3)).toBe(2)
    // Drag D (3) to the top gap (0).
    expect(dropIndex(3, 0)).toBe(0)
    // Drag B (1) to the end gap (4).
    expect(dropIndex(1, 4)).toBe(3)
  })
})

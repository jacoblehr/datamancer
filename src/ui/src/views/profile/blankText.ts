import type { ColumnProfile } from '../../types'

/** Says what a column's blank count is made of: `3 blank (2 empty or spaces, 1 null)`. */
export function blankText({ blankCount, nullCount }: Pick<ColumnProfile, 'blankCount' | 'nullCount'>): string {
  if (blankCount === 0) return '0 blank'
  return `${blankCount.toLocaleString()} blank (${(blankCount - nullCount).toLocaleString()} empty or spaces, ${nullCount.toLocaleString()} null)`
}

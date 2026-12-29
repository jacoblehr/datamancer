import type { AffectedRowsKind } from '../api/profiler'
import type { Issue } from '../types'

/**
 * The rows view an issue opens, or null when the issue has none. Whitespace
 * and blank-value issues are about one column; duplicate rows compare whole rows.
 * An issue with no affected rows has nothing to list.
 */
export function affectedRowsKindOf(issue: Issue): AffectedRowsKind | null {
  if (!(issue.affectedRows > 0)) return null
  if (issue.type === 'duplicate_rows') return 'duplicate_rows'
  if (!issue.column) return null
  if (issue.type === 'leading_trailing_whitespace' || issue.type === 'blank_values') return issue.type
  return null
}

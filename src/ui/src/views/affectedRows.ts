import type { AffectedRowsKind } from '../api/profiler'
import type { Issue } from '../types'
import { focusWhenShown } from '../components/focusStep'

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

/** Back to profile returns focus to the issue button that opened the rows. */
export function focusAffectedOpener(issueId: string) {
  const opener = Array.from(document.querySelectorAll<HTMLElement>('[data-affected-opener]'))
    .find((el) => el.getAttribute('data-affected-opener') === issueId)
  focusWhenShown(() => opener)
}

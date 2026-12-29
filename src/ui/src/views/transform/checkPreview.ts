import type { CheckPreview } from '../../types'

/** What the preview says about a rule. A failing rule can still be added: the words say so. */
export function checkPreviewText(check: CheckPreview): { passes: boolean; text: string } {
  if (check.passes) return { passes: true, text: 'All rows pass this rule now.' }
  if (check.check === 'row_count') {
    const reason = (check.summary ?? '').replace(/^check failed: /, '')
    return { passes: false, text: `⚠ This rule fails now: ${reason}. You can still add it.` }
  }
  const n = check.rows
  return { passes: false, text: `⚠ This rule fails on ${n} ${n === 1 ? 'row' : 'rows'} now. You can still add it.` }
}

import type { CompareSummary, InputBinding, Run } from '../types'

/**
 * The compare step whose gate held back this run's output, if any. Such a run
 * is recorded as failed, but the comparison completed and found blockers: that
 * is the verification's result, not a crash, so it is shown as one.
 */
export function blockingCompareStep(run: Run | null | undefined): string | null {
  const stepId = run?.status === 'failed' ? run.checkFailure?.stepId : undefined
  return stepId && run?.compareSummaries?.[stepId]?.gateFailed ? stepId : null
}

/** Findings that count against a migration: everything except tolerated differences. */
export function blockingFindingCount(summary: CompareSummary): number {
  return Math.max(0, summary.discrepant - summary.tolerated) + summary.missing + summary.unexpected
    + summary.expectedDuplicateKeys + summary.actualDuplicateKeys
}

export function hasCompareEvidence(run: Run | null | undefined, stepId: string): boolean {
  return Boolean(run && ['succeeded', 'failed', 'cancelled'].includes(run.status) && run.compareSummaries?.[stepId])
}

export function verificationVerdict(run: Run, stepId: string): 'Verified with blockers' | 'Passed declared checks' | 'Could not verify' {
  const summary = run.compareSummaries?.[stepId]
  if (run.status === 'failed' && summary?.gateFailed && run.checkFailure?.stepId === stepId) return 'Verified with blockers'
  if (run.status === 'succeeded' && summary && !summary.gateFailed) return 'Passed declared checks'
  return 'Could not verify'
}

function bindingSignature(run: Run): string {
  const columns = (binding?: InputBinding) => (binding?.columnMappings ?? []).map(({ expectedName, actualName, missing, typeMismatch }) =>
    JSON.stringify([expectedName, actualName, missing, typeMismatch])).sort()
  return JSON.stringify([columns(run.binding), ...Object.entries(run.referenceInputs ?? {}).sort(([a], [b]) => a.localeCompare(b))
    .map(([name, input]) => [name, columns(input.binding)])])
}

/** Changed recipe, engine, binding or schema invalidates a finding-to-finding comparison. */
export function sameVerificationPolicy(before: Run, after: Run): boolean {
  return Boolean(before.provenance?.recipeSha256 && before.provenance.recipeSha256 === after.provenance?.recipeSha256
    && before.provenance.engine && before.provenance.engine === after.provenance?.engine
    && bindingSignature(before) === bindingSignature(after)
    && !after.drift?.some((warning) => ['type_change', 'column_added', 'column_removed'].includes(warning.kind)))
}

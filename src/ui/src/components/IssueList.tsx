import clsx from 'clsx'
import type { Issue, TransformSpec } from '../types'

interface Props {
  issues: Issue[]
  onApplyFix?: (spec: TransformSpec) => void
}

const SEVERITY_ORDER = { error: 0, warning: 1, info: 2 }

/**
 * Issue list grouped by severity with optional "Apply Fix" CTA.
 */
export function IssueList({ issues, onApplyFix }: Props) {
  if (issues.length === 0) {
    return (
      <div className="flex flex-col items-center justify-center h-full py-12 text-gray-500 text-sm">
        <span className="text-2xl mb-2">✓</span>
        No issues found
      </div>
    )
  }

  const sorted = [...issues].sort(
    (a, b) => SEVERITY_ORDER[a.severity] - SEVERITY_ORDER[b.severity]
  )

  const groups = sorted.reduce<Record<string, Issue[]>>((acc, issue) => {
    ;(acc[issue.severity] ??= []).push(issue)
    return acc
  }, {})

  return (
    <div className="space-y-4 p-4">
      {(['error', 'warning', 'info'] as const).map((sev) => {
        const group = groups[sev]
        if (!group?.length) return null
        return (
          <section key={sev}>
            <h3 className="text-xs font-semibold uppercase tracking-wider mb-2 flex items-center gap-2">
              <SeverityIcon severity={sev} />
              <span className={severityTextClass(sev)}>
                {sev} ({group.length})
              </span>
            </h3>
            <div className="space-y-2">
              {group.map((issue) => (
                <IssueCard key={issue.id} issue={issue} onApplyFix={onApplyFix} />
              ))}
            </div>
          </section>
        )
      })}
    </div>
  )
}

function IssueCard({
  issue,
  onApplyFix,
}: {
  issue: Issue
  onApplyFix?: (spec: TransformSpec) => void
}) {
  return (
    <div
      className={clsx(
        'rounded-md border px-3 py-2.5 text-xs',
        issue.severity === 'error' && 'border-danger/40 bg-danger/5',
        issue.severity === 'warning' && 'border-warning/40 bg-warning/5',
        issue.severity === 'info' && 'border-info/40 bg-info/5'
      )}
    >
      <p className="font-medium text-gray-100 mb-1">{issue.message}</p>
      {issue.column && (
        <p className="text-gray-500 mb-1">
          Column: <span className="font-mono text-gray-300">{issue.column}</span>
        </p>
      )}
      {issue.affectedRows !== undefined && issue.affectedRows > 0 && (
        <p className="text-gray-500 mb-1">
          Affected rows: <span className="text-gray-300">{issue.affectedRows.toLocaleString()}</span>
        </p>
      )}
      {issue.sampleValues && issue.sampleValues.length > 0 && (
        <p className="text-gray-500 mb-1">
          Samples:{' '}
          {issue.sampleValues.slice(0, 3).map((v, i) => (
            <code key={i} className="font-mono bg-surface-overlay px-1 rounded mr-1 text-gray-300">
              {v}
            </code>
          ))}
        </p>
      )}
      {issue.suggestedFix && onApplyFix && (
        <button
          className="btn btn-ghost text-xs mt-1 px-2 py-0.5"
          onClick={() => {
            if (!issue.suggestedFix) return
            const { columnName, op, params } = issue.suggestedFix
            onApplyFix({ column: columnName, op, params } as TransformSpec)
          }}
        >
          Apply fix: {issue.suggestedFix.label}
        </button>
      )}
    </div>
  )
}

function SeverityIcon({ severity }: { severity: Issue['severity'] }) {
  if (severity === 'error') return <span className="text-danger">✕</span>
  if (severity === 'warning') return <span className="text-warning">⚠</span>
  return <span className="text-info">ℹ</span>
}

function severityTextClass(severity: Issue['severity']) {
  if (severity === 'error') return 'text-danger'
  if (severity === 'warning') return 'text-warning'
  return 'text-info'
}

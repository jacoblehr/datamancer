import { useEffect } from 'react'
import clsx from 'clsx'
import { IssueList } from '../components/IssueList'
import { ColumnInspector } from '../components/ColumnInspector'
import { useDatasetStore } from '../store/datasetStore'
import type { TransformSpec } from '../types'

interface Props {
  datasetId: string
  onNavigateToTransform?: (spec: TransformSpec) => void
}

/**
 * Profile view — column cards grid + issue list.
 */
export function ProfileView({ datasetId, onNavigateToTransform }: Props) {
  const { profiles, datasets, profileDataset, activeColumnName, setActiveColumn } = useDatasetStore()

  const dataset = datasets[datasetId]
  const profile = profiles[datasetId]

  useEffect(() => {
    if (datasetId && !profile) profileDataset(datasetId)
  }, [datasetId, profile, profileDataset])

  if (!profile) {
    return (
      <div className="flex items-center justify-center h-full text-gray-400 text-sm">
        {dataset ? 'Profiling…' : 'Loading…'}
      </div>
    )
  }

  const activeColProfile = activeColumnName
    ? profile.columnProfiles.find((c) => c.name === activeColumnName) ?? null
    : null
  const issueCountByColumn = profile.issues.reduce<Record<string, number>>((acc, issue) => {
    if (issue.column) acc[issue.column] = (acc[issue.column] ?? 0) + 1
    return acc
  }, {})

  async function handleApplyFix(spec: TransformSpec) {
    if (onNavigateToTransform) {
      onNavigateToTransform(spec)
    }
  }

  return (
    <div className="flex h-full overflow-hidden">
      {/* Left: stats + issues */}
      <div className="flex-1 overflow-y-auto p-4 space-y-6">
        {/* Dataset-level stats */}
        <div className="grid grid-cols-3 gap-3">
          <StatCard label="Rows" value={dataset?.rowCount?.toLocaleString() ?? '—'} />
          <StatCard label="Duplicate rows" value={profile.duplicateRows.toLocaleString()} warn={profile.duplicateRows > 0} />
          <StatCard
            label="Candidate keys"
            value={(profile.candidateKeys ?? []).length > 0 ? (profile.candidateKeys ?? []).join(', ') : 'none'}
          />
        </div>

        {/* Column cards */}
        <section>
          <h2 className="text-xs font-semibold uppercase tracking-wider text-gray-400 mb-3">
            Columns ({profile.columnProfiles.length})
          </h2>
          <div className="grid grid-cols-2 gap-2">
            {profile.columnProfiles.map((col) => (
              <button
                key={col.name}
                className={clsx(
                  'panel p-3 text-left hover:border-brand/40 transition-colors',
                  activeColumnName === col.name && 'border-brand',
                )}
                onClick={() => setActiveColumn(activeColumnName === col.name ? null : col.name)}
              >
                <div className="flex items-center gap-2 mb-1">
                  <span className="font-mono text-xs text-gray-200 truncate">{col.name}</span>
                  <TypeBadge type={col.inferredType} />
                  {(issueCountByColumn[col.name] ?? 0) > 0 && (
                    <span className="ml-auto badge-warning text-2xs">
                      {issueCountByColumn[col.name]}
                    </span>
                  )}
                </div>
                <div className="flex gap-3 text-xs text-gray-500">
                  <span>null {(col.nullRate * 100).toFixed(0)}%</span>
                  <span>uniq {(col.uniqueRate * 100).toFixed(0)}%</span>
                </div>
              </button>
            ))}
          </div>
        </section>

        {/* Issues */}
        <section>
          <h2 className="text-xs font-semibold uppercase tracking-wider text-gray-400 mb-3">
            Issues ({profile.issues.length})
          </h2>
          <IssueList issues={profile.issues} onApplyFix={handleApplyFix} />
        </section>
      </div>

      {/* Right: column inspector */}
      {activeColProfile && (
        <aside className="w-64 border-l border-surface-border bg-surface-raised flex-shrink-0">
          <ColumnInspector
            profile={activeColProfile}
            onClose={() => setActiveColumn(null)}
          />
        </aside>
      )}
    </div>
  )
}

function StatCard({ label, value, warn }: { label: string; value: string; warn?: boolean }) {
  return (
    <div className="panel p-3">
      <p className="text-2xs text-gray-500 uppercase tracking-wide mb-1">{label}</p>
      <p className={`text-sm font-semibold ${warn ? 'text-warning' : 'text-gray-100'}`}>{value}</p>
    </div>
  )
}

function TypeBadge({ type }: { type: string }) {
  const colors: Record<string, string> = {
    string: 'bg-info/20 text-info',
    integer: 'bg-success/20 text-success',
    float: 'bg-success/20 text-success',
    boolean: 'bg-brand/20 text-brand-hover',
    date: 'bg-warning/20 text-warning',
    json: 'bg-purple-500/20 text-purple-300',
    unknown: 'bg-surface-overlay text-gray-400',
  }
  return (
    <span className={clsx('badge text-2xs', colors[type] ?? colors.unknown)}>
      {type}
    </span>
  )
}

import clsx from 'clsx'
import type { ColumnProfile } from '../../types'

interface Props {
  columns: ColumnProfile[]
  remaining: number
  activeColumnName: string | null
  issueCountByColumn: Record<string, number>
  setActiveColumn: (name: string | null) => void
}

export function ProfileColumnCards({ columns, remaining, activeColumnName, issueCountByColumn, setActiveColumn }: Props) {
  return (
    <div className="grid grid-cols-2 gap-2">
      {columns.map((col, idx) => (
        <button
          key={col.name}
          className={clsx(
            'panel p-3 text-left hover:border-brand/40 transition-colors stream-card',
            activeColumnName === col.name && 'border-brand',
          )}
          style={{ animationDelay: `${Math.min(idx, 10) * 0.03}s` }}
          aria-pressed={activeColumnName === col.name}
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
            {col.mean !== undefined && (
              <span className="ml-auto font-mono text-2xs text-gray-500">
                μ {col.mean.toFixed(2)}
                {col.stdDev !== undefined && <> σ {col.stdDev.toFixed(2)}</>}
              </span>
            )}
          </div>
          {col.topValues && col.topValues[0] && (
            <p className="mt-1 text-2xs text-gray-500 truncate">
              Top: <span className="font-mono text-gray-500">{col.topValues[0].value}</span>
              <span className="ml-1 text-gray-500">({(col.topValues[0].pct * 100).toFixed(1)}%)</span>
            </p>
          )}
          {col.patterns && col.patterns.length > 0 && (
            <div className="mt-1 flex flex-wrap gap-1">
              {col.patterns.map((p) => (
                <span key={p.pattern} className="px-1.5 py-px rounded text-2xs bg-brand/10 text-brand">
                  {p.pattern}
                </span>
              ))}
            </div>
          )}
          {col.distribution && col.distribution.length > 0 && (
            <MiniSparkline distribution={col.distribution} type={col.inferredType} />
          )}
          <div className="mt-2 h-1.5 overflow-hidden rounded-full bg-surface">
            <div
              className={clsx(
                'h-full rounded-full transition-all duration-500',
                col.nullRate > 0.5 ? 'bg-danger' : col.nullRate > 0.2 ? 'bg-warning' : 'bg-success',
              )}
              style={{ width: `${Math.max(col.nullRate * 100, col.nullRate > 0 ? 4 : 0)}%` }}
            />
          </div>
        </button>
      ))}
      {/* Remaining skeleton cards still dripping in */}
      {remaining > 0 && (
        Array.from({ length: Math.min(2, remaining) }).map((_, i) => (
          <div key={`sk-${i}`} className="panel p-3">
            <div className="flex items-center gap-2 mb-2">
              <div className="skeleton h-3 w-24 rounded" />
              <div className="skeleton h-4 w-12 rounded-full ml-auto" />
            </div>
            <div className="flex gap-3">
              <div className="skeleton h-2.5 w-14 rounded" />
              <div className="skeleton h-2.5 w-14 rounded" />
            </div>
            <div className="mt-2 h-1.5 rounded-full skeleton w-full" />
          </div>
        ))
      )}
    </div>
  )
}

function MiniSparkline({
  distribution,
  type,
}: {
  distribution: Array<{ label: string; count: number }>
  type: string
}) {
  const max = Math.max(...distribution.map((b) => b.count), 1)
  const bins = distribution.slice(0, 20)
  const isNumeric = type === 'integer' || type === 'float'
  return (
    <div className="flex items-end gap-px h-5 mt-1.5" aria-hidden>
      {bins.map((bin, i) => (
        <div
          key={i}
          className={clsx('flex-1 rounded-sm min-w-0', isNumeric ? 'bg-info/40' : 'bg-brand/35')}
          style={{ height: `${Math.max(Math.round((bin.count / max) * 100), 8)}%` }}
        />
      ))}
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

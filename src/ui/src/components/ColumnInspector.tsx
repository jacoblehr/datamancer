import clsx from 'clsx'
import type { ColumnProfile } from '../types'

interface Props {
  profile: ColumnProfile
  onClose?: () => void
}

/**
 * Right-panel inspector for a single column's profile data.
 */
export function ColumnInspector({ profile, onClose }: Props) {
  return (
    <div className="flex flex-col h-full overflow-y-auto text-sm">
      <div className="flex items-center justify-between px-4 py-3 border-b border-surface-border sticky top-0 bg-surface-raised z-10">
        <div className="flex items-center gap-2">
          <span className="font-mono text-gray-100 font-semibold truncate max-w-[160px]">
            {profile.name}
          </span>
          <TypeBadge type={profile.inferredType} />
        </div>
        {onClose && (
          <button
            className="btn-ghost text-xs px-1.5 py-0.5"
            onClick={onClose}
            aria-label="Close inspector"
          >
            ✕
          </button>
        )}
      </div>

      <div className="px-4 py-3 space-y-5">
        {/* Stats row */}
        <div className="grid grid-cols-2 gap-3">
          <Stat label="Null rate" value={`${(profile.nullRate * 100).toFixed(1)}%`} warn={profile.nullRate > 0.2} />
          <Stat label="Unique rate" value={`${(profile.uniqueRate * 100).toFixed(1)}%`} />
          {profile.min !== undefined && <Stat label="Min" value={String(profile.min)} />}
          {profile.max !== undefined && <Stat label="Max" value={String(profile.max)} />}
          {profile.mean !== undefined && <Stat label="Mean" value={profile.mean.toFixed(2)} />}
        </div>

        {/* Distribution */}
        {profile.distribution && profile.distribution.length > 0 && (
          <section>
            <h3 className="text-xs font-semibold text-gray-400 uppercase tracking-wider mb-2">
              Distribution
            </h3>
            <DistributionChart bins={profile.distribution} />
          </section>
        )}

        {/* Detected patterns */}
        {profile.patterns && profile.patterns.length > 0 && (
          <section>
            <h3 className="text-xs font-semibold text-gray-400 uppercase tracking-wider mb-2">
              Patterns
            </h3>
            <div className="space-y-1.5">
              {profile.patterns.map((p) => (
                <div key={p.pattern} className="flex items-center gap-2">
                  <span className="text-xs text-gray-300">{p.pattern}</span>
                  <div className="flex-1 h-1.5 bg-surface-border rounded-full overflow-hidden">
                    <div
                      className="h-full bg-brand rounded-full"
                      style={{ width: `${(p.coverage * 100).toFixed(0)}%` }}
                    />
                  </div>
                  <span className="text-xs text-gray-500">
                    {(p.coverage * 100).toFixed(0)}%
                  </span>
                </div>
              ))}
            </div>
          </section>
        )}
      </div>
    </div>
  )
}

function Stat({ label, value, warn }: { label: string; value: string; warn?: boolean }) {
  return (
    <div className="bg-surface rounded-md px-3 py-2">
      <p className="text-2xs text-gray-500 uppercase tracking-wide mb-0.5">{label}</p>
      <p className={clsx('text-sm font-mono font-semibold', warn ? 'text-warning' : 'text-gray-100')}>
        {value}
      </p>
    </div>
  )
}

function TypeBadge({ type }: { type: string }) {
  const colors: Record<string, string> = {
    string: 'bg-info/20 text-info',
    integer: 'bg-success/20 text-success',
    float: 'bg-success/20 text-success',
    boolean: 'bg-brand/20 text-brand',
    date: 'bg-warning/20 text-warning',
    json: 'bg-purple-500/20 text-purple-300',
    unknown: 'bg-surface-border text-gray-400',
  }
  return (
    <span className={clsx('badge text-2xs', colors[type] ?? colors.unknown)}>
      {type}
    </span>
  )
}

function DistributionChart({ bins }: { bins: Array<{ label: string; count: number }> }) {
  const max = Math.max(...bins.map((b) => b.count), 1)
  return (
    <div className="flex items-end gap-0.5 h-20">
      {bins.map((bin) => (
        <div key={bin.label} className="flex flex-col items-center flex-1 gap-1 group">
          <div
            className="w-full bg-brand/60 rounded-sm group-hover:bg-brand transition-colors"
            style={{ height: `${(bin.count / max) * 64}px` }}
            title={`${bin.label}: ${bin.count}`}
          />
          <span className="text-2xs text-gray-600 truncate w-full text-center hidden group-hover:block">
            {bin.label}
          </span>
        </div>
      ))}
    </div>
  )
}

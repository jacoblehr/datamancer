import clsx from 'clsx'
import { AlertTriangle, BarChart3, Info, X, XCircle } from 'lucide-react'
import {
  BarChart,
  Bar,
  XAxis,
  YAxis,
  Tooltip,
  ResponsiveContainer,
  ReferenceLine,
} from 'recharts'
import type { ColumnProfile, Issue, TransformSpec } from '../types'

interface Props {
  profile: ColumnProfile
  issues?: Issue[]
  onClose?: () => void
  onApplyFix?: (spec: TransformSpec) => void
}

const TOOLTIP_STYLE = {
  contentStyle: { backgroundColor: '#1a1d27', border: '1px solid #2e3147', fontSize: 11, borderRadius: 6 },
  labelStyle: { color: '#9ca3af' },
  itemStyle: { color: '#5eead4' },
}

/**
 * Right-panel inspector for a single column's profile data.
 */
export function ColumnInspector({ profile, issues, onClose, onApplyFix }: Props) {
  const isNumeric = profile.inferredType === 'integer' || profile.inferredType === 'float'
  const isString = profile.inferredType === 'string'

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
            className="icon-btn"
            onClick={onClose}
            aria-label="Close inspector"
          >
            <X size={14} aria-hidden />
          </button>
        )}
      </div>

      <div className="px-4 py-3 space-y-5">
        {/* Null rate bar */}
        <div>
          <div className="flex justify-between text-2xs mb-1">
            <span className="text-gray-500 uppercase tracking-wide">Null rate</span>
            <span className={clsx('font-mono', profile.nullRate > 0.2 ? 'text-warning' : 'text-gray-400')}>
              {(profile.nullRate * 100).toFixed(1)}%
            </span>
          </div>
          <div className="h-1.5 bg-surface-border rounded-full overflow-hidden">
            <div
              className={clsx(
                'h-full rounded-full transition-all duration-500',
                profile.nullRate > 0.5 ? 'bg-danger' : profile.nullRate > 0.2 ? 'bg-warning' : 'bg-success'
              )}
              style={{ width: `${(profile.nullRate * 100).toFixed(1)}%` }}
            />
          </div>
        </div>

        {/* Stats grid */}
        <div className="grid grid-cols-2 gap-2">
          <Stat label="Unique rate" value={`${(profile.uniqueRate * 100).toFixed(1)}%`} />
          {profile.min !== undefined && <Stat label="Min" value={String(profile.min)} />}
          {profile.max !== undefined && <Stat label="Max" value={String(profile.max)} />}
          {profile.mean !== undefined && <Stat label="Mean" value={profile.mean.toFixed(3)} />}
          {profile.median !== undefined && <Stat label="Median" value={profile.median.toFixed(3)} />}
          {profile.stdDev !== undefined && <Stat label="Std Dev" value={profile.stdDev.toFixed(3)} />}
          {profile.q1 !== undefined && <Stat label="Q1 (25%)" value={profile.q1.toFixed(3)} />}
          {profile.q3 !== undefined && <Stat label="Q3 (75%)" value={profile.q3.toFixed(3)} />}
          {profile.p5 !== undefined && <Stat label="P5" value={profile.p5.toFixed(3)} />}
          {profile.p95 !== undefined && <Stat label="P95" value={profile.p95.toFixed(3)} />}
        </div>

        {/* String length stats */}
        {isString && profile.stringLengthStats && (
          <section>
            <h3 className="text-2xs font-semibold text-gray-400 uppercase tracking-wider mb-2">String Length</h3>
            <div className="grid grid-cols-4 gap-1.5">
              <MiniStat label="Min" value={profile.stringLengthStats.min} />
              <MiniStat label="P50" value={profile.stringLengthStats.p50} />
              <MiniStat label="Avg" value={profile.stringLengthStats.avg.toFixed(1)} />
              <MiniStat label="Max" value={profile.stringLengthStats.max} />
            </div>
          </section>
        )}

        {/* Distribution */}
        {profile.distribution && profile.distribution.length > 0 && (
          <section>
            <h3 className="mb-2 inline-flex items-center gap-2 text-xs font-semibold text-gray-400 uppercase tracking-wider">
              <BarChart3 size={14} aria-hidden />
              Distribution
            </h3>
            {isNumeric ? (
              <ResponsiveContainer width="100%" height={120}>
                <BarChart
                  data={profile.distribution.map((b) => ({ name: b.label, count: b.count }))}
                  margin={{ top: 4, right: 4, bottom: 4, left: 0 }}
                >
                  <XAxis dataKey="name" tick={{ fontSize: 8, fill: '#6b7280' }} interval="preserveStartEnd" />
                  <YAxis tick={{ fontSize: 9, fill: '#6b7280' }} width={28} />
                  <Tooltip {...TOOLTIP_STYLE} />
                  <Bar dataKey="count" fill="#2dd4bf" radius={[2, 2, 0, 0]} fillOpacity={0.85} />
                  {profile.mean !== undefined && (
                    <ReferenceLine
                      x={profile.mean.toFixed(2)}
                      stroke="#2dd4bf"
                      strokeDasharray="3 2"
                      strokeWidth={1.5}
                    />
                  )}
                  {profile.median !== undefined && (
                    <ReferenceLine
                      x={profile.median.toFixed(2)}
                      stroke="#38bdf8"
                      strokeDasharray="3 2"
                      strokeWidth={1.5}
                    />
                  )}
                </BarChart>
              </ResponsiveContainer>
            ) : (
              <div className="space-y-1">
                {profile.distribution.slice(0, 12).map((bin) => {
                  const maxCount = Math.max(...profile.distribution!.map((b) => b.count))
                  return (
                    <div key={bin.label} className="flex items-center gap-2">
                      <span className="text-2xs text-gray-400 w-24 truncate">{bin.label}</span>
                      <div className="flex-1 h-2 bg-surface-border rounded-full overflow-hidden">
                        <div
                          className="h-full bg-brand/70 rounded-full"
                          style={{ width: `${(bin.count / maxCount) * 100}%` }}
                        />
                      </div>
                      <span className="text-2xs text-gray-500 w-8 text-right tabular-nums">{bin.count}</span>
                    </div>
                  )
                })}
              </div>
            )}
          </section>
        )}

        {/* Top Values */}
        {profile.topValues && profile.topValues.length > 0 && (
          <section>
            <h3 className="text-2xs font-semibold text-gray-400 uppercase tracking-wider mb-2">Top Values</h3>
            <div className="space-y-1">
              {profile.topValues.map((tv) => (
                <div key={tv.value} className="flex items-center gap-2">
                  <span className="text-2xs font-mono text-gray-300 w-28 truncate">{tv.value}</span>
                  <div className="flex-1 h-1.5 bg-surface-border rounded-full overflow-hidden">
                    <div
                      className="h-full bg-brand/60 rounded-full"
                      style={{ width: `${(tv.pct * 100).toFixed(1)}%` }}
                    />
                  </div>
                  <span className="text-2xs text-gray-500 tabular-nums w-10 text-right">
                    {(tv.pct * 100).toFixed(1)}%
                  </span>
                </div>
              ))}
            </div>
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
                  <span className="text-xs text-gray-300 w-20">{p.pattern}</span>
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

        {/* Column-scoped issues */}
        {issues && issues.length > 0 && (
          <section>
            <h3 className="text-2xs font-semibold text-gray-400 uppercase tracking-wider mb-2">Issues</h3>
            <div className="space-y-2">
              {issues.map((issue) => (
                <div
                  key={issue.id}
                  className={clsx(
                    'rounded border p-2 text-2xs',
                    issue.severity === 'error' ? 'border-danger/40 bg-danger/5' :
                    issue.severity === 'warning' ? 'border-warning/40 bg-warning/5' :
                    'border-surface-border bg-surface',
                  )}
                >
                  <div className="flex items-start gap-1.5 mb-1">
                    {issue.severity === 'error' ? (
                      <XCircle size={11} className="text-danger mt-px flex-shrink-0" />
                    ) : issue.severity === 'warning' ? (
                      <AlertTriangle size={11} className="text-warning mt-px flex-shrink-0" />
                    ) : (
                      <Info size={11} className="text-info mt-px flex-shrink-0" />
                    )}
                    <p className="text-gray-300 leading-tight">{issue.message}</p>
                  </div>
                  {issue.sampleValues && issue.sampleValues.length > 0 && (
                    <p className="text-gray-600 ml-[19px] truncate">
                      e.g.{' '}
                      {issue.sampleValues.slice(0, 3).map((v, i) => (
                        <span key={i} className="font-mono bg-surface-border/50 px-1 rounded mx-0.5">{v}</span>
                      ))}
                    </p>
                  )}
                  {issue.suggestedFix && onApplyFix && (
                    <button
                      className="mt-1.5 ml-[19px] text-brand hover:text-brand-hover transition-colors text-2xs font-medium"
                      onClick={() => onApplyFix({
                        column: issue.suggestedFix!.columnName,
                        op: issue.suggestedFix!.op,
                        params: issue.suggestedFix!.params,
                      })}
                    >
                      Apply fix: {issue.suggestedFix.label} →
                    </button>
                  )}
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
    <div className="rounded-md border border-surface-border/70 bg-surface px-3 py-2">
      <p className="text-2xs text-gray-500 uppercase tracking-wide mb-0.5">{label}</p>
      <p className={clsx('text-xs font-mono font-semibold', warn ? 'text-warning' : 'text-gray-100')}>
        {value}
      </p>
    </div>
  )
}

function MiniStat({ label, value }: { label: string; value: string | number }) {
  return (
    <div className="rounded border border-surface-border/50 bg-surface px-2 py-1.5 text-center">
      <p className="text-2xs text-gray-600 mb-0.5">{label}</p>
      <p className="text-2xs font-mono text-gray-300">{value}</p>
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

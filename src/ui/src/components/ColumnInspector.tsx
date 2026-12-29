import { useState } from 'react'
import clsx from 'clsx'
import { VisibleWhitespace } from './VisibleWhitespace'
import { blankText } from '../views/profile/blankText'
import { FixPreviewDialog } from './FixPreview'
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
import { useChartTheme } from '../hooks/useChartTheme'
import { TypeBadge } from './ColumnType'

interface Props {
  profile: ColumnProfile
  issues?: Issue[]
  onClose?: () => void
  /** Dataset the fix would read: the real input at the position it goes. */
  datasetId: string
  /** Shown after the placement note, e.g. "Apply and create workflow". */
  applyLabel?: string
  /** "Applies after step 2: Trim names." or null when the step goes first. */
  placementNote?: string | null
  /** Runs after the preview is confirmed; the preview saves nothing itself. */
  onApplyFix?: (spec: TransformSpec) => void | Promise<void>
  /** Only the essentials (nulls, uniqueness, issues and their fixes), beside the grid. */
  summary?: boolean
  /** Shown with summary: open the column in the full Profile view. */
  onOpenProfile?: () => void
}

/**
 * Right-panel inspector for a single column's profile data.
 */
export function ColumnInspector({ profile, issues, onClose, datasetId, applyLabel = 'Apply step', placementNote = null, onApplyFix, summary = false, onOpenProfile }: Props) {
  const ct = useChartTheme()
  // The fix awaiting its preview; the target is built from live props so a changed input marks the preview stale.
  const [pendingFix, setPendingFix] = useState<{ title: string; spec: TransformSpec } | null>(null)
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
        {/* Blank rate bar */}
        <div>
          <div className="flex justify-between text-2xs mb-1">
            <span className="section-label">Blank rate</span>
            <span className={clsx('font-mono', profile.blankRate > 0.2 ? 'text-warning' : 'text-gray-400')}>
              {(profile.blankRate * 100).toFixed(1)}%
            </span>
          </div>
          <div className="h-1.5 bg-surface-border rounded-full overflow-hidden">
            <div
              className={clsx(
                'h-full rounded-full transition-all duration-500',
                profile.blankRate > 0.5 ? 'bg-danger' : profile.blankRate > 0.2 ? 'bg-warning' : 'bg-success'
              )}
              style={{ width: `${(profile.blankRate * 100).toFixed(1)}%` }}
            />
          </div>
          <p className="mt-1 text-2xs text-gray-400">{blankText(profile)}</p>
        </div>

        {/* Stats grid */}
        <div className="grid grid-cols-2 gap-2">
          <Stat label="Unique rate" value={`${(profile.uniqueRate * 100).toFixed(1)}%`} />
          {!summary && <>
          {/* Alphabetical min and max of text (e.g. emails) say nothing useful. */}
          {!isString && profile.min !== undefined && <Stat label="Min" value={String(profile.min)} />}
          {!isString && profile.max !== undefined && <Stat label="Max" value={String(profile.max)} />}
          {profile.mean !== undefined && <Stat label="Mean" value={profile.mean.toFixed(3)} />}
          {profile.median !== undefined && <Stat label="Median" value={profile.median.toFixed(3)} />}
          {profile.stdDev !== undefined && <Stat label="Std Dev" value={profile.stdDev.toFixed(3)} />}
          {profile.q1 !== undefined && <Stat label="Q1 (25%)" value={profile.q1.toFixed(3)} />}
          {profile.q3 !== undefined && <Stat label="Q3 (75%)" value={profile.q3.toFixed(3)} />}
          {profile.p5 !== undefined && <Stat label="P5" value={profile.p5.toFixed(3)} />}
          {profile.p95 !== undefined && <Stat label="P95" value={profile.p95.toFixed(3)} />}
          </>}
        </div>

        {summary && onOpenProfile && (
          <button type="button" className="btn-ghost w-full border border-surface-border text-xs" onClick={onOpenProfile}>
            <BarChart3 size={12} aria-hidden /> Distribution and patterns in Profile
          </button>
        )}

        {/* String length stats */}
        {!summary && isString && profile.stringLengthStats && (
          <section>
            <h3 className="section-label mb-2">String Length</h3>
            <div className="grid grid-cols-4 gap-1.5">
              <MiniStat label="Min" value={profile.stringLengthStats.min} />
              <MiniStat label="P50" value={profile.stringLengthStats.p50} />
              <MiniStat label="Avg" value={profile.stringLengthStats.avg.toFixed(1)} />
              <MiniStat label="Max" value={profile.stringLengthStats.max} />
            </div>
          </section>
        )}

        {/* Distribution */}
        {!summary && profile.distribution && profile.distribution.length > 0 && (
          <section>
            <h3 className="section-label mb-2 inline-flex items-center gap-2">
              <BarChart3 size={14} aria-hidden />
              Distribution
            </h3>
            {isNumeric ? (
              <ResponsiveContainer width="100%" height={120}>
                <BarChart
                  data={profile.distribution.map((b) => ({ name: b.label, count: b.count }))}
                  margin={{ top: 4, right: 4, bottom: 4, left: 0 }}
                >
                  <XAxis dataKey="name" tick={ct.tick} interval="preserveStartEnd" />
                  <YAxis tick={ct.tick} width={28} />
                  <Tooltip {...ct.tooltip} />
                  <Bar dataKey="count" fill={ct.brand} radius={[2, 2, 0, 0]} fillOpacity={0.85} />
                  {profile.mean !== undefined && (
                    <ReferenceLine
                      x={profile.mean.toFixed(2)}
                      stroke={ct.brand}
                      strokeDasharray="3 2"
                      strokeWidth={1.5}
                    />
                  )}
                  {profile.median !== undefined && (
                    <ReferenceLine
                      x={profile.median.toFixed(2)}
                      stroke={ct.info}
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
                      <span className="text-2xs text-gray-400 w-24 truncate whitespace-pre" title={bin.label}><VisibleWhitespace value={bin.label} /></span>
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

        {/* Top values; for text the distribution above already lists the same values. */}
        {!summary && profile.topValues && profile.topValues.length > 0 && (isNumeric || !profile.distribution?.length) && (
          <section>
            <h3 className="section-label mb-2">Top Values</h3>
            <div className="space-y-1">
              {profile.topValues.map((tv) => (
                <div key={tv.value} className="flex items-center gap-2">
                  <span className="text-2xs font-mono text-gray-300 w-28 truncate whitespace-pre" title={tv.value}><VisibleWhitespace value={tv.value} /></span>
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
        {!summary && profile.patterns && profile.patterns.length > 0 && (
          <section>
            <h3 className="section-label mb-2">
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
            <h3 className="section-label mb-2">Issues</h3>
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
                    <p className="text-gray-500 ml-[19px] truncate">
                      e.g.{' '}
                      {issue.sampleValues.slice(0, 3).map((v, i) => (
                        <span key={i} className="font-mono bg-surface-border/50 px-1 rounded mx-0.5">{v}</span>
                      ))}
                    </p>
                  )}
                  {issue.suggestedFix && onApplyFix && (
                    <button
                      className="mt-1.5 ml-[19px] text-brand hover:text-brand-hover transition-colors text-2xs font-medium"
                      onClick={() => {
                        const fix = issue.suggestedFix!
                        const spec: TransformSpec = { column: fix.columnName, op: fix.op, params: fix.params }
                        setPendingFix({ title: fix.columnName ? `${fix.label} in ${fix.columnName}` : fix.label, spec })
                      }}
                    >
                      Review fix: {issue.suggestedFix.label}
                    </button>
                  )}
                </div>
              ))}
            </div>
          </section>
        )}
      </div>
      {pendingFix && onApplyFix && (
        <FixPreviewDialog
          target={{ ...pendingFix, inputDatasetId: datasetId, placementNote }}
          applyLabel={applyLabel}
          onClose={() => setPendingFix(null)}
          onApply={async () => {
            await onApplyFix(pendingFix.spec)
            setPendingFix(null)
          }}
        />
      )}
    </div>
  )
}

function Stat({ label, value, warn }: { label: string; value: string; warn?: boolean }) {
  return (
    <div className="rounded-md border border-surface-border/70 bg-surface px-3 py-2">
      <p className="section-label mb-0.5">{label}</p>
      <p className={clsx('text-xs font-mono font-semibold', warn ? 'text-warning' : 'text-gray-100')}>
        {value}
      </p>
    </div>
  )
}

function MiniStat({ label, value }: { label: string; value: string | number }) {
  return (
    <div className="rounded border border-surface-border/50 bg-surface px-2 py-1.5 text-center">
      <p className="text-2xs text-gray-500 mb-0.5">{label}</p>
      <p className="text-2xs font-mono text-gray-300">{value}</p>
    </div>
  )
}


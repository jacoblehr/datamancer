import { useEffect, useState } from 'react'
import clsx from 'clsx'
import { AlertTriangle, ArrowUpDown, Calendar, CheckCircle2, ChevronDown, ChevronRight, Columns3, Hash, HelpCircle, Search, ToggleLeft, Type, X } from 'lucide-react'
import { IssueList } from '../components/IssueList'
import { ColumnInspector } from '../components/ColumnInspector'
import { useDatasetStore } from '../store/datasetStore'
import type { ColumnProfile, TransformSpec } from '../types'
import { errorMessage } from '../lib/errors'

type SortBy = 'name' | 'null_rate' | 'unique_rate' | 'type'

interface Props {
  datasetId: string
  onNavigateToTransform?: (spec: TransformSpec) => void
}

/**
 * Profile view — column cards grid + issue list.
 * Column cards stream in progressively once profiling completes.
 */
export function ProfileView({ datasetId, onNavigateToTransform }: Props) {
  const { profiles, datasets, profileDataset, isProfileLoading, activeColumnName, setActiveColumn } = useDatasetStore()
  const [query, setQuery] = useState('')
  const [columnFilter, setColumnFilter] = useState<'all' | 'issues' | 'missing'>('all')
  const [sortBy, setSortBy] = useState<SortBy>('name')
  const [typeFilter, setTypeFilter] = useState<string | null>(null)
  // Track how many cards to show to create a drip effect after profile arrives.
  const [visibleCardCount, setVisibleCardCount] = useState(0)
  // Collapsed sections — persisted to localStorage
  const [collapsedSections, setCollapsedSections] = useState<Set<string>>(() => {
    try {
      const raw = localStorage.getItem('profile-view-collapsed')
      return raw ? new Set(JSON.parse(raw) as string[]) : new Set()
    } catch { return new Set() }
  })

  const dataset = datasets[datasetId]
  const profile = profiles[datasetId]
  const [profileError, setProfileError] = useState<string | null>(null)

  useEffect(() => {
    if (datasetId && !profile) {
      setProfileError(null)
      profileDataset(datasetId).catch((err) => {
        setProfileError(errorMessage(err))
      })
    }
  }, [datasetId, profile, profileDataset])

  // When a new profile arrives, drip cards in.
  useEffect(() => {
    if (!profile) {
      setVisibleCardCount(0)
      return
    }
    setVisibleCardCount(0)
    const total = profile.columnProfiles.length
    let shown = 0
    const interval = setInterval(() => {
      shown = Math.min(shown + 3, total)
      setVisibleCardCount(shown)
      if (shown >= total) clearInterval(interval)
    }, 40)
    return () => clearInterval(interval)
  }, [profile])

  // Error state — profile failed to load.
  if (profileError) {
    return (
      <div className="flex flex-col items-center justify-center h-full gap-3 text-sm">
        <AlertTriangle size={28} className="text-danger" aria-hidden />
        <p className="font-medium text-gray-300">Could not load profile</p>
        <p className="text-xs text-gray-500 max-w-xs text-center" role="alert">{profileError}</p>
        <button
          className="btn-ghost text-xs px-3 py-1.5 mt-1"
          onClick={() => {
            setProfileError(null)
            profileDataset(datasetId).catch((err) => {
              setProfileError(errorMessage(err))
            })
          }}
        >
          Try again
        </button>
      </div>
    )
  }

  // Skeleton loading state.
  if (isProfileLoading || (!profile && dataset)) {
    const colCount = Math.min(dataset?.columns.length ?? 8, 12)
    return (
      <div className="flex h-full overflow-hidden">
        <div className="flex-1 overflow-y-auto p-4 space-y-6">
          <p className="text-sm text-gray-400" role="status">Profiling columns and checking data quality…</p>
          {/* Stat cards skeleton */}
          <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
            {[0, 1, 2, 3].map((i) => (
              <div key={i} className="panel p-3">
                <div className="skeleton h-2.5 w-12 rounded mb-2" style={{ animationDelay: `${i * 0.1}s` }} />
                <div className="skeleton h-4 w-20 rounded" style={{ animationDelay: `${i * 0.1 + 0.05}s` }} />
              </div>
            ))}
          </div>
          {/* Column card skeletons */}
          <section>
            <div className="mb-3 flex items-center gap-2">
              <Columns3 size={14} className="text-gray-500" aria-hidden />
              <div className="skeleton h-2.5 w-24 rounded" />
              <span className="live-dot ml-auto" aria-hidden />
            </div>
            <div className="grid grid-cols-2 gap-2">
              {Array.from({ length: colCount }).map((_, i) => (
                <div key={i} className="panel p-3 stream-card" style={{ animationDelay: `${i * 0.045}s` }}>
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
              ))}
            </div>
          </section>
        </div>
      </div>
    )
  }

  if (!profile) {
    return (
      <div className="flex items-center justify-center h-full text-gray-400 text-sm" role="status">
        {datasetId ? 'Waiting for dataset details…' : 'Choose an input dataset to profile its columns.'}
      </div>
    )
  }

  const activeColProfile = activeColumnName
    ? profile.columnProfiles.find((c) => c.name === activeColumnName) ?? null
    : null
  const activeColIssues = activeColumnName
    ? profile.issues.filter((i) => i.column === activeColumnName)
    : []
  const issueCountByColumn = profile.issues.reduce<Record<string, number>>((acc, issue) => {
    if (issue.column) acc[issue.column] = (acc[issue.column] ?? 0) + 1
    return acc
  }, {})
  const avgNullRate =
    profile.columnProfiles.length > 0
      ? profile.columnProfiles.reduce((s, c) => s + c.nullRate, 0) / profile.columnProfiles.length
      : 0
  const maxIssueSeverity = profile.issues.some((i) => i.severity === 'error')
    ? 'error'
    : profile.issues.some((i) => i.severity === 'warning')
      ? 'warning'
      : null

  function toggleSection(id: string) {
    setCollapsedSections((prev) => {
      const next = new Set(prev)
      if (next.has(id)) next.delete(id); else next.add(id)
      try { localStorage.setItem('profile-view-collapsed', JSON.stringify([...next])) } catch (error) {
        console.warn('Unable to persist profile layout preferences', error)
      }
      return next
    })
  }
  const isSectionCollapsed = (id: string) => collapsedSections.has(id)

  const filteredColumns = profile.columnProfiles
    .filter((col) => {
      const matchesQuery = col.name.toLowerCase().includes(query.trim().toLowerCase())
      const matchesFilter =
        columnFilter === 'all'
          || (columnFilter === 'issues' && (issueCountByColumn[col.name] ?? 0) > 0)
          || (columnFilter === 'missing' && col.nullRate > 0)
      const matchesType = typeFilter === null || col.inferredType === typeFilter
      return matchesQuery && matchesFilter && matchesType
    })
    .sort((a, b) => {
      switch (sortBy) {
        case 'null_rate':   return b.nullRate - a.nullRate
        case 'unique_rate': return b.uniqueRate - a.uniqueRate
        case 'type':        return a.inferredType.localeCompare(b.inferredType) || a.name.localeCompare(b.name)
        default:            return a.name.localeCompare(b.name)
      }
    })
  // Apply drip cap
  const drippedColumns = filteredColumns.slice(0, visibleCardCount)

  const isFiltered = query.trim() !== '' || typeFilter !== null || columnFilter !== 'all'
  const issuesWithColumns = profile.issues.filter((i) => i.column)
  const missingCols = profile.columnProfiles.filter((c) => c.nullRate > 0)

  async function handleApplyFix(spec: TransformSpec) {
    if (onNavigateToTransform) {
      onNavigateToTransform(spec)
    }
  }

  return (
    <div className="flex h-full overflow-hidden">
      {/* Left: stats + columns + issues */}
      <div className="flex-1 overflow-y-auto p-4 space-y-3">

        {/* ── Summary stats ─────────────────────────────────── */}
        <ProfileSection
          id="stats"
          label="Summary"
          collapsed={isSectionCollapsed('stats')}
          onToggle={() => toggleSection('stats')}
        >
          <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
            <StatCard label="Rows" value={(profile.totalRows ?? dataset?.rowCount)?.toLocaleString() ?? '—'} delay={0} />
            <StatCard label="Columns" value={profile.columnProfiles.length.toString()} delay={1} />
            <StatCard
              label="Avg null rate"
              value={`${(avgNullRate * 100).toFixed(1)}%`}
              warn={avgNullRate > 0.1}
              delay={2}
            />
            <StatCard
              label="Issues"
              value={profile.issues.length.toString()}
              warn={maxIssueSeverity === 'error' || maxIssueSeverity === 'warning'}
              delay={3}
            />
          </div>
        </ProfileSection>

        {/* ── Columns ─────────────────────────────────────────── */}
        <ProfileSection
          id="columns"
          label="Columns"
          count={filteredColumns.length}
          totalCount={profile.columnProfiles.length}
          collapsed={isSectionCollapsed('columns')}
          onToggle={() => toggleSection('columns')}
          headerRight={
            /* Filter bar lives in the section header row */
            <div className="flex items-center gap-2 flex-wrap">
              {/* Type breakdown pills */}
              <TypeBreakdown
                profiles={profile.columnProfiles}
                activeType={typeFilter}
                onTypeClick={(type) => setTypeFilter(typeFilter === type ? null : type)}
                compact
              />
            </div>
          }
        >
          {/* Filter / sort toolbar */}
          <div className="mb-3 flex flex-wrap items-center gap-2">
            {/* Show all / issues / missing */}
            <div className="tab-bar">
              {([['all', 'All'], ['issues', `Issues${issuesWithColumns.length > 0 ? ` (${issuesWithColumns.length})` : ''}`], ['missing', `Missing${missingCols.length > 0 ? ` (${missingCols.length})` : ''}`]] as const).map(([value, label]) => (
                <button
                  key={value}
                  className={columnFilter === value ? 'tab-item-active' : 'tab-item-inactive'}
                  aria-pressed={columnFilter === value}
                  onClick={() => setColumnFilter(value)}
                >
                  {label}
                </button>
              ))}
            </div>
            {/* Sort */}
            <label className="relative block">
              <span className="sr-only">Sort columns</span>
              <ArrowUpDown size={12} className="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-gray-500" aria-hidden />
              <select
                className="field-input text-xs pl-7 pr-2"
                value={sortBy}
                onChange={(e) => setSortBy(e.target.value as SortBy)}
              >
                <option value="name">Name A–Z</option>
                <option value="null_rate">High null first</option>
                <option value="unique_rate">High unique first</option>
                <option value="type">By type</option>
              </select>
            </label>
            {/* Search */}
            <div className="relative flex-1 min-w-36">
              <Search size={12} className="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-gray-500" aria-hidden />
              <input
                className="field-input w-full pl-8 pr-7"
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                placeholder="Find column…"
                aria-label="Find column"
              />
              {query && (
                <button
                  onClick={() => setQuery('')}
                  className="absolute right-2 top-1/2 -translate-y-1/2 text-gray-500 hover:text-gray-300 transition-colors"
                  aria-label="Clear search"
                >
                  <X size={11} aria-hidden />
                </button>
              )}
            </div>
            {/* Clear active filters */}
            {isFiltered && (
              <button
                onClick={() => { setQuery(''); setTypeFilter(null); setColumnFilter('all') }}
                className="inline-flex items-center gap-1 px-2 py-1 text-2xs rounded text-warning hover:text-warning/80 border border-warning/30 hover:border-warning/50 bg-warning/5 transition-colors"
              >
                <X size={10} aria-hidden />
                Clear
              </button>
            )}
          </div>

          <div className="grid grid-cols-2 gap-2">
            {drippedColumns.map((col, idx) => (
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
            {visibleCardCount < filteredColumns.length && (
              Array.from({ length: Math.min(2, filteredColumns.length - visibleCardCount) }).map((_, i) => (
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
          {filteredColumns.length === 0 && (
            <div className="panel-soft py-8 text-center">
              <Search size={24} className="mx-auto mb-2 text-gray-500" aria-hidden />
              <p className="text-sm text-gray-500">No columns match this view</p>
              {isFiltered && (
                <button
                  onClick={() => { setQuery(''); setTypeFilter(null); setColumnFilter('all') }}
                  className="mt-2 text-xs text-brand hover:underline"
                >
                  Clear filters
                </button>
              )}
            </div>
          )}
        </ProfileSection>

        {/* ── Issues ────────────────────────────────────────── */}
        {visibleCardCount >= filteredColumns.length && (
          <ProfileSection
            id="issues"
            label="Issues"
            count={profile.issues.length}
            collapsed={isSectionCollapsed('issues')}
            onToggle={() => toggleSection('issues')}
            warn={maxIssueSeverity === 'error' || maxIssueSeverity === 'warning'}
          >
            {profile.issues.length === 0 ? (
              <div className="flex items-center gap-2 py-2 text-xs text-success">
                <CheckCircle2 size={13} aria-hidden />
                No issues detected
              </div>
            ) : (
              <IssueList issues={profile.issues} onApplyFix={onNavigateToTransform ? handleApplyFix : undefined} />
            )}
          </ProfileSection>
        )}
      </div>

      {/* Right: column inspector */}
      {activeColProfile && (
        <aside className="w-72 border-l border-surface-border bg-surface-raised flex-shrink-0">
          <ColumnInspector
            profile={activeColProfile}
            issues={activeColIssues}
            onClose={() => setActiveColumn(null)}
            onApplyFix={onNavigateToTransform}
          />
        </aside>
      )}
    </div>
  )
}

// ─── ProfileSection ─────────────────────────────────────────────────────────

function ProfileSection({
  id: _id,
  label,
  count,
  totalCount,
  collapsed,
  onToggle,
  children,
  headerRight,
  warn,
}: {
  id: string
  label: string
  count?: number
  totalCount?: number
  collapsed: boolean
  onToggle: () => void
  children: React.ReactNode
  headerRight?: React.ReactNode
  warn?: boolean
}) {
  return (
    <div className="panel overflow-hidden">
      <div className="flex items-center gap-2 px-3 py-2.5 hover:bg-surface-overlay/30 transition-colors">
        <button
          className="flex items-center gap-2 flex-1 text-left min-w-0"
          onClick={onToggle}
          aria-expanded={!collapsed}
        >
          {collapsed ? (
            <ChevronRight size={13} className="text-gray-500 flex-none" aria-hidden />
          ) : (
            <ChevronDown size={13} className="text-gray-400 flex-none" aria-hidden />
          )}
          <span className={`text-xs font-semibold ${warn ? 'text-warning' : 'text-gray-200'}`}>{label}</span>
          {count !== undefined && (
            <span className={`ml-1 text-2xs px-1.5 py-0.5 rounded-full ${warn && count > 0 ? 'bg-warning/15 text-warning' : 'bg-surface-overlay text-gray-500'}`}>
              {totalCount !== undefined ? `${count}/${totalCount}` : count}
            </span>
          )}
        </button>
        {headerRight && !collapsed && (
          <div className="flex-none">{headerRight}</div>
        )}
      </div>
      {!collapsed && (
        <div className="px-3 pb-3">
          {children}
        </div>
      )}
    </div>
  )
}

// ─── Type breakdown strip ────────────────────────────────────────────────────

const TYPE_META: Record<string, { label: string; color: string; Icon: React.ElementType }> = {
  integer: { label: 'Integer', color: 'text-info bg-info/10', Icon: Hash },
  float:   { label: 'Float',   color: 'text-info bg-info/10', Icon: Hash },
  string:  { label: 'String',  color: 'text-brand bg-brand/10', Icon: Type },
  date:    { label: 'Date',    color: 'text-warning bg-warning/10', Icon: Calendar },
  boolean: { label: 'Boolean', color: 'text-success bg-success/10', Icon: ToggleLeft },
  unknown: { label: 'Unknown', color: 'text-gray-400 bg-surface-border', Icon: HelpCircle },
}

function TypeBreakdown({
  profiles,
  activeType,
  onTypeClick,
  compact: _compact,
}: {
  profiles: ColumnProfile[]
  activeType?: string | null
  onTypeClick?: (type: string) => void
  compact?: boolean
}) {
  const counts: Record<string, number> = {}
  for (const c of profiles) {
    counts[c.inferredType] = (counts[c.inferredType] ?? 0) + 1
  }
  const entries = Object.entries(counts)
  if (entries.length === 0) return null
  return (
    <div className="flex flex-wrap gap-1.5">
      {entries.map(([type, count]) => {
        const meta = TYPE_META[type] ?? TYPE_META.unknown
        const Icon = meta.Icon
        const isActive = activeType === type
        return (
          <button
            key={type}
            onClick={() => onTypeClick?.(type)}
            title={`Filter by ${meta.label}`}
            className={clsx(
              'inline-flex items-center gap-1.5 px-2 py-0.5 rounded-full text-2xs font-medium transition-all',
              meta.color,
              isActive && 'ring-1 ring-current',
              activeType && !isActive && 'opacity-40',
              onTypeClick && 'cursor-pointer hover:opacity-100',
            )}
          >
            <Icon size={10} aria-hidden />
            {count} {meta.label}{count !== 1 ? 's' : ''}
          </button>
        )
      })}
    </div>
  )
}

function StatCard({ label, value, warn, delay }: { label: string; value: string; warn?: boolean; delay: number }) {
  return (
    <div className="panel p-3 stream-card" style={{ animationDelay: `${delay * 0.06}s` }}>
      <p className="text-2xs text-gray-500 uppercase tracking-wide mb-1">{label}</p>
      <p className={`text-sm font-semibold ${warn ? 'text-warning' : 'text-gray-100'}`}>{value}</p>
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

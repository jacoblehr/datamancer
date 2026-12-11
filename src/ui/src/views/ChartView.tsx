import { useEffect, useState, useMemo } from 'react'
import {
  BarChart,
  Bar,
  Cell,
  XAxis,
  YAxis,
  Tooltip,
  ResponsiveContainer,
  AreaChart,
  Area,
  CartesianGrid,
  ReferenceLine,
  ScatterChart,
  Scatter,
  ZAxis,
  LabelList,
} from 'recharts'
import {
  BarChart3,
  Hash,
  Type,
  Calendar,
  ToggleLeft,
  HelpCircle,
  AlertTriangle,
  Fingerprint,
  Maximize2,
  Minimize2,
  Search,
  ChevronDown,
  ChevronRight,
  X,
} from 'lucide-react'
import { useDatasetStore } from '../store/datasetStore'
import type { ColumnProfile } from '../types'

const TOOLTIP_STYLE = {
  contentStyle: { backgroundColor: '#1a1d27', border: '1px solid #2e3147', fontSize: 11, borderRadius: 6 },
  labelStyle: { color: '#9ca3af' },
  itemStyle: { color: '#5eead4' },
}

const TYPE_META: Record<string, { label: string; color: string; Icon: React.ElementType }> = {
  integer: { label: 'Integer', color: 'text-info bg-info/10', Icon: Hash },
  float:   { label: 'Float',   color: 'text-info bg-info/10', Icon: Hash },
  string:  { label: 'String',  color: 'text-brand bg-brand/10', Icon: Type },
  date:    { label: 'Date',    color: 'text-warning bg-warning/10', Icon: Calendar },
  boolean: { label: 'Boolean', color: 'text-success bg-success/10', Icon: ToggleLeft },
  unknown: { label: 'Unknown', color: 'text-gray-400 bg-surface-border', Icon: HelpCircle },
}

const TYPE_FILTER_OPTIONS = [
  { value: 'all',     label: 'All' },
  { value: 'numeric', label: 'Numeric' },
  { value: 'string',  label: 'String' },
  { value: 'date',    label: 'Date' },
  { value: 'boolean', label: 'Boolean' },
]

type SectionId = 'overview' | 'numeric' | 'boolean' | 'categorical' | 'date' | 'string_length' | 'missingness' | 'patterns' | 'cardinality'

const SECTION_STORAGE_KEY = 'chart-view-collapsed-sections'

function loadCollapsed(): Set<SectionId> {
  try {
    const raw = localStorage.getItem(SECTION_STORAGE_KEY)
    return raw ? new Set(JSON.parse(raw) as SectionId[]) : new Set()
  } catch { return new Set() }
}

function saveCollapsed(s: Set<SectionId>) {
  try { localStorage.setItem(SECTION_STORAGE_KEY, JSON.stringify([...s])) } catch {
    // Keep the in-memory preference when storage is unavailable.
    return
  }
}

interface Props {
  datasetId: string
}

export function ChartView({ datasetId }: Props) {
  const { profiles, datasets, profileDataset } = useDatasetStore()
  const profile = profiles[datasetId]
  const dataset = datasets[datasetId]

  const [searchQuery, setSearchQuery] = useState('')
  const [typeFilter, setTypeFilter] = useState('all')
  const [sortBy, setSortBy] = useState<'name' | 'nullRate' | 'uniqueRate'>('name')
  const [expandedChart, setExpandedChart] = useState<string | null>(null)
  const [collapsed, setCollapsed] = useState<Set<SectionId>>(loadCollapsed)

  const [profileError, setProfileError] = useState<string | null>(null)
  useEffect(() => {
    if (!datasetId || profile) return
    setProfileError(null)
    profileDataset(datasetId).catch((err: unknown) => setProfileError(err instanceof Error ? err.message : String(err)))
  }, [datasetId, profile, profileDataset])

  const allCols = useMemo(() => profile?.columnProfiles ?? [], [profile])

  const filteredCols = useMemo(() => {
    let result = [...allCols]
    if (searchQuery.trim()) {
      const q = searchQuery.toLowerCase()
      result = result.filter((c) => c.name.toLowerCase().includes(q))
    }
    if (typeFilter !== 'all') {
      result = result.filter((c) => {
        if (typeFilter === 'numeric') return c.inferredType === 'integer' || c.inferredType === 'float'
        return c.inferredType === typeFilter
      })
    }
    if (sortBy === 'nullRate') result.sort((a, b) => b.nullRate - a.nullRate)
    else if (sortBy === 'uniqueRate') result.sort((a, b) => b.uniqueRate - a.uniqueRate)
    else result.sort((a, b) => a.name.localeCompare(b.name))
    return result
  }, [allCols, searchQuery, typeFilter, sortBy])

  const toggleSection = (id: SectionId) => {
    setCollapsed((prev) => {
      const next = new Set(prev)
      if (next.has(id)) next.delete(id); else next.add(id)
      saveCollapsed(next)
      return next
    })
  }
  const isCollapsed = (id: SectionId) => collapsed.has(id)

  if (!profile) {
    return (
      <div className="flex items-center justify-center h-full text-gray-400 text-sm" role={profileError ? 'alert' : 'status'}>
        {profileError ? `Could not profile this data: ${profileError}` : 'Profiling the data for charts…'}
      </div>
    )
  }

  const cols = allCols
  const chartableCols = cols.filter((c) => c.distribution && c.distribution.length > 0)

  // Type breakdown counts
  const typeCounts: Record<string, number> = {}
  for (const c of cols) {
    typeCounts[c.inferredType] = (typeCounts[c.inferredType] ?? 0) + 1
  }

  const totalRows = dataset?.rowCount ?? 0
  const issueCount = profile.issues.length

  const numericCols = filteredCols.filter(
    (c) => (c.inferredType === 'integer' || c.inferredType === 'float') && c.distribution && c.distribution.length > 0
  )
  const categoricalCols = filteredCols.filter(
    (c) => c.inferredType === 'string' && c.distribution && c.distribution.length > 0
  )
  const dateCols = filteredCols.filter((c) => c.inferredType === 'date')
  const booleanCols = filteredCols.filter((c) => c.inferredType === 'boolean' && c.distribution && c.distribution.length > 0)
  const stringCols = filteredCols.filter((c) => c.inferredType === 'string' && c.stringLengthStats)
  const hasAnyNull = filteredCols.some((c) => c.nullRate > 0)

  const toggleExpand = (name: string) => setExpandedChart((prev) => (prev === name ? null : name))
  const isExpanded = (name: string) => expandedChart === name

  if (chartableCols.length === 0) {
    return (
      <div className="flex h-full flex-col items-center justify-center text-gray-500 text-sm">
        <BarChart3 size={30} className="mb-3 text-gray-500" aria-hidden />
        <p className="font-medium text-gray-400">No distribution data available</p>
        <p className="mt-1 text-xs text-gray-400">Choose an earlier step or a dataset with rows to chart.</p>
      </div>
    )
  }

  const isFiltered = searchQuery.trim() !== '' || typeFilter !== 'all'
  const hasNoResults = filteredCols.length === 0 && isFiltered

  return (
    <div className="h-full overflow-y-auto p-4 space-y-3">
      {/* ── Dataset overview card ── */}
      <CollapsibleSection
        id="overview"
        label="Dataset Overview"
        icon={<BarChart3 size={13} className="text-brand" aria-hidden />}
        collapsed={isCollapsed('overview')}
        onToggle={() => toggleSection('overview')}
      >
        <div className="flex flex-wrap gap-4 mb-4">
          <Stat label="Rows" value={totalRows > 0 ? totalRows.toLocaleString() : '—'} />
          <Stat label="Columns" value={cols.length} />
          <Stat label="Issues" value={issueCount} highlight={issueCount > 0} />
          {profile.duplicateRows > 0 && (
            <Stat label="Duplicate rows" value={profile.duplicateRows.toLocaleString()} highlight />
          )}
          {profile.candidateKeys && profile.candidateKeys.length > 0 && (
            <Stat label="Candidate keys" value={profile.candidateKeys.join(', ')} />
          )}
        </div>
        <div className="flex flex-wrap gap-2">
          {Object.entries(typeCounts).map(([type, count]) => {
            const meta = TYPE_META[type] ?? TYPE_META.unknown
            const Icon = meta.Icon
            return (
              <span key={type} className={`inline-flex items-center gap-1.5 px-2 py-0.5 rounded-full text-2xs font-medium ${meta.color}`}>
                <Icon size={10} aria-hidden />
                {count} {meta.label}
              </span>
            )
          })}
        </div>
      </CollapsibleSection>

      {/* ── Filter toolbar ── */}
      <div className="panel p-2.5 flex flex-wrap items-center gap-2">
        {/* Search */}
        <div className="relative flex-1 min-w-36">
          <Search size={12} className="absolute left-2.5 top-1/2 -translate-y-1/2 text-gray-500 pointer-events-none" aria-hidden />
          <input
            type="text"
            placeholder="Filter columns…"
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            className="w-full pl-7 pr-7 py-1.5 text-xs bg-surface border border-surface-border rounded text-gray-200 placeholder-gray-600 focus:outline-none focus:border-brand/60 focus:ring-1 focus:ring-brand/30"
          />
          {searchQuery && (
            <button
              onClick={() => setSearchQuery('')}
              className="absolute right-2 top-1/2 -translate-y-1/2 text-gray-500 hover:text-gray-300 transition-colors"
              aria-label="Clear search"
            >
              <X size={11} aria-hidden />
            </button>
          )}
        </div>
        {/* Type pills */}
        <div className="flex gap-1">
          {TYPE_FILTER_OPTIONS.map((opt) => {
            const count = opt.value === 'all'
              ? allCols.length
              : opt.value === 'numeric'
                ? (typeCounts.integer ?? 0) + (typeCounts.float ?? 0)
                : (typeCounts[opt.value] ?? 0)
            const active = typeFilter === opt.value
            return (
              <button
                key={opt.value}
                onClick={() => setTypeFilter(opt.value)}
                className={`inline-flex items-center gap-1 px-2.5 py-1 text-2xs rounded font-medium transition-colors ${
                  active
                    ? 'bg-brand/20 text-brand border border-brand/50 shadow-inner'
                    : 'text-gray-400 hover:text-gray-200 border border-transparent hover:border-surface-border hover:bg-surface-overlay'
                }`}
              >
                {opt.label}
                {opt.value !== 'all' && count > 0 && (
                  <span className={`rounded-full px-1 text-2xs ${active ? 'bg-brand/30 text-brand' : 'bg-surface-overlay text-gray-500'}`}>
                    {count}
                  </span>
                )}
              </button>
            )
          })}
        </div>
        {/* Sort */}
        <select
          value={sortBy}
          onChange={(e) => setSortBy(e.target.value as typeof sortBy)}
          className="text-2xs bg-surface border border-surface-border rounded px-2 py-1.5 text-gray-400 focus:outline-none focus:border-brand/60 cursor-pointer"
        >
          <option value="name">Name A–Z</option>
          <option value="nullRate">Null rate ↓</option>
          <option value="uniqueRate">Uniqueness ↓</option>
        </select>
        {/* Clear all */}
        {isFiltered && (
          <button
            onClick={() => { setSearchQuery(''); setTypeFilter('all') }}
            className="inline-flex items-center gap-1 px-2 py-1 text-2xs rounded text-warning hover:text-warning/80 border border-warning/30 hover:border-warning/50 bg-warning/5 transition-colors"
          >
            <X size={10} aria-hidden />
            Clear
          </button>
        )}
      </div>

      {hasNoResults ? (
        <div className="flex flex-col items-center justify-center py-16 text-gray-500 text-sm gap-2">
          <BarChart3 size={28} className="text-gray-500" aria-hidden />
          <span className="font-medium text-gray-400">No columns match the current filter</span>
          <button
            onClick={() => { setSearchQuery(''); setTypeFilter('all') }}
            className="mt-1 text-xs text-brand hover:underline"
          >
            Clear filters
          </button>
        </div>
      ) : (
        <div className="space-y-3">
          {/* ── Numeric histograms ── */}
          {numericCols.length > 0 && (
            <CollapsibleSection
              id="numeric"
              label="Numeric"
              count={numericCols.length}
              icon={<Hash size={13} className="text-info" aria-hidden />}
              collapsed={isCollapsed('numeric')}
              onToggle={() => toggleSection('numeric')}
            >
              <div className="grid grid-cols-1 gap-3 xl:grid-cols-2">
                {numericCols.map((col) => (
                  <div key={col.name} className={isExpanded(col.name) ? 'xl:col-span-2' : ''}>
                    <NumericHistogram col={col} isExpanded={isExpanded(col.name)} onToggleExpand={() => toggleExpand(col.name)} />
                  </div>
                ))}
              </div>
            </CollapsibleSection>
          )}

          {/* ── Boolean charts ── */}
          {booleanCols.length > 0 && (
            <CollapsibleSection
              id="boolean"
              label="Boolean"
              count={booleanCols.length}
              icon={<ToggleLeft size={13} className="text-success" aria-hidden />}
              collapsed={isCollapsed('boolean')}
              onToggle={() => toggleSection('boolean')}
            >
              <div className="grid grid-cols-1 gap-3 xl:grid-cols-2">
                {booleanCols.map((col) => (
                  <div key={col.name} className={isExpanded(col.name) ? 'xl:col-span-2' : ''}>
                    <BooleanChart col={col} isExpanded={isExpanded(col.name)} onToggleExpand={() => toggleExpand(col.name)} />
                  </div>
                ))}
              </div>
            </CollapsibleSection>
          )}

          {/* ── Categorical horizontal bar charts ── */}
          {categoricalCols.length > 0 && (
            <CollapsibleSection
              id="categorical"
              label="Categorical"
              count={categoricalCols.length}
              icon={<Type size={13} className="text-brand" aria-hidden />}
              collapsed={isCollapsed('categorical')}
              onToggle={() => toggleSection('categorical')}
            >
              <div className="grid grid-cols-1 gap-3 xl:grid-cols-2">
                {categoricalCols.map((col) => (
                  <div key={col.name} className={isExpanded(col.name) ? 'xl:col-span-2' : ''}>
                    <CategoricalChart col={col} isExpanded={isExpanded(col.name)} onToggleExpand={() => toggleExpand(col.name)} />
                  </div>
                ))}
              </div>
            </CollapsibleSection>
          )}

          {/* ── Date timeline charts ── */}
          {dateCols.length > 0 && (
            <CollapsibleSection
              id="date"
              label="Date"
              count={dateCols.length}
              icon={<Calendar size={13} className="text-warning" aria-hidden />}
              collapsed={isCollapsed('date')}
              onToggle={() => toggleSection('date')}
            >
              <div className="grid grid-cols-1 gap-3 xl:grid-cols-2">
                {dateCols.map((col) => (
                  <div key={col.name} className={isExpanded(col.name) ? 'xl:col-span-2' : ''}>
                    <DateAreaChart col={col} isExpanded={isExpanded(col.name)} onToggleExpand={() => toggleExpand(col.name)} />
                  </div>
                ))}
              </div>
            </CollapsibleSection>
          )}

          {/* ── String length distribution ── */}
          {stringCols.length > 0 && (
            <CollapsibleSection
              id="string_length"
              label="String Length"
              count={stringCols.length}
              icon={<Type size={13} className="text-brand/60" aria-hidden />}
              collapsed={isCollapsed('string_length')}
              onToggle={() => toggleSection('string_length')}
            >
              <div className="grid grid-cols-1 gap-3 xl:grid-cols-2">
                {stringCols.map((col) => (
                  <div key={`len-${col.name}`} className={isExpanded(col.name) ? 'xl:col-span-2' : ''}>
                    <StringLengthChart col={col} isExpanded={isExpanded(col.name)} onToggleExpand={() => toggleExpand(col.name)} />
                  </div>
                ))}
              </div>
            </CollapsibleSection>
          )}

          {/* ── Missingness ── */}
          {hasAnyNull && (
            <CollapsibleSection
              id="missingness"
              label="Missingness"
              icon={<AlertTriangle size={13} className="text-warning" aria-hidden />}
              collapsed={isCollapsed('missingness')}
              onToggle={() => toggleSection('missingness')}
            >
              <MissingnessChart columns={filteredCols} />
            </CollapsibleSection>
          )}

          {/* ── Patterns detected ── */}
          {filteredCols.some((c) => c.patterns && c.patterns.length > 0) && (
            <CollapsibleSection
              id="patterns"
              label="Detected Patterns"
              icon={<Fingerprint size={13} className="text-brand" aria-hidden />}
              collapsed={isCollapsed('patterns')}
              onToggle={() => toggleSection('patterns')}
            >
              <PatternsCoverageChart columns={filteredCols} />
            </CollapsibleSection>
          )}

          {/* ── Cardinality scatter ── */}
          {filteredCols.length >= 3 && (
            <CollapsibleSection
              id="cardinality"
              label="Cardinality vs Missingness"
              icon={<BarChart3 size={13} className="text-gray-400" aria-hidden />}
              collapsed={isCollapsed('cardinality')}
              onToggle={() => toggleSection('cardinality')}
            >
              <CardinalityScatter columns={filteredCols} />
            </CollapsibleSection>
          )}
        </div>
      )}
    </div>
  )
}

// ─── CollapsibleSection ────────────────────────────────────────────────────

function CollapsibleSection({
  id: _id,
  label,
  count,
  icon,
  collapsed,
  onToggle,
  children,
}: {
  id: SectionId
  label: string
  count?: number
  icon?: React.ReactNode
  collapsed: boolean
  onToggle: () => void
  children: React.ReactNode
}) {
  return (
    <div className="panel overflow-hidden">
      <button
        className="w-full flex items-center gap-2 px-3 py-2.5 text-left hover:bg-surface-overlay/40 transition-colors"
        onClick={onToggle}
        aria-expanded={!collapsed}
      >
        {collapsed ? (
          <ChevronRight size={13} className="text-gray-500 flex-none" aria-hidden />
        ) : (
          <ChevronDown size={13} className="text-gray-400 flex-none" aria-hidden />
        )}
        {icon}
        <span className="text-xs font-semibold text-gray-200">{label}</span>
        {count !== undefined && (
          <span className="ml-1 text-2xs text-gray-500 bg-surface-overlay px-1.5 py-0.5 rounded-full">{count}</span>
        )}
      </button>
      {!collapsed && (
        <div className="px-3 pb-3">
          {children}
        </div>
      )}
    </div>
  )
}

// ─── Stat helper ─────────────────────────────────────────────────────────────

function Stat({ label, value, highlight = false }: { label: string; value: string | number; highlight?: boolean }) {
  return (
    <div className="flex flex-col">
      <span className="text-2xs text-gray-500 uppercase tracking-wide">{label}</span>
      <span className={`text-sm font-semibold ${highlight ? 'text-warning' : 'text-gray-100'}`}>{value}</span>
    </div>
  )
}

// ─── Chart components ────────────────────────────────────────────────────────

function ChartCard({
  col,
  children,
  extra,
  isExpanded,
  onToggleExpand,
}: {
  col: ColumnProfile
  children: React.ReactNode
  extra?: React.ReactNode
  isExpanded?: boolean
  onToggleExpand?: () => void
}) {
  const meta = TYPE_META[col.inferredType] ?? TYPE_META.unknown
  const Icon = meta.Icon
  return (
    <div className="panel p-4 h-full">
      <div className="flex items-center gap-2 mb-3">
        <Icon size={12} className={meta.color.split(' ')[0]} aria-hidden />
        <span className="font-mono text-xs text-gray-200 truncate">{col.name}</span>
        <span className="badge bg-surface-overlay text-gray-400 text-2xs ml-auto shrink-0">{col.inferredType}</span>
        {onToggleExpand && (
          <button
            onClick={onToggleExpand}
            title={isExpanded ? 'Collapse' : 'Expand to full width'}
            className="ml-1 p-0.5 rounded text-gray-500 hover:text-gray-300 hover:bg-surface-overlay transition-colors shrink-0"
          >
            {isExpanded ? <Minimize2 size={11} aria-hidden /> : <Maximize2 size={11} aria-hidden />}
          </button>
        )}
      </div>
      {extra && <div className="mb-3">{extra}</div>}
      {children}
    </div>
  )
}

function NumericHistogram({
  col,
  isExpanded,
  onToggleExpand,
}: {
  col: ColumnProfile
  isExpanded?: boolean
  onToggleExpand?: () => void
}) {
  const data = (col.distribution ?? []).map((b) => ({ name: b.label, count: b.count }))
  const maxCount = Math.max(...data.map((d) => d.count), 1)
  const hasBoxPlot = col.q1 !== undefined && col.q3 !== undefined && col.p5 !== undefined && col.p95 !== undefined
  // Pearson's second skewness coefficient: 3*(mean - median) / stdDev
  const skewness =
    col.mean !== undefined && col.median !== undefined && col.stdDev !== undefined && col.stdDev > 0
      ? (3 * (col.mean - col.median)) / col.stdDev
      : undefined
  const chartHeight = isExpanded ? 220 : 160
  return (
    <ChartCard
      col={col}
      isExpanded={isExpanded}
      onToggleExpand={onToggleExpand}
      extra={
        <div className="space-y-2">
          <div className="flex flex-wrap items-center gap-3 text-2xs text-gray-500">
            {col.mean !== undefined && <span>Mean <span className="text-brand font-mono">{col.mean.toFixed(3)}</span></span>}
            {col.median !== undefined && <span>Median <span className="text-info font-mono">{col.median.toFixed(3)}</span></span>}
            {col.stdDev !== undefined && <span>StdDev <span className="text-gray-300 font-mono">{col.stdDev.toFixed(3)}</span></span>}
            {skewness !== undefined && Math.abs(skewness) > 0.5 && (
              <span className={`px-1.5 py-0.5 rounded font-medium ${skewness > 0 ? 'bg-warning/10 text-warning' : 'bg-info/10 text-info'}`}>
                {skewness > 0 ? '▶ right-skewed' : '◀ left-skewed'}
              </span>
            )}
          </div>
          {hasBoxPlot && <BoxPlotStrip col={col} />}
        </div>
      }
    >
      <ResponsiveContainer width="100%" height={chartHeight}>
        <BarChart data={data} margin={{ top: 4, right: 8, bottom: 4, left: 0 }}>
          <CartesianGrid strokeDasharray="3 3" stroke="#1e2130" vertical={false} />
          <XAxis dataKey="name" tick={{ fontSize: 9, fill: '#6b7280' }} interval="preserveStartEnd" />
          <YAxis tick={{ fontSize: 10, fill: '#6b7280' }} width={32} />
          <Tooltip {...TOOLTIP_STYLE} />
          <Bar dataKey="count" radius={[2, 2, 0, 0]}>
            {data.map((entry, idx) => (
              <Cell
                key={idx}
                fill="#2dd4bf"
                fillOpacity={0.35 + 0.6 * (entry.count / maxCount)}
              />
            ))}
          </Bar>
          {col.mean !== undefined && (
            <ReferenceLine
              x={col.mean.toFixed(2)}
              stroke="#2dd4bf"
              strokeDasharray="4 2"
              strokeWidth={1.5}
              label={{ value: 'μ', position: 'top', fill: '#2dd4bf', fontSize: 10 }}
            />
          )}
          {col.median !== undefined && (
            <ReferenceLine
              x={col.median.toFixed(2)}
              stroke="#38bdf8"
              strokeDasharray="4 2"
              strokeWidth={1.5}
              label={{ value: 'M', position: 'top', fill: '#38bdf8', fontSize: 10 }}
            />
          )}
        </BarChart>
      </ResponsiveContainer>
    </ChartCard>
  )
}

function CategoricalChart({
  col,
  isExpanded,
  onToggleExpand,
}: {
  col: ColumnProfile
  isExpanded?: boolean
  onToggleExpand?: () => void
}) {
  const MAX_ITEMS = isExpanded ? 25 : 15
  const allBins = col.distribution ?? []
  const total = allBins.reduce((s, b) => s + b.count, 0)
  const data = allBins
    .slice(0, MAX_ITEMS)
    .map((b) => ({
      name: b.label.length > (isExpanded ? 28 : 18) ? b.label.slice(0, isExpanded ? 26 : 16) + '…' : b.label,
      count: b.count,
      pct: total > 0 ? parseFloat(((b.count / total) * 100).toFixed(1)) : 0,
    }))
    .reverse()

  return (
    <ChartCard col={col} isExpanded={isExpanded} onToggleExpand={onToggleExpand}>
      {allBins.length > MAX_ITEMS && (
        <p className="text-2xs text-gray-500 mb-2">Top {MAX_ITEMS} of {allBins.length} values</p>
      )}
      <ResponsiveContainer width="100%" height={Math.max(120, data.length * 22)}>
        <BarChart layout="vertical" data={data} margin={{ top: 4, right: 52, bottom: 4, left: 0 }}>
          <XAxis type="number" tick={{ fontSize: 9, fill: '#6b7280' }} />
          <YAxis type="category" dataKey="name" tick={{ fontSize: 9, fill: '#9ca3af' }} width={isExpanded ? 160 : 110} />
          <Tooltip
            {...TOOLTIP_STYLE}
            formatter={(value: number, _name: string, item: { payload?: { pct?: number } }) => [
              `${Number(value).toLocaleString()} (${item.payload?.pct?.toFixed(1) ?? 0}%)`,
              'Count',
            ]}
          />
          <Bar dataKey="count" fill="#2dd4bf" radius={[0, 2, 2, 0]} fillOpacity={0.85}>
            <LabelList
              dataKey="pct"
              position="right"
              formatter={(v: string | number) => `${v}%`}
              style={{ fill: '#6b7280', fontSize: 9 }}
            />
          </Bar>
        </BarChart>
      </ResponsiveContainer>
    </ChartCard>
  )
}

function DateAreaChart({
  col,
  isExpanded,
  onToggleExpand,
}: {
  col: ColumnProfile
  isExpanded?: boolean
  onToggleExpand?: () => void
}) {
  const data = (col.distribution ?? []).map((b) => ({ name: b.label, count: b.count }))
  const chartHeight = isExpanded ? 240 : 180

  // Determine granularity from label format
  const granularity: 'day' | 'month' | 'year' = (() => {
    const first = data[0]?.name ?? ''
    if (/^\d{4}$/.test(first)) return 'year'
    if (/^\d{4}-\d{2}$/.test(first)) return 'month'
    return 'day'
  })()

  // Date range from min/max
  const dateMin = col.min != null ? String(col.min) : data[0]?.name
  const dateMax = col.max != null ? String(col.max) : data[data.length - 1]?.name

  // Smart x-axis tick formatting
  const formatTick = (label: string) => {
    if (granularity === 'year') return label
    if (granularity === 'month') {
      const [y, m] = label.split('-')
      const d = new Date(Number(y), Number(m) - 1, 1)
      return d.toLocaleDateString('en', { month: 'short', year: '2-digit' })
    }
    // day: show MMM D
    const d = new Date(label + 'T00:00:00')
    return isNaN(d.getTime()) ? label : d.toLocaleDateString('en', { month: 'short', day: 'numeric' })
  }

  // Summary stats
  const peak = data.reduce((best, d) => (d.count > best.count ? d : best), data[0] ?? { name: '', count: 0 })

  const extra = (
    <div className="space-y-1.5">
      <div className="flex flex-wrap items-center gap-3 text-2xs text-gray-500">
        {dateMin && (
          <span>From <span className="text-gray-300 font-mono">{dateMin}</span></span>
        )}
        {dateMax && (
          <span>To <span className="text-gray-300 font-mono">{dateMax}</span></span>
        )}
        {data.length > 0 && (
          <span>{data.length.toLocaleString()} <span className="text-gray-500">{granularity === 'year' ? 'years' : granularity === 'month' ? 'months' : 'days'}</span></span>
        )}
        {peak.count > 0 && (
          <span>Peak <span className="text-warning font-mono">{peak.name}</span> ({peak.count.toLocaleString()})</span>
        )}
      </div>
    </div>
  )

  return (
    <ChartCard col={col} isExpanded={isExpanded} onToggleExpand={onToggleExpand} extra={extra}>
      {data.length === 0 ? (
        <div className="flex items-center justify-center text-2xs text-gray-500 py-8">
          No date distribution — re-profile after parsing dates
        </div>
      ) : (
        <ResponsiveContainer width="100%" height={chartHeight}>
          <AreaChart data={data} margin={{ top: 4, right: 8, bottom: 20, left: 0 }}>
            <defs>
              <linearGradient id={`grad-${col.name}`} x1="0" y1="0" x2="0" y2="1">
                <stop offset="5%" stopColor="#f59e0b" stopOpacity={0.35} />
                <stop offset="95%" stopColor="#f59e0b" stopOpacity={0} />
              </linearGradient>
            </defs>
            <CartesianGrid strokeDasharray="3 3" stroke="#1e2130" vertical={false} />
            <XAxis
              dataKey="name"
              tickFormatter={formatTick}
              tick={{ fontSize: 9, fill: '#6b7280' }}
              interval="preserveStartEnd"
              angle={granularity === 'day' && data.length > 20 ? -35 : 0}
              textAnchor={granularity === 'day' && data.length > 20 ? 'end' : 'middle'}
              height={granularity === 'day' && data.length > 20 ? 38 : 20}
            />
            <YAxis tick={{ fontSize: 10, fill: '#6b7280' }} width={32} />
            <Tooltip
              {...TOOLTIP_STYLE}
              formatter={(value: number) => [value.toLocaleString(), 'Count']}
              labelFormatter={(label: string) => formatTick(String(label))}
            />
            <Area
              type="monotone"
              dataKey="count"
              stroke="#f59e0b"
              strokeWidth={2}
              fill={`url(#grad-${col.name})`}
              dot={data.length <= 30 ? { r: 2, fill: '#f59e0b', strokeWidth: 0 } : false}
            />
          </AreaChart>
        </ResponsiveContainer>
      )}
    </ChartCard>
  )
}

function StringLengthChart({
  col,
  isExpanded,
  onToggleExpand,
}: {
  col: ColumnProfile
  isExpanded?: boolean
  onToggleExpand?: () => void
}) {
  const s = col.stringLengthStats!
  const data = [
    { name: 'Min', value: s.min },
    { name: 'P50', value: s.p50 },
    { name: 'Avg', value: Math.round(s.avg) },
    { name: 'Max', value: s.max },
  ]
  return (
    <ChartCard
      col={col}
      isExpanded={isExpanded}
      onToggleExpand={onToggleExpand}
      extra={
        <p className="text-2xs text-gray-500">
          String length — min <span className="text-gray-300 font-mono">{s.min}</span>
          {' · '}median <span className="text-gray-300 font-mono">{s.p50}</span>
          {' · '}avg <span className="text-gray-300 font-mono">{s.avg.toFixed(1)}</span>
          {' · '}max <span className="text-gray-300 font-mono">{s.max}</span>
        </p>
      }
    >
      <ResponsiveContainer width="100%" height={100}>
        <BarChart data={data} margin={{ top: 4, right: 8, bottom: 4, left: 0 }}>
          <XAxis dataKey="name" tick={{ fontSize: 10, fill: '#6b7280' }} />
          <YAxis tick={{ fontSize: 10, fill: '#6b7280' }} width={32} />
          <Tooltip {...TOOLTIP_STYLE} />
          <Bar dataKey="value" fill="#818cf8" radius={[3, 3, 0, 0]} fillOpacity={0.8}>
            <LabelList dataKey="value" position="top" style={{ fill: '#9ca3af', fontSize: 9 }} />
          </Bar>
        </BarChart>
      </ResponsiveContainer>
    </ChartCard>
  )
}

function MissingnessChart({ columns }: { columns: ColumnProfile[] }) {
  const sorted = [...columns]
    .filter((c) => c.nullRate > 0)
    .sort((a, b) => b.nullRate - a.nullRate)
    .slice(0, 20)
  if (sorted.length === 0) return null

  return (
    <div className="space-y-2">
      <p className="text-2xs text-gray-500">Null rate per column (top 20)</p>
      {sorted.map((col) => (
        <div key={col.name} className="flex items-center gap-3">
          <span className="font-mono text-xs text-gray-400 w-36 truncate">{col.name}</span>
          <div className="flex-1 h-2.5 bg-surface-border rounded-full overflow-hidden">
            <div
              className={`h-full rounded-full transition-all duration-500 ${
                col.nullRate > 0.5 ? 'bg-danger' : col.nullRate > 0.2 ? 'bg-warning' : 'bg-success'
              }`}
              style={{ width: `${(col.nullRate * 100).toFixed(1)}%` }}
            />
          </div>
          <span className="text-xs text-gray-500 w-12 text-right tabular-nums">
            {(col.nullRate * 100).toFixed(1)}%
          </span>
        </div>
      ))}
    </div>
  )
}

function CardinalityScatter({ columns }: { columns: ColumnProfile[] }) {
  const data = columns.map((c) => ({
    name: c.name,
    x: Math.round(c.uniqueRate * 100),
    y: Math.round(c.nullRate * 100),
    z: 1,
  }))
  return (
    <div>
      <p className="text-2xs text-gray-500 mb-3">Each point is a column — x: unique %, y: null %</p>
      <ResponsiveContainer width="100%" height={180}>
        <ScatterChart margin={{ top: 4, right: 8, bottom: 20, left: 0 }}>
          <CartesianGrid strokeDasharray="3 3" stroke="#1e2130" />
          <XAxis
            type="number"
            dataKey="x"
            name="Unique %"
            unit="%"
            tick={{ fontSize: 10, fill: '#6b7280' }}
            label={{ value: 'Unique %', position: 'insideBottom', offset: -10, fill: '#4b5563', fontSize: 10 }}
          />
          <YAxis
            type="number"
            dataKey="y"
            name="Null %"
            unit="%"
            tick={{ fontSize: 10, fill: '#6b7280' }}
            width={36}
          />
          <ZAxis type="number" dataKey="z" range={[40, 40]} />
          <Tooltip
            cursor={{ strokeDasharray: '3 3', stroke: '#374151' }}
            content={({ payload }) => {
              if (!payload?.length) return null
              const d = payload[0].payload as { name: string; x: number; y: number }
              return (
                <div style={{ backgroundColor: '#1a1d27', border: '1px solid #2e3147', borderRadius: 6, padding: '6px 10px', fontSize: 11 }}>
                  <p className="text-gray-200 font-mono">{d.name}</p>
                  <p className="text-gray-400">Unique: <span className="text-brand">{d.x}%</span></p>
                  <p className="text-gray-400">Null: <span className="text-warning">{d.y}%</span></p>
                </div>
              )
            }}
          />
          <Scatter data={data} fill="#2dd4bf" fillOpacity={0.7} />
        </ScatterChart>
      </ResponsiveContainer>
    </div>
  )
}

// ─── Box plot strip for numeric columns ───────────────────────────────────────

function BoxPlotStrip({ col }: { col: ColumnProfile }) {
  const p5 = col.p5!, q1 = col.q1!, med = col.median!, q3 = col.q3!, p95 = col.p95!
  const range = p95 - p5
  if (range <= 0) return null
  const pct = (v: number) => `${Math.max(0, Math.min(100, ((v - p5) / range) * 100)).toFixed(2)}%`
  return (
    <div>
      <p className="text-2xs text-gray-500 mb-1.5">IQR box plot</p>
      <div className="relative h-5 flex items-center">
        {/* Whisker line */}
        <div className="absolute inset-y-0 left-0 right-0 flex items-center">
          <div className="h-px w-full bg-surface-border" />
        </div>
        {/* IQR box */}
        <div
          className="absolute h-full rounded border border-brand/50 bg-brand/15"
          style={{ left: pct(q1), width: `calc(${pct(q3)} - ${pct(q1)})` }}
        />
        {/* Median line */}
        <div className="absolute h-full w-0.5 bg-brand" style={{ left: pct(med) }} />
        {/* End-caps */}
        <div className="absolute h-3/5 w-px bg-gray-500" style={{ left: pct(p5) }} />
        <div className="absolute h-3/5 w-px bg-gray-500" style={{ left: pct(p95) }} />
      </div>
      <div className="flex justify-between text-2xs text-gray-500 mt-1 tabular-nums">
        <span>P5 {p5.toFixed(2)}</span>
        <span>Q1 {q1.toFixed(2)}</span>
        <span>Q3 {q3.toFixed(2)}</span>
        <span>P95 {p95.toFixed(2)}</span>
      </div>
    </div>
  )
}

// ─── Boolean true/false bar chart ─────────────────────────────────────────────

const BOOL_COLORS: Record<string, string> = {
  true: '#22c55e', yes: '#22c55e', '1': '#22c55e',
  false: '#ef4444', no: '#ef4444', '0': '#ef4444',
}

function BooleanChart({
  col,
  isExpanded,
  onToggleExpand,
}: {
  col: ColumnProfile
  isExpanded?: boolean
  onToggleExpand?: () => void
}) {
  const data = (col.distribution ?? []).map((b) => ({ name: b.label, count: b.count }))
  const total = data.reduce((s, d) => s + d.count, 0)
  return (
    <ChartCard col={col} isExpanded={isExpanded} onToggleExpand={onToggleExpand}>
      <div className="space-y-2">
        {data.map((d) => {
          const pct = total > 0 ? (d.count / total) * 100 : 0
          const color = BOOL_COLORS[d.name.toLowerCase()] ?? '#6b7280'
          return (
            <div key={d.name} className="flex items-center gap-3">
              <span className="text-xs font-mono text-gray-300 w-10 shrink-0">{d.name}</span>
              <div className="flex-1 h-5 rounded overflow-hidden bg-surface-border">
                <div
                  className="h-full rounded transition-all duration-500"
                  style={{ width: `${pct.toFixed(1)}%`, backgroundColor: color, opacity: 0.8 }}
                />
              </div>
              <span className="text-xs text-gray-400 w-12 text-right tabular-nums">{pct.toFixed(1)}%</span>
              <span className="text-xs text-gray-500 tabular-nums">({d.count.toLocaleString()})</span>
            </div>
          )
        })}
      </div>
    </ChartCard>
  )
}

// ─── Patterns coverage overview ───────────────────────────────────────────────

const PATTERN_COLOR: Record<string, string> = {
  email: '#818cf8',
  url: '#2dd4bf',
  iso_date: '#fbbf24',
}

function PatternsCoverageChart({ columns }: { columns: ColumnProfile[] }) {
  const withPatterns = columns.filter((c) => c.patterns && c.patterns.length > 0)
  if (withPatterns.length === 0) return null
  return (
    <div className="space-y-2">
      {withPatterns.map((col) => (
        <div key={col.name} className="flex items-start gap-2">
          <span className="font-mono text-xs text-gray-400 w-36 truncate shrink-0 mt-0.5">{col.name}</span>
          <div className="flex flex-wrap gap-1.5">
            {col.patterns!.map((p) => {
              const color = PATTERN_COLOR[p.pattern] ?? '#9ca3af'
              return (
                <span
                  key={p.pattern}
                  className="inline-flex items-center gap-1.5 px-2 py-0.5 rounded-full text-2xs font-medium"
                  style={{ backgroundColor: `${color}20`, color }}
                >
                  {p.pattern}
                  <span className="opacity-60">· {(p.coverage * 100).toFixed(0)}%</span>
                </span>
              )
            })}
          </div>
        </div>
      ))}
    </div>
  )
}

import { useEffect, useState, useMemo } from 'react'
import {
  BarChart3,
  AlertTriangle,
  Hash,
  ToggleLeft,
  Type,
  Calendar,
  Fingerprint,
  Search,
  ChevronDown,
  ChevronRight,
  X,
} from 'lucide-react'
import { useDatasetStore } from '../store/datasetStore'
import { errorMessage } from '../lib/errors'
import { TYPE_META } from './charts/ChartCard'
import { NumericHistogram } from './charts/NumericHistogram'
import { BooleanChart, CategoricalChart, DateAreaChart, StringLengthChart } from './charts/ColumnDistributions'
import { CardinalityScatter, MissingnessChart, PatternsCoverageChart } from './charts/DatasetCharts'
import { filterColumns } from './charts/filterColumns'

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
    profileDataset(datasetId).catch((err: unknown) => setProfileError(errorMessage(err)))
  }, [datasetId, profile, profileDataset])

  const allCols = useMemo(() => profile?.columnProfiles ?? [], [profile])

  const filteredCols = useMemo(() => filterColumns(allCols, searchQuery, typeFilter, sortBy), [allCols, searchQuery, typeFilter, sortBy])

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

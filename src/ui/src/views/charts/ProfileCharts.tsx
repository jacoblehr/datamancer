import { useState } from 'react'
import { AlertTriangle, BarChart3, Calendar, ChevronDown, ChevronRight, Fingerprint, Hash, ToggleLeft, Type } from 'lucide-react'
import type { ColumnProfile } from '../../types'
import { NumericHistogram } from './NumericHistogram'
import { BooleanChart, CategoricalChart, DateAreaChart, StringLengthChart } from './ColumnDistributions'
import { CardinalityScatter, MissingnessChart, PatternsCoverageChart } from './DatasetCharts'

type SectionId = 'numeric' | 'boolean' | 'categorical' | 'date' | 'string_length' | 'missingness' | 'patterns' | 'cardinality'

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

/** Distribution charts for the columns the profile currently shows. */
export function ProfileCharts({ columns: filteredCols }: { columns: ColumnProfile[] }) {
  const [expandedChart, setExpandedChart] = useState<string | null>(null)
  const [collapsed, setCollapsed] = useState<Set<SectionId>>(loadCollapsed)

  const toggleSection = (id: SectionId) => {
    setCollapsed((prev) => {
      const next = new Set(prev)
      if (next.has(id)) next.delete(id); else next.add(id)
      saveCollapsed(next)
      return next
    })
  }
  const isCollapsed = (id: SectionId) => collapsed.has(id)
  const toggleExpand = (name: string) => setExpandedChart((prev) => (prev === name ? null : name))
  const isExpanded = (name: string) => expandedChart === name

  const numericCols = filteredCols.filter(
    (c) => (c.inferredType === 'integer' || c.inferredType === 'float') && c.distribution && c.distribution.length > 0
  )
  const categoricalCols = filteredCols.filter(
    (c) => c.inferredType === 'string' && c.distribution && c.distribution.length > 0
  )
  const dateCols = filteredCols.filter((c) => c.inferredType === 'date')
  const booleanCols = filteredCols.filter((c) => c.inferredType === 'boolean' && c.distribution && c.distribution.length > 0)
  const stringCols = filteredCols.filter((c) => c.inferredType === 'string' && c.stringLengthStats)
  const hasAnyNull = filteredCols.some((c) => c.blankCount > 0)

  if (!filteredCols.some((c) => c.distribution && c.distribution.length > 0)) {
    return <p className="py-2 text-xs text-gray-400">No distribution data for these columns.</p>
  }

  return (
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
          label="Blank values"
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
          label="Cardinality vs blank values"
          icon={<BarChart3 size={13} className="text-gray-400" aria-hidden />}
          collapsed={isCollapsed('cardinality')}
          onToggle={() => toggleSection('cardinality')}
        >
          <CardinalityScatter columns={filteredCols} />
        </CollapsibleSection>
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

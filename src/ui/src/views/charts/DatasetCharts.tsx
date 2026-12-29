import { XAxis, YAxis, Tooltip, ResponsiveContainer, CartesianGrid, ScatterChart, Scatter, ZAxis, type TooltipContentProps } from 'recharts'
import { CHART_FONT_SIZE, useChartTheme, withAlpha, type ChartTheme } from '../../hooks/useChartTheme'
import type { ColumnProfile } from '../../types'

type ChartRole = Exclude<keyof ChartTheme, 'tick' | 'tooltip'>

export function MissingnessChart({ columns }: { columns: ColumnProfile[] }) {
  const sorted = [...columns]
    .filter((c) => c.blankRate > 0)
    .sort((a, b) => b.blankRate - a.blankRate)
    .slice(0, 20)
  if (sorted.length === 0) return null

  return (
    <div className="space-y-2">
      <p className="text-2xs text-gray-500">Blank rate per column (top 20)</p>
      {sorted.map((col) => (
        <div key={col.name} className="flex items-center gap-3">
          <span className="font-mono text-xs text-gray-400 w-36 truncate">{col.name}</span>
          <div className="flex-1 h-2.5 bg-surface-border rounded-full overflow-hidden">
            <div
              className={`h-full rounded-full transition-all duration-500 ${
                col.blankRate > 0.5 ? 'bg-danger' : col.blankRate > 0.2 ? 'bg-warning' : 'bg-success'
              }`}
              style={{ width: `${(col.blankRate * 100).toFixed(1)}%` }}
            />
          </div>
          <span className="text-xs text-gray-500 w-12 text-right tabular-nums">
            {(col.blankRate * 100).toFixed(1)}%
          </span>
        </div>
      ))}
    </div>
  )
}

export function CardinalityScatter({ columns }: { columns: ColumnProfile[] }) {
  const ct = useChartTheme()
  const data = columns.map((c) => ({
    name: c.name,
    x: Math.round(c.uniqueRate * 100),
    y: Math.round(c.blankRate * 100),
    z: 1,
  }))
  return (
    <div>
      <p className="text-2xs text-gray-500 mb-3">Each point is a column — x: unique %, y: blank %</p>
      <ResponsiveContainer width="100%" height={180}>
        <ScatterChart margin={{ top: 4, right: 8, bottom: 20, left: 0 }}>
          <CartesianGrid strokeDasharray="3 3" stroke={ct.grid} />
          <XAxis
            type="number"
            dataKey="x"
            name="Unique %"
            unit="%"
            tick={ct.tick}
            label={{ value: 'Unique %', position: 'insideBottom', offset: -10, fill: ct.axis, fontSize: CHART_FONT_SIZE }}
          />
          <YAxis
            type="number"
            dataKey="y"
            name="Blank %"
            unit="%"
            tick={ct.tick}
            width={36}
          />
          <ZAxis type="number" dataKey="z" range={[40, 40]} />
          <Tooltip
            cursor={{ strokeDasharray: '3 3', stroke: ct.grid }}
            content={({ payload }: TooltipContentProps) => {
              if (!payload?.length) return null
              const d = payload[0].payload as { name: string; x: number; y: number }
              return (
                <div style={{ backgroundColor: ct.surface, border: `1px solid ${ct.border}`, borderRadius: 6, padding: '6px 10px', fontSize: 11 }}>
                  <p className="text-gray-200 font-mono">{d.name}</p>
                  <p className="text-gray-400">Unique: <span className="text-brand">{d.x}%</span></p>
                  <p className="text-gray-400">Blank: <span className="text-warning">{d.y}%</span></p>
                </div>
              )
            }}
          />
          <Scatter data={data} fill={ct.brand} fillOpacity={0.7} />
        </ScatterChart>
      </ResponsiveContainer>
    </div>
  )
}

// ─── Box plot strip for numeric columns ───────────────────────────────────────

const PATTERN_COLOR: Record<string, ChartRole> = {
  email: 'accent',
  url: 'brand',
  iso_date: 'warning',
}

export function PatternsCoverageChart({ columns }: { columns: ColumnProfile[] }) {
  const ct = useChartTheme()
  const withPatterns = columns.filter((c) => c.patterns && c.patterns.length > 0)
  if (withPatterns.length === 0) return null
  return (
    <div className="space-y-2">
      {withPatterns.map((col) => (
        <div key={col.name} className="flex items-start gap-2">
          <span className="font-mono text-xs text-gray-400 w-36 truncate shrink-0 mt-0.5">{col.name}</span>
          <div className="flex flex-wrap gap-1.5">
            {col.patterns!.map((p) => {
              const color = ct[PATTERN_COLOR[p.pattern] ?? 'label']
              return (
                <span
                  key={p.pattern}
                  className="inline-flex items-center gap-1.5 px-2 py-0.5 rounded-full text-2xs font-medium"
                  style={{ backgroundColor: withAlpha(color, 0.12), color }}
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

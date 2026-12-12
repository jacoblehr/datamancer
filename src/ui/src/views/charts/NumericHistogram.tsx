import { BarChart, Bar, Cell, XAxis, YAxis, Tooltip, ResponsiveContainer, CartesianGrid, ReferenceLine } from 'recharts'
import { CHART_FONT_SIZE, useChartTheme } from '../../hooks/useChartTheme'
import type { ColumnProfile } from '../../types'
import { ChartCard } from './ChartCard'

export function NumericHistogram({
  col,
  isExpanded,
  onToggleExpand,
}: {
  col: ColumnProfile
  isExpanded?: boolean
  onToggleExpand?: () => void
}) {
  const ct = useChartTheme()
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
          <CartesianGrid strokeDasharray="3 3" stroke={ct.grid} vertical={false} />
          <XAxis dataKey="name" tick={ct.tick} interval="preserveStartEnd" />
          <YAxis tick={ct.tick} width={32} />
          <Tooltip {...ct.tooltip} />
          <Bar dataKey="count" radius={[2, 2, 0, 0]}>
            {data.map((entry, idx) => (
              <Cell
                key={idx}
                fill={ct.brand}
                fillOpacity={0.35 + 0.6 * (entry.count / maxCount)}
              />
            ))}
          </Bar>
          {col.mean !== undefined && (
            <ReferenceLine
              x={col.mean.toFixed(2)}
              stroke={ct.brand}
              strokeDasharray="4 2"
              strokeWidth={1.5}
              label={{ value: 'μ', position: 'top', fill: ct.brand, fontSize: CHART_FONT_SIZE }}
            />
          )}
          {col.median !== undefined && (
            <ReferenceLine
              x={col.median.toFixed(2)}
              stroke={ct.info}
              strokeDasharray="4 2"
              strokeWidth={1.5}
              label={{ value: 'M', position: 'top', fill: ct.info, fontSize: CHART_FONT_SIZE }}
            />
          )}
        </BarChart>
      </ResponsiveContainer>
    </ChartCard>
  )
}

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

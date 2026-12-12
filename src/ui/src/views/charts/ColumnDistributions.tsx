import { BarChart, Bar, XAxis, YAxis, Tooltip, ResponsiveContainer, AreaChart, Area, CartesianGrid, LabelList } from 'recharts'
import { CHART_FONT_SIZE, useChartTheme, type ChartTheme } from '../../hooks/useChartTheme'
import type { ColumnProfile } from '../../types'
import { ChartCard } from './ChartCard'

type ChartRole = Exclude<keyof ChartTheme, 'tick' | 'tooltip'>

export function CategoricalChart({
  col,
  isExpanded,
  onToggleExpand,
}: {
  col: ColumnProfile
  isExpanded?: boolean
  onToggleExpand?: () => void
}) {
  const ct = useChartTheme()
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
          <XAxis type="number" tick={ct.tick} />
          <YAxis type="category" dataKey="name" tick={{ ...ct.tick, fill: ct.label }} width={isExpanded ? 160 : 110} />
          <Tooltip
            {...ct.tooltip}
            formatter={(value: number, _name: string, item: { payload?: { pct?: number } }) => [
              `${Number(value).toLocaleString()} (${item.payload?.pct?.toFixed(1) ?? 0}%)`,
              'Count',
            ]}
          />
          <Bar dataKey="count" fill={ct.brand} radius={[0, 2, 2, 0]} fillOpacity={0.85}>
            <LabelList
              dataKey="pct"
              position="right"
              formatter={(v: string | number) => `${v}%`}
              style={{ fill: ct.axis, fontSize: CHART_FONT_SIZE }}
            />
          </Bar>
        </BarChart>
      </ResponsiveContainer>
    </ChartCard>
  )
}

export function DateAreaChart({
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
                <stop offset="5%" stopColor={ct.warning} stopOpacity={0.35} />
                <stop offset="95%" stopColor={ct.warning} stopOpacity={0} />
              </linearGradient>
            </defs>
            <CartesianGrid strokeDasharray="3 3" stroke={ct.grid} vertical={false} />
            <XAxis
              dataKey="name"
              tickFormatter={formatTick}
              tick={ct.tick}
              interval="preserveStartEnd"
              angle={granularity === 'day' && data.length > 20 ? -35 : 0}
              textAnchor={granularity === 'day' && data.length > 20 ? 'end' : 'middle'}
              height={granularity === 'day' && data.length > 20 ? 38 : 20}
            />
            <YAxis tick={ct.tick} width={32} />
            <Tooltip
              {...ct.tooltip}
              formatter={(value: number) => [value.toLocaleString(), 'Count']}
              labelFormatter={(label: string) => formatTick(String(label))}
            />
            <Area
              type="monotone"
              dataKey="count"
              stroke={ct.warning}
              strokeWidth={2}
              fill={`url(#grad-${col.name})`}
              dot={data.length <= 30 ? { r: 2, fill: ct.warning, strokeWidth: 0 } : false}
            />
          </AreaChart>
        </ResponsiveContainer>
      )}
    </ChartCard>
  )
}

export function StringLengthChart({
  col,
  isExpanded,
  onToggleExpand,
}: {
  col: ColumnProfile
  isExpanded?: boolean
  onToggleExpand?: () => void
}) {
  const ct = useChartTheme()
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
          <XAxis dataKey="name" tick={ct.tick} />
          <YAxis tick={ct.tick} width={32} />
          <Tooltip {...ct.tooltip} />
          <Bar dataKey="value" fill={ct.accent} radius={[3, 3, 0, 0]} fillOpacity={0.8}>
            <LabelList dataKey="value" position="top" style={{ fill: ct.label, fontSize: CHART_FONT_SIZE }} />
          </Bar>
        </BarChart>
      </ResponsiveContainer>
    </ChartCard>
  )
}

const BOOL_COLORS: Record<string, ChartRole> = {
  true: 'success', yes: 'success', '1': 'success',
  false: 'danger', no: 'danger', '0': 'danger',
}

export function BooleanChart({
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
  const total = data.reduce((s, d) => s + d.count, 0)
  return (
    <ChartCard col={col} isExpanded={isExpanded} onToggleExpand={onToggleExpand}>
      <div className="space-y-2">
        {data.map((d) => {
          const pct = total > 0 ? (d.count / total) * 100 : 0
          const color = ct[BOOL_COLORS[d.name.toLowerCase()] ?? 'axis']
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

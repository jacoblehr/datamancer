import { useEffect } from 'react'
import {
  BarChart,
  Bar,
  XAxis,
  YAxis,
  Tooltip,
  ResponsiveContainer,
  LineChart,
  Line,
  CartesianGrid,
} from 'recharts'
import { useDatasetStore } from '../store/datasetStore'
import type { ColumnProfile } from '../types'

interface Props {
  datasetId: string
}

/**
 * Auto-generated charts based on column profiles.
 * Bar chart for categorical, histogram for numeric, line for date columns.
 */
export function ChartView({ datasetId }: Props) {
  const { profiles, profileDataset } = useDatasetStore()
  const profile = profiles[datasetId]

  useEffect(() => {
    if (datasetId && !profile) profileDataset(datasetId)
  }, [datasetId, profile, profileDataset])

  if (!profile) {
    return (
      <div className="flex items-center justify-center h-full text-gray-400 text-sm">
        Loading charts…
      </div>
    )
  }

  const chartableCols = profile.columnProfiles.filter(
    (c) => c.distribution && c.distribution.length > 0
  )

  if (chartableCols.length === 0) {
    return (
      <div className="flex items-center justify-center h-full text-gray-500 text-sm">
        No distribution data available
      </div>
    )
  }

  return (
    <div className="h-full overflow-y-auto p-4 grid grid-cols-2 gap-6">
      {chartableCols.map((col) => (
        <ColumnChart key={col.name} col={col} />
      ))}
      {/* Missingness heatmap */}
      <MissingnessChart columns={profile.columnProfiles} />
    </div>
  )
}

function ColumnChart({ col }: { col: ColumnProfile }) {
  const data = (col.distribution ?? []).map((b) => ({ name: b.label, value: b.count }))
  const isDate = col.inferredType === 'date'

  return (
    <div className="panel">
      <div className="flex items-center gap-2 mb-3">
        <span className="font-mono text-xs text-gray-200">{col.name}</span>
        <span className="badge bg-surface-overlay text-gray-400 text-2xs">{col.inferredType}</span>
      </div>
      <ResponsiveContainer width="100%" height={160}>
        {isDate ? (
          <LineChart data={data} margin={{ top: 4, right: 8, bottom: 4, left: 0 }}>
            <CartesianGrid strokeDasharray="3 3" stroke="#2e3147" />
            <XAxis dataKey="name" tick={false} />
            <YAxis tick={{ fontSize: 10, fill: '#6b7280' }} width={32} />
            <Tooltip
              contentStyle={{ backgroundColor: '#1a1d27', border: '1px solid #2e3147', fontSize: 11 }}
              labelStyle={{ color: '#9ca3af' }}
              itemStyle={{ color: '#818cf8' }}
            />
            <Line type="monotone" dataKey="value" stroke="#6366f1" dot={false} strokeWidth={2} />
          </LineChart>
        ) : (
          <BarChart data={data} margin={{ top: 4, right: 8, bottom: 4, left: 0 }}>
            <XAxis dataKey="name" tick={{ fontSize: 9, fill: '#6b7280' }} interval="preserveStartEnd" />
            <YAxis tick={{ fontSize: 10, fill: '#6b7280' }} width={32} />
            <Tooltip
              contentStyle={{ backgroundColor: '#1a1d27', border: '1px solid #2e3147', fontSize: 11 }}
              labelStyle={{ color: '#9ca3af' }}
              itemStyle={{ color: '#818cf8' }}
            />
            <Bar dataKey="value" fill="#6366f1" radius={[2, 2, 0, 0]} />
          </BarChart>
        )}
      </ResponsiveContainer>
    </div>
  )
}

/**
 * Heatmap showing null rate per column.
 */
function MissingnessChart({ columns }: { columns: ColumnProfile[] }) {
  const sorted = [...columns].sort((a, b) => b.nullRate - a.nullRate).slice(0, 20)
  if (sorted.every((c) => c.nullRate === 0)) return null

  return (
    <div className="panel col-span-2">
      <p className="text-xs font-semibold text-gray-300 mb-3">Missingness (null rate per column)</p>
      <div className="space-y-1.5">
        {sorted.map((col) => (
          <div key={col.name} className="flex items-center gap-3">
            <span className="font-mono text-xs text-gray-400 w-32 truncate">{col.name}</span>
            <div className="flex-1 h-3 bg-surface-border rounded-full overflow-hidden">
              <div
                className={`h-full rounded-full ${
                  col.nullRate > 0.5 ? 'bg-danger' : col.nullRate > 0.2 ? 'bg-warning' : 'bg-success'
                }`}
                style={{ width: `${(col.nullRate * 100).toFixed(1)}%` }}
              />
            </div>
            <span className="text-xs text-gray-500 w-12 text-right">
              {(col.nullRate * 100).toFixed(1)}%
            </span>
          </div>
        ))}
      </div>
    </div>
  )
}

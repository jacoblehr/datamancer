import { Maximize2, Minimize2 } from 'lucide-react'
import { columnTypeMeta } from '../../components/ColumnType'
import type { ColumnProfile } from '../../types'

export function ChartCard({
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
  const { Icon } = columnTypeMeta(col.inferredType)
  return (
    <div className="panel p-4 h-full">
      <div className="flex items-center gap-2 mb-3">
        <Icon size={12} className="text-gray-400" aria-hidden />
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

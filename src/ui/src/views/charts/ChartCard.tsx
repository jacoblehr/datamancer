import { Hash, Type, Calendar, ToggleLeft, HelpCircle, Maximize2, Minimize2 } from 'lucide-react'
import type { ColumnProfile } from '../../types'

export const TYPE_META: Record<string, { label: string; color: string; Icon: React.ElementType }> = {
  integer: { label: 'Integer', color: 'text-info bg-info/10', Icon: Hash },
  float:   { label: 'Float',   color: 'text-info bg-info/10', Icon: Hash },
  string:  { label: 'String',  color: 'text-brand bg-brand/10', Icon: Type },
  date:    { label: 'Date',    color: 'text-warning bg-warning/10', Icon: Calendar },
  boolean: { label: 'Boolean', color: 'text-success bg-success/10', Icon: ToggleLeft },
  unknown: { label: 'Unknown', color: 'text-gray-400 bg-surface-border', Icon: HelpCircle },
}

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

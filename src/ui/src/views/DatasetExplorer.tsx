import { useEffect, useState } from 'react'
import { Activity, BarChart3, Database, Loader2, Table2 } from 'lucide-react'
import { save as saveDialog } from '@tauri-apps/plugin-dialog'
import { GridView } from './GridView'
import { ProfileView } from './ProfileView'
import { ChartView } from './ChartView'
import { useDatasetStore } from '../store/datasetStore'
import { workflowApi } from '../api/workflow'
import { useToast } from '../components/ToastProvider'

type ExplorerTab = 'grid' | 'profile' | 'chart'

interface Props {
  datasetId: string
}

const TAB_META: { id: ExplorerTab; label: string; Icon: typeof Table2 }[] = [
  { id: 'grid', label: 'Data', Icon: Table2 },
  { id: 'profile', label: 'Profile', Icon: Activity },
  { id: 'chart', label: 'Charts', Icon: BarChart3 },
]

/**
 * Standalone dataset exploration view — grid, profile, and charts for a raw
 * dataset without a workflow. This is the first-class data analysis experience.
 */
export function DatasetExplorer({ datasetId }: Props) {
  const [activeTab, setActiveTab] = useState<ExplorerTab>('grid')
  const { datasets, loadDataset } = useDatasetStore()
  const dataset = datasets[datasetId]
  const toast = useToast()

  useEffect(() => {
    if (!dataset) void loadDataset(datasetId)
  }, [dataset, datasetId, loadDataset])

  return (
    <div className="flex flex-col h-full overflow-hidden">
      {/* Toolbar */}
      <div className="flex-none flex items-center gap-3 px-4 h-10 border-b border-surface-border bg-surface-raised/60">
        <div className="flex items-center gap-2 text-xs text-gray-400 min-w-0">
          <Database size={13} className="text-info flex-none" aria-hidden />
          <span className="font-semibold text-gray-200 truncate">{dataset?.name ?? datasetId}</span>
          {dataset && (
            <span className="text-gray-600 tabular-nums whitespace-nowrap">
              {dataset.rowCount.toLocaleString()} rows · {dataset.columns.length} cols
            </span>
          )}
          {!dataset && <Loader2 size={12} className="animate-spin text-gray-600" aria-hidden />}
        </div>

        <div className="ml-auto">
          <div className="tab-bar">
            {TAB_META.map(({ id, label, Icon }) => (
              <button
                key={id}
                onClick={() => setActiveTab(id)}
                className={activeTab === id ? 'tab-item-active' : 'tab-item-inactive'}
              >
                <Icon size={13} aria-hidden />
                {label}
              </button>
            ))}
          </div>
        </div>
      </div>

      {/* Content */}
      <div className="flex-1 overflow-hidden">
        {activeTab === 'grid' && (
          <GridView
            datasetId={datasetId}
            onExport={async (format) => {
              const savePath = await saveDialog({
                defaultPath: `${dataset?.name ?? datasetId}.${format}`,
                filters: [{ name: format.toUpperCase(), extensions: [format] }],
              })
              if (!savePath) return
              try {
                await workflowApi.exportDataset(datasetId, savePath)
                toast.success(`Exported to ${savePath.split('/').pop() ?? savePath}`)
              } catch (err) {
                toast.error(err instanceof Error ? err.message : String(err))
              }
            }}
          />
        )}
        {activeTab === 'profile' && <ProfileView datasetId={datasetId} />}
        {activeTab === 'chart' && <ChartView datasetId={datasetId} />}
      </div>
    </div>
  )
}

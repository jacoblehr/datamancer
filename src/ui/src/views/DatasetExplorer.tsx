import { useEffect, useRef, useState } from 'react'
import { Activity, Database, Layers, Loader2, Table2 } from 'lucide-react'
import { save as saveDialog } from '@tauri-apps/plugin-dialog'
import { GridView } from './GridView'
import { ProfileView } from './ProfileView'
import { AffectedRowsView } from './AffectedRowsView'
import { useDatasetStore } from '../store/datasetStore'
import { workflowApi } from '../api/workflow'
import { useToast } from '../components/ToastProvider'
import { useProjectStore } from '../store/projectStore'
import { useTabStore } from '../store/tabStore'
import { describeConfig } from './workflow/stepText'
import { SELECTED_PRIMARY_INPUT, type Issue, type TransformSpec } from '../types'
import { errorMessage } from '../lib/errors'
import { stripDataExtension } from '../lib/format'

type ExplorerTab = 'grid' | 'profile'

interface Props {
  datasetId: string
}

const TAB_META: { id: ExplorerTab; label: string; Icon: typeof Table2 }[] = [
  { id: 'grid', label: 'Data', Icon: Table2 },
  { id: 'profile', label: 'Profile', Icon: Activity },
]

/**
 * Standalone dataset exploration view — grid, profile, and charts for a raw
 * dataset without a workflow. This is the first-class data analysis experience.
 */
export function DatasetExplorer({ datasetId }: Props) {
  const [activeTab, setActiveTab] = useState<ExplorerTab>('grid')
  const loadDataset = useDatasetStore((s) => s.loadDataset)
  const dataset = useDatasetStore((s) => s.datasets[datasetId])
  const toast = useToast()
  const { activeProject, createWorkflowInProject } = useProjectStore()
  const { openTab } = useTabStore()
  const [creating, setCreating] = useState(false)
  // The profile issue whose affected rows are open; the profile stays mounted under it so its scroll and state survive.
  const [affected, setAffected] = useState<Issue | null>(null)
  const returnFocusIssueId = useRef<string | null>(null)

  /** A workflow that uses this dataset as its input, optionally starting with a fix. */
  async function newWorkflow(fix?: TransformSpec) {
    if (!activeProject || !dataset) return
    setCreating(true)
    try {
      const wf = await createWorkflowInProject(activeProject.id, `Clean ${dataset.name}`)
      await workflowApi.selectInputs(wf.id, { [SELECTED_PRIMARY_INPUT]: dataset.id })
      if (fix) {
        const config = {
          column: fix.column,
          op: fix.op,
          ...(fix.params ? { params: fix.params } : {}),
          ...(fix.outputColumn ? { outputColumn: fix.outputColumn } : {}),
        }
        await workflowApi.addStep(wf.id, { type: 'transform', name: describeConfig(config), enabled: true, config })
      }
      openTab({ id: wf.id, type: 'workflow', resourceId: wf.id, title: wf.name })
    } catch (err) {
      toast.error(errorMessage(err))
    } finally {
      setCreating(false)
    }
  }

  useEffect(() => {
    if (!dataset) void loadDataset(datasetId)
  }, [dataset, datasetId, loadDataset])

  // A snapshot change (re-import, reload, or a different dataset) closes open rows, so the view never mixes two snapshots.
  const snapshotKey = dataset ? `${dataset.id}|${dataset.createdAt}|${dataset.rowCount}|${dataset.columns.length}` : ''
  const openedSnapshotKey = useRef('')
  function openAffected(issue: Issue) {
    openedSnapshotKey.current = snapshotKey
    setAffected(issue)
  }
  useEffect(() => {
    if (affected && snapshotKey !== openedSnapshotKey.current) setAffected(null)
  }, [affected, snapshotKey])

  // Back to profile: focus the issue button that opened the rows, as the spec asks.
  useEffect(() => {
    const issueId = returnFocusIssueId.current
    if (affected || !issueId) return
    returnFocusIssueId.current = null
    const opener = Array.from(document.querySelectorAll<HTMLElement>('[data-affected-opener]'))
      .find((el) => el.getAttribute('data-affected-opener') === issueId)
    opener?.focus()
  }, [affected])

  return (
    <div className="flex flex-col h-full overflow-hidden">
      {/* Toolbar */}
      <div className="flex-none flex items-center gap-3 px-4 h-10 border-b border-surface-border bg-surface-raised/60">
        <div className="flex items-center gap-2 text-xs text-gray-400 min-w-0">
          <Database size={13} className="text-info flex-none" aria-hidden />
          <span className="font-semibold text-gray-200 truncate">{dataset?.name ?? datasetId}</span>
          {dataset && (
            <span className="text-gray-400 tabular-nums whitespace-nowrap">
              {dataset.rowCount.toLocaleString()} rows · {dataset.columns.length} cols
            </span>
          )}
          {!dataset && <Loader2 size={12} className="animate-spin text-gray-500" aria-hidden />}
        </div>

        <div className="ml-auto flex items-center gap-2">
          <button
            type="button"
            className="btn-ghost border border-surface-border px-2.5 py-1 text-xs disabled:opacity-50"
            disabled={!dataset || !activeProject || creating}
            onClick={() => void newWorkflow()}
            title="Create a workflow that cleans this dataset"
          >
            {creating ? <Loader2 size={13} className="animate-spin" aria-hidden /> : <Layers size={13} className="text-brand" aria-hidden />}
            New workflow from this data
          </button>
          <div className="tab-bar" role="tablist" aria-label="Dataset views">
            {TAB_META.map(({ id, label, Icon }) => (
              <button
                key={id}
                type="button"
                role="tab"
                aria-selected={activeTab === id}
                onClick={() => { setAffected(null); setActiveTab(id) }}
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
        {affected && dataset && activeTab === 'profile' && (
          <AffectedRowsView
            datasetId={datasetId}
            datasetName={dataset.name}
            columns={dataset.columns}
            issue={affected}
            onBack={() => {
              returnFocusIssueId.current = affected.id
              setAffected(null)
            }}
          />
        )}
        {activeTab === 'grid' && (
          <GridView
            datasetId={datasetId}
            compact // the explorer's header already names the dataset and its size
            onOpenProfile={() => setActiveTab('profile')}
            onApplyFix={(fix) => void newWorkflow(fix)}
            onExport={async (format) => {
              const savePath = await saveDialog({
                defaultPath: `${stripDataExtension(dataset?.name ?? datasetId)}.${format}`,
                filters: [{ name: format.toUpperCase(), extensions: [format] }],
              })
              if (!savePath) return
              try {
                await workflowApi.exportDataset(datasetId, savePath)
                toast.success(`Exported to ${savePath.split('/').pop() ?? savePath}`)
              } catch (err) {
                toast.error(errorMessage(err))
              }
            }}
          />
        )}
        {activeTab === 'profile' && (
          <div className="h-full" hidden={affected !== null}>
            <ProfileView
              datasetId={datasetId}
              onNavigateToTransform={(fix) => void newWorkflow(fix)}
              onViewAffectedRows={openAffected}
            />
          </div>
        )}
      </div>
    </div>
  )
}

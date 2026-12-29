import { useEffect, useRef, useState } from 'react'
import { Activity, Database, GitCompare, Layers, Loader2, Table2 } from 'lucide-react'
import { save as saveDialog } from '@tauri-apps/plugin-dialog'
import { GridView } from './GridView'
import { ProfileView } from './ProfileView'
import { AffectedRowsView } from './AffectedRowsView'
import { CompareSetup, type CompareDraft } from './CompareSetup'
import { createComparison } from '../lib/createComparison'
import { useDatasetStore } from '../store/datasetStore'
import { workflowApi } from '../api/workflow'
import { focusStepWhenShown, focusWhenShown } from '../components/focusStep'
import { useToast } from '../components/ToastProvider'
import { useProjectStore } from '../store/projectStore'
import { useTabStore } from '../store/tabStore'
import { describeConfig } from './workflow/stepText'
import { SELECTED_PRIMARY_INPUT, type Issue, type TransformSpec } from '../types'
import { errorMessage } from '../lib/errors'
import { stripDataExtension } from '../lib/format'

type ExplorerTab = 'grid' | 'profile'

/** A new workflow replaces this view; move lost focus to the tab that replaced it. */
function focusOpenedTab() {
  requestAnimationFrame(() => {
    if (document.activeElement !== document.body) return
    document.querySelector<HTMLElement>('[aria-label="Open workflows and datasets"] [aria-selected="true"]')?.focus()
  })
}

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
  const importFile = useDatasetStore((s) => s.importFile)
  const { activeProject, createWorkflowInProject, deleteWorkflowFromProject, projectDatasets, addProjectDataset, loadProjectWorkflows } = useProjectStore()
  const { openTab } = useTabStore()
  const [creating, setCreating] = useState(false)
  const [comparing, setComparing] = useState(false)
  // Profile is loaded on first use. Both views then stay mounted, so switching
  // keeps the grid's filter, sort and scroll position.
  const [profileVisited, setProfileVisited] = useState(false)
  const headingRef = useRef<HTMLHeadingElement>(null)
  const name = dataset?.name ?? projectDatasets.find((d) => d.id === datasetId)?.name

  // Opening from Home leaves focus nowhere: put it on the file name. Opening
  // from the sidebar or a tab keeps focus where the user put it.
  useEffect(() => {
    if (document.activeElement === document.body) headingRef.current?.focus()
  }, [])

  // The profile issue whose affected rows are open; the profile stays mounted under it so its scroll and state survive.
  const [affected, setAffected] = useState<Issue | null>(null)
  const returnFocusIssueId = useRef<string | null>(null)

  function showView(view: ExplorerTab) {
    setAffected(null)
    if (view === 'profile') setProfileVisited(true)
    setActiveTab(view)
  }

  function draftAgainst(projectId: string, replacement: NonNullable<typeof dataset>): CompareDraft {
    const legacy = dataset!
    return { legacy, replacement, cancel: async () => {}, save: async (keys, fields) => {
      const comparison = await createComparison(projectId, legacy, replacement, keys, fields)
      await loadProjectWorkflows(projectId)
      openTab({ id: comparison.id, resourceId: comparison.id, type: 'workflow', title: comparison.name })
      focusOpenedTab()
    } }
  }

  /** A workflow that uses this dataset as its input, optionally starting with a fix. */
  async function newWorkflow(fix?: TransformSpec) {
    if (!activeProject || !dataset) return
    setCreating(true)
    let createdId: string | null = null
    try {
      const wf = await createWorkflowInProject(activeProject.id, `Clean ${dataset.name}`)
      createdId = wf.id
      await workflowApi.selectInputs(wf.id, { [SELECTED_PRIMARY_INPUT]: dataset.id })
      if (fix) {
        const config = {
          column: fix.column,
          op: fix.op,
          ...(fix.params ? { params: fix.params } : {}),
          ...(fix.outputColumn ? { outputColumn: fix.outputColumn } : {}),
        }
        const step = await workflowApi.addStep(wf.id, { type: 'transform', name: describeConfig(config), enabled: true, config })
        openTab({ id: wf.id, type: 'workflow', resourceId: wf.id, title: wf.name })
        toast.success(`Saved to ${wf.name}`)
        focusStepWhenShown(step.id)
        return
      }
      openTab({ id: wf.id, type: 'workflow', resourceId: wf.id, title: wf.name })
      focusOpenedTab()
    } catch (err) {
      if (!fix) { toast.error(errorMessage(err)); return }
      // The preview reports "Nothing was changed", so take back a half-made workflow and let it see the failure.
      if (createdId) await deleteWorkflowFromProject(createdId).catch(() => toast.error(errorMessage(err)))
      throw err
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
    focusWhenShown(() => opener)
  }, [affected])

  return (
    <div className="flex flex-col h-full overflow-hidden">
      {/* Toolbar: wraps at narrow widths, actions moving to a second line. */}
      <div className="flex-none flex flex-wrap items-center gap-x-3 gap-y-2 px-4 py-1.5 min-h-10 border-b border-surface-border bg-surface-raised/60">
        <div className="flex items-center gap-2 text-xs text-gray-400 min-w-0">
          <Database size={13} className="text-info flex-none" aria-hidden />
          <h2 ref={headingRef} tabIndex={-1} title={name}
            className="max-w-72 truncate rounded text-sm font-semibold text-gray-100 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand">
            {name ?? 'Loading…'}
          </h2>
          {dataset && (
            <span className="text-gray-400 tabular-nums whitespace-nowrap">
              {dataset.rowCount.toLocaleString()} rows · {dataset.columns.length} cols
            </span>
          )}
          {!dataset && <Loader2 size={12} className="animate-spin text-gray-500" aria-hidden />}
        </div>

        <div className="tab-bar" role="tablist" aria-label="Dataset views">
          {TAB_META.map(({ id, label, Icon }) => (
            <button
              key={id}
              type="button"
              role="tab"
              aria-selected={activeTab === id}
              onClick={() => showView(id)}
              className={activeTab === id ? 'tab-item-active' : 'tab-item-inactive'}
            >
              <Icon size={13} aria-hidden />
              {label}
            </button>
          ))}
        </div>

        <div className="ml-auto flex items-center gap-2">
          <button
            type="button"
            className="btn-ghost border border-surface-border px-2.5 py-1 text-xs disabled:opacity-50"
            disabled={!dataset || !activeProject}
            onClick={() => setComparing(true)}
          >
            <GitCompare size={13} aria-hidden />
            Compare with…
          </button>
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
        </div>
      </div>

      {comparing && dataset && activeProject && (
        <CompareSetup onClose={() => setComparing(false)}
          existing={{ legacy: dataset, standalone: true, choices: projectDatasets.filter((d) => d.id !== dataset.id),
            useDataset: async (id) => {
              await loadDataset(id)
              const chosen = useDatasetStore.getState().datasets[id] ?? projectDatasets.find((d) => d.id === id)
              if (!chosen) throw new Error('That dataset is no longer available.')
              return draftAgainst(activeProject.id, chosen)
            } }}
          onPrepare={async (_, path) => {
            const replacement = await importFile(path, activeProject.id)
            addProjectDataset(replacement)
            return draftAgainst(activeProject.id, replacement)
          }} />
      )}

      {/* Content */}
      <div className="relative flex-1 overflow-hidden">
        {affected && dataset && activeTab === 'profile' && (
          <div className="absolute inset-0">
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
          </div>
        )}
        {/* Hidden rather than unmounted: display:none would lose the scroll position. */}
        <div className={`absolute inset-0 ${activeTab === 'grid' ? '' : 'invisible'}`}>
          <GridView
            datasetId={datasetId}
            emptyText={dataset?.rowCount === 0 ? 'This file has no rows.' : undefined}
            compact // the explorer's header already names the dataset and its size
            onOpenProfile={() => showView('profile')}
            onApplyFix={(fix) => newWorkflow(fix)}
            applyLabel="Apply and create workflow"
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
        </div>
        {profileVisited && (
          <div className={`absolute inset-0 ${activeTab === 'profile' && !affected ? '' : 'invisible'}`}>
            <ProfileView datasetId={datasetId} onNavigateToTransform={(fix) => newWorkflow(fix)} applyLabel="Apply and create workflow" onViewAffectedRows={openAffected} />
          </div>
        )}
      </div>
    </div>
  )
}

import { useRef, useState } from 'react'
import { open as openDialog } from '@tauri-apps/plugin-dialog'
import { HomeView } from './views/HomeView'
import type { CompareDraft } from './views/CompareSetup'
import { createComparison } from './lib/createComparison'
import { WorkspaceView } from './views/WorkspaceView'
import { useProjectStore } from './store/projectStore'
import { useDatasetStore } from './store/datasetStore'
import type { Tab } from './store/tabStore'
import { useBackendEvents } from './hooks/useBackendEvents'
import { AutomationNotifier } from './components/AutomationNotifier'
import { ToastProvider } from './components/ToastProvider'
import { BackendStatusBanner } from './components/BackendStatusBanner'
import { importApi } from './api/import'
import { ProjectKeptError } from './lib/errors'
import { primarySample } from './lib/samples'

type Screen = 'home' | 'workspace'

export default function App() {
  useBackendEvents()
  const [screen, setScreen] = useState<Screen>('home')
  const [activeProjectId, setActiveProjectId] = useState<string | null>(null)
  const [initialTab, setInitialTab] = useState<Tab | null>(null)
  /** The Home control that last left Home, so Back can return focus to it. */
  const homeFocusRef = useRef<string | null>(null)
  const { createProject, deleteProject, addProjectDataset, installSample } = useProjectStore()
  const importFile = useDatasetStore((s) => s.importFile)

  function openProject(projectId: string) {
    setActiveProjectId(projectId)
    setScreen('workspace')
  }

  /**
   * A project is a folder: choose (or create) one, and Datamancer adds its
   * workflows/ and datasets/ folders. Recipes already in workflows/ open as
   * the project's workflows.
   */
  async function handleNewProject() {
    const directory = await openDialog({ directory: true, multiple: false, title: 'Choose the project folder' })
    if (typeof directory !== 'string') return
    const project = await createProject('', directory)
    setInitialTab(null)
    openProject(project.id)
  }

  /**
   * Opening one file stores its snapshot in a new project named after it and
   * shows the dataset. No workflow exists until the user asks for one; the
   * project's row under Recent projects is how the data stays reachable.
   */
  async function handleImportFileToNewProject(filePath: string) {
    await importApi.validateFile(filePath)
    const baseName = filePath.split(/[\\/]/).pop()?.replace(/\.[^.]+$/, '') || 'Imported data'
    const project = await createProject(baseName)
    try {
      const dataset = await importFile(filePath, project.id)
      addProjectDataset(dataset)
      setInitialTab({ id: dataset.id, type: 'dataset', resourceId: dataset.id, title: dataset.name })
      openProject(project.id)
    } catch (error) {
      try {
        await deleteProject(project.id, true)
      } catch {
        // Refused or unreachable: the project stays, so say so with the original error.
        throw new ProjectKeptError(project.name, error)
      }
      throw error
    }
  }

  async function prepareComparison(legacyPath: string, replacementPath: string): Promise<CompareDraft> {
    const base = legacyPath.split(/[\\/]/).pop()?.replace(/\.[^.]+$/, '') || 'exports'
    const project = await createProject(`Compare ${base}`)
    const cancel = async () => { await deleteProject(project.id) }
    try {
      const legacy = await importFile(legacyPath, project.id)
      const replacement = await importFile(replacementPath, project.id)
      addProjectDataset(legacy)
      addProjectDataset(replacement)
      return { legacy, replacement, cancel, save: async (keys, fields) => {
        const workflow = await createComparison(project.id, legacy, replacement, keys, fields)
        setInitialTab({ id: workflow.id, type: 'workflow', resourceId: workflow.id, title: workflow.name })
        openProject(project.id)
      } }
    } catch (err) {
      try { await cancel() } catch { /* keep original error */ }
      throw err
    }
  }

  /** Install a sample pack and open its workflow, or its data when it has none. */
  async function handleOpenSample(id = primarySample) {
    const sample = await installSample(id)
    const workflow = sample.workflows[0]
    const dataset = sample.datasets[0]
    setInitialTab(workflow
      ? { id: workflow.id, type: 'workflow', resourceId: workflow.id, title: workflow.name }
      : dataset ? { id: dataset.id, type: 'dataset', resourceId: dataset.id, title: dataset.name } : null)
    openProject(sample.project.id)
  }

  function goHome() {
    setScreen('home')
    setActiveProjectId(null)
    setInitialTab(null)
  }

  return (
    <ToastProvider>
      <BackendStatusBanner />
      <AutomationNotifier />
      <div data-view-root className="h-full flex flex-col overflow-hidden">
        {screen === 'home' && (
          <HomeView
            focusKeyRef={homeFocusRef}
            onOpenProject={openProject}
            onNewProject={handleNewProject}
            onPrepareComparison={prepareComparison}
            onImportFileToNewProject={handleImportFileToNewProject}
            onOpenSample={handleOpenSample}
          />
        )}
        {screen === 'workspace' && activeProjectId && (
          <WorkspaceView projectId={activeProjectId} initialTab={initialTab} onBack={goHome} onOpenSample={handleOpenSample} />
        )}
      </div>
    </ToastProvider>
  )
}

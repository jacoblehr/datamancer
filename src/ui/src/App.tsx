import { useState } from 'react'
import { open as openDialog } from '@tauri-apps/plugin-dialog'
import { HomeView } from './views/HomeView'
import { WorkspaceView } from './views/WorkspaceView'
import { useProjectStore } from './store/projectStore'
import { useDatasetStore } from './store/datasetStore'
import type { Tab } from './store/tabStore'
import { useBackendEvents } from './hooks/useBackendEvents'
import { AutomationNotifier } from './components/AutomationNotifier'
import { ToastProvider } from './components/ToastProvider'
import { BackendStatusBanner } from './components/BackendStatusBanner'
import { workflowApi } from './api/workflow'
import { SELECTED_PRIMARY_INPUT } from './types'

type Screen = 'home' | 'workspace'

export default function App() {
  useBackendEvents()
  const [screen, setScreen] = useState<Screen>('home')
  const [activeProjectId, setActiveProjectId] = useState<string | null>(null)
  const [initialTab, setInitialTab] = useState<Tab | null>(null)
  const { createProject, deleteProject, addProjectDataset, installSample } = useProjectStore()
  const { importFile } = useDatasetStore()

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

  /** A dropped file becomes a project with a workflow that already uses the file as its input. */
  async function handleImportFileToNewProject(filePath: string) {
    const baseName = filePath.split(/[\\/]/).pop()?.replace(/\.[^.]+$/, '') || 'Imported data'
    const project = await createProject(baseName)
    try {
      const dataset = await importFile(filePath, project.id)
      addProjectDataset(dataset)
      const workflow = await workflowApi.create({
        name: `Clean ${dataset.name}`,
        projectId: project.id,
        steps: [],
        inputContracts: [],
      })
      await workflowApi.selectInputs(workflow.id, { [SELECTED_PRIMARY_INPUT]: dataset.id })
      setInitialTab({ id: workflow.id, type: 'workflow', resourceId: workflow.id, title: workflow.name })
      openProject(project.id)
    } catch (error) {
      try { await deleteProject(project.id) } catch { /* keep the original import error */ }
      throw error
    }
  }

  /** Install a sample pack (the monthly-orders one by default) and open its workflow. */
  async function handleOpenSample(id = 'orders') {
    const sample = await installSample(id)
    const workflow = sample.workflows[0]
    setInitialTab(workflow ? { id: workflow.id, type: 'workflow', resourceId: workflow.id, title: workflow.name } : null)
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
      <div className="h-full flex flex-col overflow-hidden">
        {screen === 'home' && (
          <HomeView
            onOpenProject={openProject}
            onNewProject={handleNewProject}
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

import { useState } from 'react'
import { HomeView } from './views/HomeView'
import { WorkspaceView } from './views/WorkspaceView'
import { useProjectStore } from './store/projectStore'
import { useDatasetStore } from './store/datasetStore'
import type { Tab } from './store/tabStore'
import { useBackendEvents } from './hooks/useBackendEvents'
import { ToastProvider } from './components/ToastProvider'
import { BackendStatusBanner } from './components/BackendStatusBanner'

type Screen = 'home' | 'workspace'

export default function App() {
  useBackendEvents()
  const [screen, setScreen] = useState<Screen>('home')
  const [activeProjectId, setActiveProjectId] = useState<string | null>(null)
  const [initialTab, setInitialTab] = useState<Tab | null>(null)
  const { createProject, deleteProject, addProjectDataset } = useProjectStore()
  const { importFile } = useDatasetStore()

  function openProject(projectId: string) {
    setActiveProjectId(projectId)
    setScreen('workspace')
  }

  async function handleNewProject() {
    const project = await createProject('New Project')
    setInitialTab(null)
    openProject(project.id)
  }

  async function handleImportFileToNewProject(filePath: string) {
    const baseName = filePath.split(/[\\/]/).pop()?.replace(/\.[^.]+$/, '') || 'Imported data'
    const project = await createProject(baseName)
    try {
      const dataset = await importFile(filePath, project.id)
      addProjectDataset(dataset)
      setInitialTab({ id: dataset.id, type: 'dataset', resourceId: dataset.id, title: dataset.name })
      openProject(project.id)
    } catch (error) {
      try { await deleteProject(project.id) } catch { /* keep the original import error */ }
      throw error
    }
  }

  function goHome() {
    setScreen('home')
    setActiveProjectId(null)
    setInitialTab(null)
  }

  return (
    <ToastProvider>
      <BackendStatusBanner />
      <div className="h-full flex flex-col overflow-hidden">
        {screen === 'home' && (
          <HomeView
            onOpenProject={openProject}
            onNewProject={handleNewProject}
            onImportFileToNewProject={handleImportFileToNewProject}
          />
        )}
        {screen === 'workspace' && activeProjectId && (
          <WorkspaceView projectId={activeProjectId} initialTab={initialTab} onBack={goHome} />
        )}
      </div>
    </ToastProvider>
  )
}

import { useState } from 'react'
import { HomeView } from './views/HomeView'
import { WorkspaceView } from './views/WorkspaceView'
import { useProjectStore } from './store/projectStore'
import { useBackendEvents } from './hooks/useBackendEvents'
import { ToastProvider } from './components/ToastProvider'

type Screen = 'home' | 'workspace'

export default function App() {
  useBackendEvents()
  const [screen, setScreen] = useState<Screen>('home')
  const [activeProjectId, setActiveProjectId] = useState<string | null>(null)
  const { createProject } = useProjectStore()

  function openProject(projectId: string) {
    setActiveProjectId(projectId)
    setScreen('workspace')
  }

  async function handleNewProject(datasetId?: string) {
    const project = await createProject('New Project')
    // datasetId from drop-on-home is handled by workspace on open
    void datasetId
    openProject(project.id)
  }

  function goHome() {
    setScreen('home')
    setActiveProjectId(null)
  }

  return (
    <ToastProvider>
      <div className="h-full flex flex-col overflow-hidden">
        {screen === 'home' && (
          <HomeView onOpenProject={openProject} onNewProject={handleNewProject} />
        )}
        {screen === 'workspace' && activeProjectId && (
          <WorkspaceView projectId={activeProjectId} onBack={goHome} />
        )}
      </div>
    </ToastProvider>
  )
}


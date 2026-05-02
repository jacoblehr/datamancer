import { useState } from 'react'
import { HomeView } from './views/HomeView'
import { WorkflowView } from './views/WorkflowView'
import { useWorkflowStore } from './store/workflowStore'
import { useDatasetStore } from './store/datasetStore'
import { useBackendEvents } from './hooks/useBackendEvents'

type Screen = 'home' | 'workflow'

export default function App() {
  useBackendEvents()
  const [screen, setScreen] = useState<Screen>('home')
  const [activeWorkflowId, setActiveWorkflowId] = useState<string | null>(null)
  const { createWorkflow } = useWorkflowStore()
  const { setActiveDataset } = useDatasetStore()

  function openWorkflow(workflowId: string) {
    setActiveWorkflowId(workflowId)
    setScreen('workflow')
  }

  async function handleNewWorkflow(datasetId?: string) {
    const wf = await createWorkflow('New Workflow')
    if (datasetId) setActiveDataset(datasetId)
    openWorkflow(wf.id)
  }

  function goHome() {
    setScreen('home')
    setActiveWorkflowId(null)
  }

  return (
    <div className="h-full flex flex-col overflow-hidden">
      {screen === 'home' && (
        <HomeView onOpenWorkflow={openWorkflow} onNewWorkflow={handleNewWorkflow} />
      )}
      {screen === 'workflow' && activeWorkflowId && (
        <WorkflowView workflowId={activeWorkflowId} onBack={goHome} />
      )}
    </div>
  )
}


import { useState } from 'react'
import { HomeView } from './views/HomeView'
import { WorkflowView } from './views/WorkflowView'
import type { Workflow } from './types'

type Screen = 'home' | 'workflow'

export default function App() {
  const [screen, setScreen] = useState<Screen>('home')
  const [activeWorkflow, setActiveWorkflow] = useState<Workflow | null>(null)

  function openWorkflow(wf: Workflow) {
    setActiveWorkflow(wf)
    setScreen('workflow')
  }

  function goHome() {
    setScreen('home')
    setActiveWorkflow(null)
  }

  return (
    <div className="h-full flex flex-col overflow-hidden">
      {screen === 'home' && <HomeView onOpenWorkflow={openWorkflow} />}
      {screen === 'workflow' && activeWorkflow && (
        <WorkflowView workflow={activeWorkflow} onBack={goHome} />
      )}
    </div>
  )
}

import { useState, type ReactNode } from 'react'
import { X } from 'lucide-react'
import { ContractEditor } from '../../components/ContractEditor'
import { useToast } from '../../components/ToastProvider'
import { workflowApi } from '../../api/workflow'
import type { Dataset, Run, Workflow } from '../../types'
import { RunsPanel } from './RunsPanel'
import { AutomationPanel } from './AutomationPanel'
import { RecipePanel } from './RecipePanel'
import { INSPECTORS } from './WorkflowToolbar'
import type { Inspector } from './workbenchModes'

export function WorkflowInspector({ inspector, workflow: wf, primary, referenceIds, references, run, trackedRun, logs, acceptWorkflow, publishOutput,
  onOpenDataset, onExportDataset, onAutomatedRun, onCopied, onClose, compareStepIds, onOpenFindings, runLocked, onReplay }: {
  inspector: Inspector
  workflow: Workflow
  primary: Dataset | undefined
  referenceIds: string[]
  references: ReadonlyArray<readonly [string, Dataset | undefined]>
  run: Run | null
  trackedRun: Run | null
  logs: string[]
  acceptWorkflow: (workflow: Workflow) => void
  publishOutput: ReactNode
  onOpenDataset: (id: string, title: string) => void
  onExportDataset: (id: string) => void
  onAutomatedRun: () => void
  onCopied: () => void
  onClose: () => void
  compareStepIds?: string[]
  onOpenFindings?: (run: Run, stepId: string) => void
  runLocked: boolean
  onReplay: (runId: string) => Promise<void>
}) {
  const [contractSelection, setContractSelection] = useState('')
  const toast = useToast()
  let content: React.ReactNode = null
  if (inspector === 'contract') {
    const contracts = wf.inputContracts ?? []
    const contract = contracts.find((input) => input.id === contractSelection)
      ?? contracts.find((input) => !referenceIds.includes(input.id)) ?? contracts[0]
    // Named as the run bar and inputs card name them, not by internal ID.
    const inputLabel = (id: string) => referenceIds.includes(id) ? `Reference ${id}` : 'Primary'
    content = !contract ? (
      <p className="p-3 text-xs text-gray-400">
        No input contract yet. The first run captures it from the selected input; then you can add aliases and
        drift settings here.
      </p>
    ) : (
      <div className="space-y-3 p-3">
        {contracts.length > 1 && (
          <label className="block space-y-1 text-xs text-gray-300">
            <span>Input</span>
            <select className="field-input" value={contract.id} onChange={(e) => setContractSelection(e.target.value)}>
              {contracts.map((input) => <option key={input.id} value={input.id}>{inputLabel(input.id)}</option>)}
            </select>
          </label>
        )}
        <ContractEditor
          key={`${wf.id}:${wf.version}:${contract.id}`}
          contract={contract}
          label={inputLabel(contract.id)}
          onSave={async (schema) => {
            const updated = await workflowApi.updateContractSchema(wf.id, contract.id, schema)
            acceptWorkflow(updated)
            toast.success('Input contract saved')
          }}
        />
      </div>
    )
  } else if (inspector === 'runs') {
    content = (
      <RunsPanel
        publishOutput={publishOutput}
        workflowId={wf.id}
        run={run}
        trackedRun={trackedRun}
        logs={logs}
        onOpenDataset={onOpenDataset}
        onExportDataset={onExportDataset}
        compareStepIds={compareStepIds}
        onOpenFindings={onOpenFindings}
        runLocked={runLocked} onReplay={onReplay}
      />
    )
  } else if (inspector === 'automate') {
    content = <AutomationPanel key={wf.id} workflow={wf} onRan={onAutomatedRun} />
  } else {
    content = (
      <RecipePanel
        workflow={wf}
        primary={primary}
        references={references}
        onCopied={onCopied}
      />
    )
  }
  const meta = INSPECTORS.find((i) => i.id === inspector)!
  return (
    <div className="flex h-full flex-col">
      <div className="flex h-9 flex-none items-center gap-2 border-b border-surface-border px-3">
        <meta.Icon size={13} className="text-gray-400" aria-hidden />
        <h2 className="text-xs font-semibold text-gray-200">{meta.label}</h2>
        <button type="button" className="icon-btn ml-auto h-6 w-6" onClick={onClose} aria-label={`Close ${meta.label}`}>
          <X size={13} aria-hidden />
        </button>
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto">{content}</div>
    </div>
  )
}

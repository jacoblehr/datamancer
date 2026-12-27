import type { ComponentProps } from 'react'
import { TransformView } from '../TransformView'
import { CentreMessage } from './CentreMessage'
import { ReplaceFromInputEditor } from './ReplaceFromInputEditor'
import type { StepCursorState } from '../../hooks/useStepCursor'
import type { Dataset, TransformSpec, Workflow, WorkflowStep } from '../../types'

type Props = {
  workflow: Workflow
  step: WorkflowStep
  /** Unsaved steps do not have a server ID or a saved position yet. */
  draft?: boolean
  allowReplacement?: boolean
  saveDraftReplacement?: ComponentProps<typeof ReplaceFromInputEditor>['saveDraft']
  /** The data flowing into the step. */
  stepInput: StepCursorState
  primaryId: string
  references: Record<string, string>
  projectDatasets: Dataset[]
  /** Resolves a dataset from the loaded cache or the project list. */
  findDataset: (id: string | null | undefined) => Dataset | undefined
  onUpdateStep: (patch: Partial<WorkflowStep>) => Promise<void>
  onSpecChange?: (spec: TransformSpec) => void
  onDirtyChange?: (dirty: boolean) => void
  onReplacementSaved: (workflow: Workflow, inputName: string, referenceId: string) => void
  onCancel: () => void
}

/** The centre pane while a step is being edited. */
export function StepEditorPane({
  workflow, step, draft, allowReplacement = true, saveDraftReplacement, stepInput, primaryId, references, projectDatasets,
  findDataset, onUpdateStep, onSpecChange, onDirtyChange, onReplacementSaved, onCancel,
}: Props) {
  if (!stepInput.datasetId) return <CentreMessage loading={stepInput.loading} error={stepInput.error} />

  // Only a blank step or an existing one can become Replace from input; it
  // has its own editor because it binds a second dataset.
  const canReplaceFromInput = !step.config.op || step.config.op === 'replace_from_input'
  const renderReplaceFromInput = () => {
    // A first step's input is the primary dataset, which may only be in the
    // project list rather than the loaded-dataset cache.
    const input = findDataset(stepInput.datasetId)
    if (stepInput.loading || stepInput.error || !input) {
      const missing = stepInput.loading ? null : 'The input to this step is not available. Choose the workflow input again.'
      return <CentreMessage loading={stepInput.loading} error={stepInput.error ?? missing} />
    }
    return <ReplaceFromInputEditor
      workflow={workflow}
      step={step}
      saveDraft={saveDraftReplacement}
      primaryId={primaryId}
      input={input}
      references={references}
      projectDatasets={projectDatasets}
      onSave={onReplacementSaved}
      onCancel={onCancel}
    />
  }

  return <TransformView
    key={step.id}
    datasetId={stepInput.datasetId}
    step={step}
    draft={draft}
    onUpdateStep={onUpdateStep}
    onSpecChange={onSpecChange}
    onDirtyChange={onDirtyChange}
    renderReplaceFromInput={allowReplacement && canReplaceFromInput ? renderReplaceFromInput : undefined}
  />
}

import { useEffect, useMemo, useRef, useState, type ComponentProps } from 'react'
import { X } from 'lucide-react'
import { useStepCursor } from '../../hooks/useStepCursor'
import type { StepCursor, WorkflowStep } from '../../types'
import { CentreMessage } from './CentreMessage'
import { StepEditorPane } from './StepEditorPane'
import { matchStepTargets, stepTargetConfig, stepTargets, type StepTarget } from './stepDraftCommands'
import { describeConfig } from './stepText'

type Props = Omit<ComponentProps<typeof StepEditorPane>, 'step' | 'stepInput' | 'draft'> & {
  cursor: StepCursor
  index: number
  focusedColumn: string | null
  preset?: StepTarget
}

export function StepCreationPane({ cursor, index, focusedColumn, preset, ...editor }: Props) {
  const { workflow, primaryId, references, findDataset, onCancel } = editor
  const stepInput = useStepCursor(workflow.id, workflow.steps, primaryId, references, cursor)
  const [query, setQuery] = useState('')
  const [choice, setChoice] = useState<StepTarget | null>(null)
  const searchRef = useRef<HTMLInputElement>(null)
  useEffect(() => { searchRef.current?.focus() }, [])

  const input = findDataset(stepInput.datasetId)
  const columns = input?.columns.map(({ name }) => name) ?? []
  const matches = query.trim() ? matchStepTargets(query, stepTargets(columns, focusedColumn)) ?? [] : []
  const target = preset ?? choice ?? (matches.length === 1 ? matches[0] : undefined)
  // A preset comes from the palette's displayed columns. Do not preview or save
  // it against a different schema at the insertion point.
  const missingColumn = target?.column && !columns.includes(target.column)
  const needsChoice = !preset && !choice && matches.length > 1
  const op = target?.op
  const column = target?.column ?? ''
  // The editor treats a new config reference as a form reset. Match results
  // are rebuilt on rerender, so seed the form by the target's values instead.
  const config = useMemo(() => op ? stepTargetConfig({ op, column }) : {}, [op, column])
  const step: WorkflowStep = { id: 'new-step-draft', position: index, type: 'transform', name: 'New step', enabled: true, config }
  const editorKey = target ? JSON.stringify([target.op, target.column]) : 'operation-picker'

  return <section aria-label="New step draft" className="flex h-full min-h-0 flex-col">
    <div className="flex flex-shrink-0 flex-wrap items-center gap-2 border-b border-surface-border p-3">
      <h2 className="text-sm font-semibold">New step · position {index + 1}</h2>
      {!preset && <input ref={searchRef} className="field-input max-w-xs" aria-label="Type a step"
        placeholder='Try "trim" or "uppercase email"' value={query} onChange={(event) => {
          setQuery(event.target.value)
          setChoice(null)
        }} />}
      {preset && <span className="text-xs text-gray-400">{describeConfig(config)}</span>}
      <button type="button" className="icon-btn ml-auto" onClick={onCancel} aria-label="Close step draft"><X size={16} aria-hidden /></button>
    </div>
    <div className="min-h-0 flex-1 overflow-auto">
      {stepInput.loading || stepInput.error || !input ? <CentreMessage loading={stepInput.loading} error={stepInput.error} />
        : needsChoice ? <div className="space-y-2 p-4">
          <p className="text-sm" role="status">Choose the operation and column to preview.</p>
          <div className="flex flex-wrap gap-2">{matches.map((match) => <button type="button" className="btn-secondary text-xs"
            key={JSON.stringify([match.op, match.column])} onClick={() => setChoice(match)}>{describeConfig(stepTargetConfig(match))}</button>)}</div>
        </div>
        : missingColumn || (query.trim() && !target) ? <p role="status" className="p-4 text-sm text-gray-400">
          {missingColumn ? `Column “${target.column}” is not available at this position.` : 'No matching step. Try an operation and column, or clear the search to browse operations.'}
        </p>
        : <StepEditorPane key={editorKey} {...editor} step={step} stepInput={stepInput} draft />}
    </div>
  </section>
}

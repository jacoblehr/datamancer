import { describe, expect, it } from 'vitest'
import { renderToStaticMarkup } from 'react-dom/server'
import { StepStack } from '../../components/StepStack'
import { INITIAL_HISTORY_LIMIT, compareEligible, RunBar } from './RunBar'
import { hasPersistedCompareEvidence } from '../WorkflowView'
import type { Run, WorkflowStep } from '../../types'

const step: WorkflowStep = { id: 'compare-step', type: 'transform', name: 'Compare customers', enabled: true, position: 0, config: { op: 'compare' } }
const run: Run = {
  id: 'run-eligible', workflowId: 'workflow', status: 'succeeded', phase: 'publish', inputFiles: {},
  metrics: { rowsIn: 2, rowsOut: 2, duration: 0 }, startedAt: '2026-01-01T00:00:00Z',
  compareSummaries: { [step.id]: { stepId: step.id, expectedRows: 2, actualRows: 2, expectedUniqueKeys: 2, actualUniqueKeys: 2, expectedDuplicateKeys: 0, actualDuplicateKeys: 0, expectedNullKeys: 0, actualNullKeys: 0, matched: 1, discrepant: 1, missing: 0, unexpected: 0, tolerated: 0, fieldsCompared: 1 } },
}

const commonStackProps = {
  steps: [step], activeStepId: null, onSelect: () => undefined, onToggle: () => undefined,
  onRemove: () => undefined, onReorder: () => undefined,
}

describe('compare entry points', () => {
  it('exposes the step-stack findings action only for an eligible saved run', () => {
    const eligible = renderToStaticMarkup(<StepStack {...commonStackProps} compareRun={run} onOpenFindings={() => undefined} />)
    const ineligible = renderToStaticMarkup(<StepStack {...commonStackProps} compareRun={{ ...run, compareSummaries: undefined }} onOpenFindings={() => undefined} />)
    expect(eligible).toContain('Open findings')
    expect(ineligible).not.toContain('Open findings')
  })

  it('keeps eligibility tied to persisted compare summaries and bounds history at 50', () => {
    expect(INITIAL_HISTORY_LIMIT).toBe(50)
    expect(compareEligible(run, [step.id])).toBe(true)
    expect(compareEligible({ ...run, compareSummaries: undefined }, [step.id])).toBe(false)
    expect(compareEligible({ ...run, status: 'failed' }, [step.id])).toBe(true)
    expect(compareEligible({ ...run, status: 'running' }, [step.id])).toBe(false)
  })

  it('replaces the selected compare run only when persisted compare evidence exists', () => {
    expect(hasPersistedCompareEvidence(run, [step.id])).toBe(true)
    expect(hasPersistedCompareEvidence({ ...run, compareSummaries: undefined }, [step.id])).toBe(false)
    expect(hasPersistedCompareEvidence({ ...run, compareSummaries: {} }, [step.id])).toBe(false)
  })

  it('exposes the run-bar findings action with the persisted run context', () => {
    const eligible = renderToStaticMarkup(<RunBar run={run} compareStepIds={[step.id]} onOpenDetails={() => undefined} onOpenFindings={() => undefined} />)
    const partial = renderToStaticMarkup(<RunBar run={{ ...run, status: 'failed' }} compareStepIds={[step.id]} onOpenDetails={() => undefined} onOpenFindings={() => undefined} />)
    expect(eligible).toContain('Open findings')
    expect(partial).toContain('Open findings')
    expect(partial).toContain('Could not verify')
    expect(eligible).toContain('Succeeded')
  })

  it('offers cancel only while a run is running and cancellable', () => {
    const running = { ...run, status: 'running' as const, phase: 'execute' as const }
    expect(renderToStaticMarkup(<RunBar run={running} onOpenDetails={() => undefined} onCancel={() => undefined} />)).toContain('Cancel run')
    expect(renderToStaticMarkup(<RunBar run={running} onOpenDetails={() => undefined} />)).not.toContain('Cancel run')
    expect(renderToStaticMarkup(<RunBar run={run} onOpenDetails={() => undefined} onCancel={() => undefined} />)).not.toContain('Cancel run')
  })
})

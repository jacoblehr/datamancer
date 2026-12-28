import { hasCompareEvidence, verificationVerdict } from '../../lib/verification'
import type { FindingRow, Run } from '../../types'

export interface PendingRerun {
  originRunId: string
  stepId: string
  inputContextKey: string
}

export interface InvestigationState {
  selectedCompareRun: Run | null
  historicalRunSelected: boolean
  selectedCompareStepId: string | null
  originFinding: FindingRow | null
  originRunId: string | null
  inputContextKey: string
  pendingRerun: PendingRerun | null
  resetToDefault: boolean
}

export type InvestigationAction =
  | { type: 'NEW_TERMINAL_RUN'; run: Run; source: 'submitted' | 'discovered' }
  | { type: 'SELECT_HISTORICAL_RUN'; run: Run; stepId: string }
  | { type: 'SELECT_STEP'; stepId: string; latestRun: Run | null }
  | { type: 'INPUT_CONTEXT_CHANGED'; inputContextKey: string }
  | { type: 'RERUN_REQUESTED'; originFinding: FindingRow; originRunId: string; stepId: string; inputContextKey: string }

export function initialInvestigationState(inputContextKey: string): InvestigationState {
  return {
    selectedCompareRun: null,
    historicalRunSelected: false,
    selectedCompareStepId: null,
    originFinding: null,
    originRunId: null,
    inputContextKey,
    pendingRerun: null,
    resetToDefault: false,
  }
}

/**
 * Render-time boundary for reducer-owned compare evidence. React effects update
 * the reducer after paint, so a context mismatch must never expose the old
 * selection to a render in the first place.
 */
export function investigationForContext(state: InvestigationState, inputContextKey: string): InvestigationState {
  return state.inputContextKey === inputContextKey
    ? state
    : { ...initialInvestigationState(inputContextKey), resetToDefault: true }
}

export function investigationReducer(state: InvestigationState, action: InvestigationAction): InvestigationState {
  switch (action.type) {
    case 'NEW_TERMINAL_RUN': {
      // Discovery identifies the run record, not a user-requested rerun.
      if (action.source === 'discovered' && state.historicalRunSelected) return state
      const pending = action.source === 'submitted' ? state.pendingRerun : null
      const previousRunId = (pending && action.run.compareSummaries?.[pending.stepId]?.previousRunId) ?? action.run.previousRunId
      const directOrigin = pending && pending.inputContextKey === state.inputContextKey && pending.originRunId === previousRunId
      return {
        ...state,
        selectedCompareRun: action.run,
        historicalRunSelected: false,
        selectedCompareStepId: pending?.stepId ?? state.selectedCompareStepId,
        originFinding: directOrigin ? state.originFinding : null,
        originRunId: directOrigin ? state.originRunId : null,
        pendingRerun: null,
        resetToDefault: false,
      }
    }
    case 'SELECT_HISTORICAL_RUN':
      return {
        ...state,
        selectedCompareRun: action.run,
        historicalRunSelected: true,
        selectedCompareStepId: action.stepId,
        originFinding: null,
        originRunId: null,
        pendingRerun: null,
        resetToDefault: false,
      }
    case 'SELECT_STEP': {
      const changed = state.selectedCompareStepId !== action.stepId
      return {
        ...state,
        selectedCompareRun: state.selectedCompareRun ?? action.latestRun,
        selectedCompareStepId: action.stepId,
        originFinding: changed ? null : state.originFinding,
        originRunId: changed ? null : state.originRunId,
        pendingRerun: changed ? null : state.pendingRerun,
        resetToDefault: false,
      }
    }
    case 'INPUT_CONTEXT_CHANGED':
      if (state.inputContextKey === action.inputContextKey) return state
      return {
        ...initialInvestigationState(action.inputContextKey),
        resetToDefault: true,
      }
    case 'RERUN_REQUESTED':
      return {
        ...state,
        selectedCompareStepId: action.stepId,
        originFinding: action.originFinding,
        originRunId: action.originRunId,
        pendingRerun: { originRunId: action.originRunId, stepId: action.stepId, inputContextKey: action.inputContextKey },
        resetToDefault: false,
      }
  }
}

export function originStatusApplies(run: Run | null, originRunId: string | null | undefined, stepId: string): boolean {
  if (!run || !originRunId || !hasCompareEvidence(run, stepId) || verificationVerdict(run, stepId) === 'Could not verify') return false
  return (run.compareSummaries?.[stepId]?.previousRunId ?? run.previousRunId) === originRunId
}

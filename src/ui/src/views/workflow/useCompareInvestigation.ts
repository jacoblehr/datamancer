import { useCallback, useEffect, useReducer } from 'react'
import type { FindingRow, Run } from '../../types'
import { investigationReducer, initialInvestigationState } from './compareInvestigation'

export function useCompareInvestigation(inputContextKey: string) {
  const [state, dispatch] = useReducer(investigationReducer, inputContextKey, initialInvestigationState)

  useEffect(() => {
    dispatch({ type: 'INPUT_CONTEXT_CHANGED', inputContextKey })
  }, [inputContextKey])

  const selectHistoricalRun = useCallback((run: Run, stepId: string) => {
    dispatch({ type: 'SELECT_HISTORICAL_RUN', run, stepId })
  }, [])
  const selectStep = useCallback((stepId: string, latestRun: Run | null) => {
    dispatch({ type: 'SELECT_STEP', stepId, latestRun })
  }, [])
  const newTerminalRun = useCallback((run: Run, source: 'submitted' | 'discovered') => {
    dispatch({ type: 'NEW_TERMINAL_RUN', run, source })
  }, [])
  const requestRerun = useCallback((originFinding: FindingRow, originRunId: string, stepId: string) => {
    dispatch({ type: 'RERUN_REQUESTED', originFinding, originRunId, stepId, inputContextKey })
  }, [inputContextKey])

  return { ...state, selectHistoricalRun, selectStep, newTerminalRun, requestRerun }
}

import { useCallback, useEffect, useRef, useState } from 'react'
import { describeCalculationError, describeEmptyExpression } from '../lib/errors'
import type { CalculationErrorInfo } from '../lib/errors'
import { calculateExpression } from '../services/calculatorApi'
import type { CalculateResponse } from '../services/calculatorApi'

export type CalculationStatus = 'idle' | 'loading' | 'success' | 'error'

export interface CalculationState {
  status: CalculationStatus
  result: CalculateResponse | null
  error: CalculationErrorInfo | null
}

export interface UseCalculationResult extends CalculationState {
  isCalculating: boolean
  calculate: (expression: string) => void
  reset: () => void
}

const IDLE_STATE: CalculationState = { status: 'idle', result: null, error: null }

/**
 * Owns the calculation lifecycle: idle → loading → success | error.
 *
 * `calculate` aborts any in-flight request and bumps a run id, so overlapping
 * submits and unmounts can never write a stale result. Empty expressions are
 * rejected client-side without touching the network.
 */
export function useCalculation(): UseCalculationResult {
  const [state, setState] = useState<CalculationState>(IDLE_STATE)
  const runIdRef = useRef(0)
  const controllerRef = useRef<AbortController | null>(null)

  const reset = useCallback(() => {
    runIdRef.current += 1
    controllerRef.current?.abort()
    controllerRef.current = null
    setState(IDLE_STATE)
  }, [])

  const calculate = useCallback((expression: string) => {
    const runId = runIdRef.current + 1
    runIdRef.current = runId
    controllerRef.current?.abort()
    controllerRef.current = null

    if (expression.trim() === '') {
      setState({ status: 'error', result: null, error: describeEmptyExpression() })
      return
    }

    const controller = new AbortController()
    controllerRef.current = controller
    const isCurrent = () => runId === runIdRef.current && !controller.signal.aborted

    setState({ status: 'loading', result: null, error: null })

    calculateExpression(expression, { signal: controller.signal })
      .then((response) => {
        if (isCurrent()) {
          setState({ status: 'success', result: response, error: null })
        }
      })
      .catch((error: unknown) => {
        if (isCurrent()) {
          setState({ status: 'error', result: null, error: describeCalculationError(error) })
        }
      })
  }, [])

  useEffect(() => {
    return () => {
      runIdRef.current += 1
      controllerRef.current?.abort()
    }
  }, [])

  return {
    ...state,
    isCalculating: state.status === 'loading',
    calculate,
    reset,
  }
}

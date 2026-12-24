import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react'
import { describeCalculationError, describeValidationIssue } from '../lib/errors'
import type { CalculationErrorInfo } from '../lib/errors'
import { validateExpressionSyntax } from '../lib/expressionValidator'
import { ApiError, calculateExpression } from '../services/calculatorApi'
import type { CalculateResponse } from '../services/calculatorApi'

export type CalculationStatus = 'idle' | 'loading' | 'success' | 'error'

export interface CalculationState {
  status: CalculationStatus
  result: CalculateResponse | null
  error: CalculationErrorInfo | null
}

export interface UseCalculationOptions {
  /** Session API key passed explicitly to the service; never read from env. */
  apiKey: string
  /**
   * Called when the API rejects the key (401). The caller clears the stored
   * key and opens the API key dialog; this hook drops the stale calculation
   * state (the expression itself is preserved by Calculator).
   */
  onUnauthorized?: () => void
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
 * submits and unmounts can never write a stale result. Syntax validation runs
 * in the browser first: invalid or empty expressions become a local error
 * (with a Go-compatible message/position and UTF-16 selection range) and never
 * touch the network. Semantically invalid but syntactically valid expressions
 * still go to the backend, which owns all math and its errors.
 *
 * A 401 from the backend is surfaced through `onUnauthorized` instead of the
 * result area, so the dialog owns the "API key rejected" message. Changing the
 * API key (verified replacement or 401 clearing) discards stale calculation
 * state and aborts anything in flight.
 */
export function useCalculation({ apiKey, onUnauthorized }: UseCalculationOptions): UseCalculationResult {
  const [state, setState] = useState<CalculationState>(IDLE_STATE)
  const runIdRef = useRef(0)
  const controllerRef = useRef<AbortController | null>(null)

  const reset = useCallback(() => {
    runIdRef.current += 1
    controllerRef.current?.abort()
    controllerRef.current = null
    setState(IDLE_STATE)
  }, [])

  const calculate = useCallback(
    (expression: string) => {
      const runId = runIdRef.current + 1
      runIdRef.current = runId
      controllerRef.current?.abort()
      controllerRef.current = null

      // Tokenize/validate the whole expression before any network call. Empty
      // input maps to the friendly prompt; syntax and literal overflow produce
      // local error cards with no HTTP status/code chips.
      const validationIssue = validateExpressionSyntax(expression)
      if (validationIssue) {
        setState({
          status: 'error',
          result: null,
          error: describeValidationIssue(validationIssue, expression),
        })
        return
      }

      const controller = new AbortController()
      controllerRef.current = controller
      const isCurrent = () => runId === runIdRef.current && !controller.signal.aborted

      setState({ status: 'loading', result: null, error: null })

      calculateExpression(expression, { apiKey, signal: controller.signal })
        .then((response) => {
          if (isCurrent()) {
            setState({ status: 'success', result: response, error: null })
          }
        })
        .catch((error: unknown) => {
          if (!isCurrent()) {
            return
          }
          if (error instanceof ApiError && (error.status === 401 || error.code === 'unauthorized')) {
            setState(IDLE_STATE)
            onUnauthorized?.()
            return
          }
          setState({ status: 'error', result: null, error: describeCalculationError(error) })
        })
    },
    [apiKey, onUnauthorized],
  )

  // A key change makes any displayed result or error stale. This runs as a
  // layout effect so stale output is cleared before paint when the dialog
  // closes, and it aborts any request still in flight. The expression is owned
  // by Calculator and is left untouched.
  useLayoutEffect(() => {
    reset()
  }, [apiKey, reset])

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

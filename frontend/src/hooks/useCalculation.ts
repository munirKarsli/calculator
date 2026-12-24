import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react'
import { describeCalculationError, describeLiveValidationIssue, describeValidationIssue } from '../lib/errors'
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
  /**
   * True while a local, expression-caused error is displayed (syntax/literal
   * overflow error or the empty-expression prompt). Calculate is disabled in
   * this state; backend/auth/rate-limit errors do not set it, so retrying a
   * syntactically valid expression remains possible.
   */
  isLocallyInvalid: boolean
  /**
   * Re-validates the expression immediately after every edit (typing, keypad
   * insertion/backspace, Clear). Invalid non-empty input shows a local error
   * without moving the caret; a valid or empty expression clears stale state
   * and aborts any in-flight request. Never sends a request.
   */
  validateExpression: (expression: string) => void
  calculate: (expression: string) => void
  reset: () => void
}

const IDLE_STATE: CalculationState = { status: 'idle', result: null, error: null }

/**
 * Owns the calculation lifecycle: idle → loading → success | error.
 *
 * `calculate` aborts any in-flight request and bumps a run id, so overlapping
 * submits and unmounts can never write a stale result. Syntax validation runs
 * in the browser first:
 *
 *   - After every edit, `validateExpression` checks the expression immediately:
 *     invalid non-empty input shows a local error (Go-compatible
 *     message/position, no caret-moving selection) and disables Calculate;
 *     valid/empty input clears stale state. No network request is made.
 *   - On submit, `calculate` re-validates: invalid or empty input becomes a
 *     local error with a UTF-16 selection range (so Enter/Calculate focuses and
 *     highlights the offending rune) and never touches the network.
 *
 * Semantically invalid but syntactically valid expressions still go to the
 * backend, which owns all math and its errors.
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

  const validateExpression = useCallback((expression: string) => {
    // Any edit supersedes an in-flight request and stale result/error. An
    // empty field returns to idle; whitespace-only input is validated (and
    // shows the friendly "Enter an expression" prompt) once the user has typed
    // something. Live errors deliberately carry no selection range so typing
    // never fights the caret; Enter/Calculate re-validates with a selection.
    runIdRef.current += 1
    controllerRef.current?.abort()
    controllerRef.current = null

    if (expression === '') {
      setState(IDLE_STATE)
      return
    }

    const validationIssue = validateExpressionSyntax(expression)
    if (validationIssue) {
      setState({
        status: 'error',
        result: null,
        error: describeLiveValidationIssue(validationIssue, expression),
      })
      return
    }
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

  const isLocallyInvalid =
    state.status === 'error' &&
    state.error !== null &&
    state.error.inputInvalid &&
    state.error.code === undefined &&
    state.error.status === undefined

  return {
    ...state,
    isCalculating: state.status === 'loading',
    isLocallyInvalid,
    validateExpression,
    calculate,
    reset,
  }
}

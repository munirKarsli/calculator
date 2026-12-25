import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react'
import { describeCalculationError } from '../lib/errors'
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
   * True when the expression is empty/whitespace or fails local syntax
   * validation. Calculate is disabled in this state, but no error message is
   * shown: local validation is silent and only blocks the `=` key. Backend/
   * auth/rate-limit errors do not set it, so retrying a syntactically valid
   * expression remains possible.
   */
  isLocallyInvalid: boolean
  /**
   * Re-validates the expression immediately after every edit (typing, keypad
   * insertion/backspace, Clear) and only updates whether Calculate is blocked;
   * it never renders an error or moves the caret. Any edit clears stale
   * results/errors and aborts an in-flight request. Never sends a request.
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
 * submits and unmounts can never write a stale result. Local validation runs
 * in the browser first, but is deliberately silent:
 *
 *   - After every edit, `validateExpression` checks the expression immediately
 *     and only sets whether Calculate is blocked. Empty/whitespace and
 *     syntactically invalid input disable `=` without showing any error
 *     message, aria-invalid, or selection; any edit clears stale state and
 *     aborts an in-flight request. No network request is made.
 *   - On submit, `calculate` re-validates. An empty/invalid expression simply
 *     leaves `=` blocked and never touches the network or shows a warning.
 *
 * Semantically invalid but syntactically valid expressions still go to the
 * backend, which owns all math and its visible errors (division by zero,
 * domain, overflow, rate limit, network, auth). A backend `invalid_expression`
 * response is suppressed as a silent block so the UI never shows an
 * "Invalid expression" warning box.
 *
 * A 401 from the backend is surfaced through `onUnauthorized` instead of the
 * result area, so the dialog owns the "API key rejected" message. Changing the
 * API key (verified replacement or 401 clearing) discards stale calculation
 * state and aborts anything in flight.
 */
export function useCalculation({ apiKey, onUnauthorized }: UseCalculationOptions): UseCalculationResult {
  const [state, setState] = useState<CalculationState>(IDLE_STATE)
  // The initial expression is empty, so Calculate starts blocked. Validation
  // effects update this immediately on mount and after every edit.
  const [isLocallyInvalid, setIsLocallyInvalid] = useState(true)
  const runIdRef = useRef(0)
  const controllerRef = useRef<AbortController | null>(null)

  const reset = useCallback(() => {
    runIdRef.current += 1
    controllerRef.current?.abort()
    controllerRef.current = null
    setState(IDLE_STATE)
    setIsLocallyInvalid(false)
  }, [])

  const validateExpression = useCallback((expression: string) => {
    // Any edit supersedes an in-flight request and stale result/error. Empty,
    // whitespace-only, and syntactically invalid input all leave Calculate
    // blocked; nothing is shown to the user and the caret is never moved.
    runIdRef.current += 1
    controllerRef.current?.abort()
    controllerRef.current = null

    const blocked = expression.trim() === '' || validateExpressionSyntax(expression) !== null
    setState(IDLE_STATE)
    setIsLocallyInvalid(blocked)
  }, [])

  const calculate = useCallback(
    (expression: string) => {
      const runId = runIdRef.current + 1
      runIdRef.current = runId
      controllerRef.current?.abort()
      controllerRef.current = null

      // Tokenize/validate locally before any network call. Empty/whitespace
      // and invalid input only keep Calculate blocked: no alert, no error
      // copy, no selection, and no request.
      const blocked = expression.trim() === '' || validateExpressionSyntax(expression) !== null
      if (blocked) {
        setState(IDLE_STATE)
        setIsLocallyInvalid(true)
        return
      }
      setIsLocallyInvalid(false)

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
          if (error instanceof ApiError && error.code === 'invalid_expression') {
            // Local validation mirrors the Go grammar, so this should be
            // unreachable; if the backend still rejects syntax, stay silent and
            // just block Calculate instead of showing an "Invalid expression"
            // warning box.
            setState(IDLE_STATE)
            setIsLocallyInvalid(true)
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
    isLocallyInvalid,
    validateExpression,
    calculate,
    reset,
  }
}

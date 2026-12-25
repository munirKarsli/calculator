import type { CalculationStatus } from '../hooks/useCalculation'
import type { CalculationErrorInfo } from '../lib/errors'
import type { CalculateResponse } from '../services/calculatorApi'
import { ErrorPanel } from './ErrorPanel'

export interface ResultDisplayProps {
  status: CalculationStatus
  result: CalculateResponse | null
  error: CalculationErrorInfo | null
  isCalculating: boolean
}

/** DOM id of the error alert, referenced by the expression field's aria-describedby. */
export const CALCULATION_ERROR_ID = 'calculation-error'

/** Display-only formatting: the API result is shown exactly as received, never recomputed or rounded. */
function formatResult(value: number): string {
  if (Object.is(value, -0)) return '0'
  return String(value)
}

/** design.md auto-scale: >8 chars 36px, >11 chars 28px, >14 chars 22px. */
export function resultSizeClass(value: string): string {
  if (value.length > 14) return 'result-value--22'
  if (value.length > 11) return 'result-value--28'
  if (value.length > 8) return 'result-value--36'
  return ''
}

/**
 * Primary display: 0 when idle, a quiet loading line, the API result, or an
 * inline error annotation. Idle/loading/result live in a polite status region;
 * errors are an assertive sibling alert so they are not double-announced.
 */
export function ResultDisplay({ status, result, error, isCalculating }: ResultDisplayProps) {
  const formatted = result ? formatResult(result.result) : ''

  return (
    <>
      <div
        role="status"
        aria-live="polite"
        aria-busy={isCalculating}
        aria-label="Result"
        className="result-region"
      >
        {status === 'idle' ? <p className="result-value">0</p> : null}
        {status === 'loading' ? <p className="result-loading">Calculating…</p> : null}
        {status === 'success' && result ? (
          <p className={`result-value ${resultSizeClass(formatted)}`.trim()} title={formatted}>
            {formatted}
          </p>
        ) : null}
      </div>

      {status === 'error' && error ? (
        <ErrorPanel id={CALCULATION_ERROR_ID} error={error} className="result-error" />
      ) : null}
    </>
  )
}

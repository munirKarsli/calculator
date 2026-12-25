import type { CalculationStatus } from '../hooks/useCalculation'
import type { CalculationErrorInfo } from '../lib/errors'
import type { CalculateResponse } from '../services/calculatorApi'
import { ErrorPanel } from './ErrorPanel'
import { CheckCircleIcon, LoaderIcon } from './Icons'
import { Kbd } from './Kbd'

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

/**
 * The answer area of the calculator: idle hint, loading spinner, prominent
 * API result with the echoed expression, or a role="alert" error with title,
 * message, hint, and machine-readable code/status.
 */
export function ResultDisplay({ status, result, error, isCalculating }: ResultDisplayProps) {
  return (
    <div className="min-h-[4.5rem] sm:min-h-[6.75rem]">
      {/* Polite live region for idle/loading/result updates. Errors render
          outside it in an assertive role="alert" so they are announced once
          and not duplicated through nested live regions. */}
      <div role="status" aria-live="polite" aria-busy={isCalculating}>
        <div className="flex items-center justify-between gap-3">
          <p className="font-mono text-[11px] font-medium text-ink-soft">Result</p>
          {status === 'success' && result ? (
            <span className="inline-flex items-center gap-1.5 font-mono text-[10px] text-ink-faint">
              <span aria-hidden="true" className="h-1.5 w-1.5 bg-success" />
              From Go API
            </span>
          ) : null}
        </div>

        {status === 'idle' ? (
          <div className="mt-2.5">
            <div aria-hidden="true" className="h-9 w-40 border-b-2 border-ink/15" />
            <p className="mt-3 font-sans text-[13px] leading-relaxed text-ink-soft">
              Your answer will appear here. Type an expression and press <Kbd>Enter</Kbd> or <Kbd>=</Kbd>.
            </p>
          </div>
        ) : null}

        {status === 'loading' ? (
          <div className="mt-3 flex items-center gap-3">
            <LoaderIcon className="h-5 w-5 shrink-0 text-accent motion-safe:animate-spin" />
            <div className="min-w-0">
              <p className="font-serif text-xl font-medium text-ink">Calculating…</p>
              <p className="mt-1 font-sans text-[12.5px] leading-relaxed text-ink-soft">
                Sending your expression to the Go engine.
              </p>
            </div>
          </div>
        ) : null}

        {status === 'success' && result ? (
          <div className="mt-2">
            <p className="tabular break-all font-serif text-[clamp(2rem,9vw,4.15rem)] font-semibold leading-[1.02] tracking-[-0.03em] text-ink">
              {formatResult(result.result)}
            </p>
            <p className="mt-3 flex flex-wrap items-center gap-x-1.5 gap-y-1 font-mono text-[11px] leading-relaxed text-ink-soft">
              <CheckCircleIcon className="h-3.5 w-3.5 shrink-0 text-success" />
              <span className="text-ink-faint">Evaluated</span>
              <span className="break-all text-ink">{result.expression}</span>
            </p>
          </div>
        ) : null}
      </div>

      {status === 'error' && error ? (
        <ErrorPanel id={CALCULATION_ERROR_ID} error={error} className="mt-3" />
      ) : null}
    </div>
  )
}

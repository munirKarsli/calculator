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
    <div className="min-h-[6.5rem]">
      {/* Polite live region for idle/loading/result updates. Errors render
          outside it in an assertive role="alert" so they are announced once
          and not duplicated through nested live regions. */}
      <div role="status" aria-live="polite" aria-busy={isCalculating}>
        <div className="flex items-center justify-between gap-3">
          <p className="font-mono text-[10px] font-medium uppercase tracking-[0.18em] text-teal-300">Result</p>
          {status === 'success' && result ? (
            <span className="inline-flex items-center gap-1.5 font-mono text-[10px] uppercase tracking-[0.12em] text-slate-400">
              <span aria-hidden="true" className="h-1.5 w-1.5 rounded-full bg-teal-300" />
              From Go API
            </span>
          ) : null}
        </div>

        {status === 'idle' ? (
          <div className="mt-2">
            <p aria-hidden="true" className="text-4xl font-semibold leading-none tracking-tight text-slate-600">
              —
            </p>
            <p className="mt-3 text-[13px] leading-relaxed text-slate-400">
              Your answer will appear here. Type an expression and press <Kbd>Enter</Kbd> or <Kbd>=</Kbd>.
            </p>
          </div>
        ) : null}

        {status === 'loading' ? (
          <div className="mt-3 flex items-center gap-3">
            <LoaderIcon className="h-6 w-6 shrink-0 text-teal-300 motion-safe:animate-spin" />
            <div className="min-w-0">
              <p className="text-xl font-medium text-slate-100">Calculating…</p>
              <p className="mt-0.5 text-[13px] leading-relaxed text-slate-400">
                Sending your expression to the Go engine.
              </p>
            </div>
          </div>
        ) : null}

        {status === 'success' && result ? (
          <div className="mt-1.5">
            <p className="break-all text-[clamp(2.1rem,6vw,3.25rem)] font-semibold leading-[1.05] tracking-[-0.03em] text-white tabular-nums">
              {formatResult(result.result)}
            </p>
            <p className="mt-3 flex flex-wrap items-center gap-x-1.5 gap-y-1 font-mono text-[11px] leading-relaxed text-slate-400">
              <CheckCircleIcon className="h-3.5 w-3.5 shrink-0 text-teal-300" />
              <span className="uppercase tracking-[0.12em]">Evaluated</span>
              <span className="break-all text-slate-300">{result.expression}</span>
            </p>
          </div>
        ) : null}
      </div>

      {status === 'error' && error ? (
        <ErrorPanel id={CALCULATION_ERROR_ID} error={error} className="mt-2" />
      ) : null}
    </div>
  )
}

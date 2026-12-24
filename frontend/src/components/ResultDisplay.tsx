import type { CalculationStatus } from '../hooks/useCalculation'
import type { CalculationErrorInfo, CalculationErrorTone } from '../lib/errors'
import type { CalculateResponse } from '../services/calculatorApi'
import { AlertTriangleIcon, CheckCircleIcon, LoaderIcon } from './Icons'
import { Kbd } from './Kbd'

export interface ResultDisplayProps {
  status: CalculationStatus
  result: CalculateResponse | null
  error: CalculationErrorInfo | null
  isCalculating: boolean
}

/** DOM id of the error alert, referenced by the expression field's aria-describedby. */
export const CALCULATION_ERROR_ID = 'calculation-error'

const ERROR_TONES: Record<
  CalculationErrorTone,
  { container: string; icon: string; title: string; message: string; hint: string; chip: string }
> = {
  danger: {
    container: 'border-rose-300/25 bg-rose-400/[0.07]',
    icon: 'text-rose-300',
    title: 'text-rose-50',
    message: 'text-rose-100/90',
    hint: 'text-rose-100/70',
    chip: 'border-rose-200/15 bg-rose-400/[0.06] text-rose-100/80',
  },
  warning: {
    container: 'border-amber-300/25 bg-amber-300/[0.06]',
    icon: 'text-amber-300',
    title: 'text-amber-50',
    message: 'text-amber-50/90',
    hint: 'text-amber-50/70',
    chip: 'border-amber-200/15 bg-amber-300/[0.06] text-amber-50/80',
  },
  info: {
    container: 'border-sky-300/20 bg-sky-300/[0.06]',
    icon: 'text-sky-300',
    title: 'text-sky-50',
    message: 'text-sky-50/90',
    hint: 'text-sky-50/70',
    chip: 'border-sky-200/15 bg-sky-300/[0.06] text-sky-50/80',
  },
}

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

      {status === 'error' && error ? <ErrorAlert error={error} /> : null}
    </div>
  )
}

function ErrorAlert({ error }: { error: CalculationErrorInfo }) {
  const tone = ERROR_TONES[error.tone]
  const meta = [
    error.status !== undefined && error.status > 0 ? `HTTP ${error.status}` : null,
    error.code ?? null,
  ].filter((item): item is string => item !== null)

  return (
    <div
      id={CALCULATION_ERROR_ID}
      role="alert"
      className={`mt-2 flex items-start gap-3 rounded-2xl border p-3.5 sm:p-4 ${tone.container}`}
    >
      <AlertTriangleIcon className={`mt-0.5 h-5 w-5 shrink-0 ${tone.icon}`} />
      <div className="min-w-0">
        <p className={`text-sm font-semibold leading-snug ${tone.title}`}>{error.title}</p>
        <p className={`mt-1 break-words text-[13px] leading-relaxed ${tone.message}`}>{error.message}</p>
        {error.hint ? (
          <p className={`mt-1.5 break-words text-[13px] leading-relaxed ${tone.hint}`}>{error.hint}</p>
        ) : null}
        {meta.length > 0 ? (
          <ul aria-label="Error details" className="mt-2.5 flex flex-wrap items-center gap-1.5">
            {meta.map((item) => (
              <li
                key={item}
                className={`rounded-md border px-1.5 py-0.5 font-mono text-[10px] leading-none ${tone.chip}`}
              >
                {item}
              </li>
            ))}
          </ul>
        ) : null}
      </div>
    </div>
  )
}

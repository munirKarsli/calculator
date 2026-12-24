import type { CalculationErrorInfo, CalculationErrorTone } from '../lib/errors'
import { AlertTriangleIcon } from './Icons'

export interface ErrorPanelProps {
  /** DOM id so the owning field can reference the alert via aria-describedby. */
  id: string
  error: CalculationErrorInfo
  className?: string
}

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

/**
 * Assertive error alert shared by the result area and the API key dialog.
 * Shows title, message, optional hint, and machine-readable HTTP status/code
 * chips (only when present; local validation errors carry neither).
 */
export function ErrorPanel({ id, error, className = '' }: ErrorPanelProps) {
  const tone = ERROR_TONES[error.tone]
  const meta = [
    error.status !== undefined && error.status > 0 ? `HTTP ${error.status}` : null,
    error.code ?? null,
  ].filter((item): item is string => item !== null)

  return (
    <div
      id={id}
      role="alert"
      className={`flex items-start gap-3 rounded-2xl border p-3.5 sm:p-4 ${tone.container} ${className}`.trim()}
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

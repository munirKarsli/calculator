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
    container: 'border-danger/20 border-l-danger bg-danger-soft',
    icon: 'text-danger',
    title: 'text-danger',
    message: 'text-ink',
    hint: 'text-ink-soft',
    chip: 'border-danger/30 bg-paper-light/70 text-danger',
  },
  warning: {
    container: 'border-warning/25 border-l-warning bg-warning-soft',
    icon: 'text-warning',
    title: 'text-warning',
    message: 'text-ink',
    hint: 'text-ink-soft',
    chip: 'border-warning/30 bg-paper-light/70 text-warning',
  },
  info: {
    container: 'border-info/25 border-l-info bg-info-soft',
    icon: 'text-info',
    title: 'text-info',
    message: 'text-ink',
    hint: 'text-ink-soft',
    chip: 'border-info/30 bg-paper-light/70 text-info',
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
      className={`flex items-start gap-3 rounded-[2px] border border-l-4 p-3.5 sm:p-4 ${tone.container} ${className}`.trim()}
    >
      <AlertTriangleIcon className={`mt-0.5 h-[18px] w-[18px] shrink-0 ${tone.icon}`} />
      <div className="min-w-0">
        <p className={`font-serif text-[15px] font-semibold leading-snug ${tone.title}`}>{error.title}</p>
        <p className={`mt-1 break-words font-sans text-[13px] leading-relaxed ${tone.message}`}>
          {error.message}
        </p>
        {error.hint ? (
          <p className={`mt-1.5 break-words font-sans text-[12.5px] leading-relaxed ${tone.hint}`}>
            {error.hint}
          </p>
        ) : null}
        {meta.length > 0 ? (
          <ul aria-label="Error details" className="mt-2.5 flex flex-wrap items-center gap-1.5">
            {meta.map((item) => (
              <li
                key={item}
                className={`rounded-[2px] border px-1.5 py-0.5 font-mono text-[10px] leading-none ${tone.chip}`}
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

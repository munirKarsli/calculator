import type { CalculationErrorInfo } from '../lib/errors'
import { AlertTriangleIcon } from './Icons'

export interface ErrorPanelProps {
  /** DOM id so the owning field can reference the alert via aria-describedby. */
  id: string
  error: CalculationErrorInfo
  className?: string
}

/**
 * Inline error annotation shared by the display and the API key dialog: a
 * short left rule, title, optional backend message, and optional hint. No
 * HTTP/code chips or boxed cards; technical errors remain in the text itself.
 */
export function ErrorPanel({ id, error, className = '' }: ErrorPanelProps) {
  return (
    <div id={id} role="alert" className={`error error--${error.tone} ${className}`.trim()}>
      <AlertTriangleIcon className="error-icon" />
      <div className="error-body">
        <p className="error-title">{error.title}</p>
        <p className="error-message">{error.message}</p>
        {error.hint ? <p className="error-hint">{error.hint}</p> : null}
      </div>
    </div>
  )
}

/**
 * Turns calculator API failures into presentation-ready error details.
 *
 * Calculation errors from the backend (HTTP 400) carry the engine's message,
 * including a 1-based position where relevant; those messages are shown
 * verbatim. Transport/configuration failures get friendly titles, messages,
 * and a concrete next step instead.
 */
import { ApiError, getApiBaseUrl } from '../services/calculatorApi'

export type CalculationErrorTone = 'danger' | 'warning' | 'info'

export interface CalculationErrorInfo {
  tone: CalculationErrorTone
  title: string
  message: string
  hint?: string
  code?: string
  status?: number
  /**
   * True only when the failure is caused by the expression the user typed
   * (empty input, syntax, domain, overflow, too long). The UI uses this to set
   * `aria-invalid` on the expression field; auth, rate-limit, network and
   * server failures leave the field valid while still linking the alert as the
   * field's description.
   */
  inputInvalid: boolean
}

interface ConstraintMessage {
  title: string
  hint: string
  inputInvalid: boolean
}

/**
 * Backend error codes that describe a problem with the expression itself.
 * A Map (not an object literal) keeps lookups safe for arbitrary server codes
 * such as `constructor`, `toString`, or `__proto__`.
 */
const CONSTRAINT_ERRORS = new Map<string, ConstraintMessage>([
  [
    'invalid_expression',
    {
      title: 'Invalid expression',
      hint: 'Check the syntax at the reported position — parentheses, operators, and function calls must be complete.',
      inputInvalid: true,
    },
  ],
  [
    'division_by_zero',
    {
      title: 'Division by zero',
      hint: 'The divisor evaluated to zero. Change the expression so you are not dividing by zero.',
      inputInvalid: true,
    },
  ],
  [
    'domain_error',
    {
      title: 'Math domain error',
      hint: 'Square roots need non-negative values, and negative bases need an integer exponent.',
      inputInvalid: true,
    },
  ],
  [
    'numeric_overflow',
    {
      title: 'Number too large',
      hint: 'The result is outside the range this calculator can represent. Try smaller numbers or split the expression.',
      inputInvalid: true,
    },
  ],
  [
    'invalid_request',
    {
      title: 'Request rejected',
      hint: 'Try re-entering the expression and calculating again.',
      inputInvalid: false,
    },
  ],
  [
    'payload_too_large',
    {
      title: 'Expression too long',
      hint: 'Shorten the expression — the API accepts request bodies up to 16 KiB.',
      inputInvalid: true,
    },
  ],
  [
    'unsupported_media_type',
    {
      title: 'Unsupported request format',
      hint: 'The app sends JSON; check that VITE_API_BASE_URL points at the calculator API.',
      inputInvalid: false,
    },
  ],
])

/** Client-side validation shown when the user submits an empty expression. */
export function describeEmptyExpression(): CalculationErrorInfo {
  return {
    tone: 'info',
    title: 'Enter an expression',
    message: 'Type a calculation first — for example, (5 + 3) * 2.',
    hint: 'Type freely or tap the keypad, then press Enter or =.',
    inputInvalid: true,
  }
}

/** Maps any thrown value from the calculator service to friendly UI copy. */
export function describeCalculationError(error: unknown): CalculationErrorInfo {
  if (!(error instanceof ApiError)) {
    return {
      tone: 'danger',
      title: 'Something went wrong',
      message: 'An unexpected error occurred while calculating. Please try again.',
      hint: 'If it keeps happening, reload the page and check the browser console.',
      inputInvalid: false,
    }
  }

  const base = { code: error.code, status: error.status, inputInvalid: false }

  if (error.code === 'missing_api_key') {
    return {
      ...base,
      tone: 'warning',
      title: 'API key not configured',
      message: 'No calculator API key is configured.',
      hint: 'Copy frontend/.env.example to frontend/.env, set VITE_CALCULATOR_API_KEY, then restart the Vite dev server.',
    }
  }

  if (error.code === 'network_error' || error.status === 0) {
    return {
      ...base,
      tone: 'danger',
      title: 'Cannot reach the API',
      message: error.message,
      hint: 'Make sure the Go backend is running, VITE_API_BASE_URL points at it, and this page origin is listed in CORS_ALLOWED_ORIGINS, then try again.',
    }
  }

  const constraint = CONSTRAINT_ERRORS.get(error.code)
  if (constraint) {
    return {
      ...base,
      tone: 'danger',
      title: constraint.title,
      message: error.message,
      hint: constraint.hint,
      inputInvalid: constraint.inputInvalid,
    }
  }

  if (error.status === 401 || error.code === 'unauthorized') {
    return {
      ...base,
      tone: 'danger',
      title: 'API key rejected',
      message: 'The API rejected the configured key.',
      hint: 'Check that VITE_CALCULATOR_API_KEY in frontend/.env matches CALCULATOR_API_KEY in backend/.env, then restart the Vite dev server.',
    }
  }

  if (error.status === 429 || error.code === 'rate_limit_exceeded') {
    const message =
      error.retryAfterSeconds !== undefined
        ? `Too many requests. Try again in ${error.retryAfterSeconds}s.`
        : 'Too many requests. Wait a moment, then try again.'
    return {
      ...base,
      tone: 'warning',
      title: 'Rate limit reached',
      message,
      hint: 'The API allows a limited number of requests per client IP and refills over time.',
    }
  }

  if (error.code === 'invalid_response') {
    return {
      ...base,
      tone: 'danger',
      title: 'Unexpected response',
      message: 'The API answered, but not with a calculation result.',
      hint: 'Check that VITE_API_BASE_URL points at the calculator API and that the backend is up to date.',
    }
  }

  if (error.status === 404) {
    return {
      ...base,
      tone: 'danger',
      title: 'Endpoint not found',
      message: `The calculator endpoint was not found at ${getApiBaseUrl()}.`,
      hint: 'Check that VITE_API_BASE_URL in frontend/.env points at the calculator API, then restart the Vite dev server.',
    }
  }

  if (error.status === 405) {
    return {
      ...base,
      tone: 'danger',
      title: 'Request method rejected',
      message: `The API rejected POST /api/v1/calculate (HTTP 405): ${error.message}`,
      hint: 'Check that VITE_API_BASE_URL points at the calculator API and that the backend is up to date.',
    }
  }

  if (error.status >= 500 || error.code === 'internal_error') {
    return {
      ...base,
      tone: 'danger',
      title: 'Server error',
      message: 'The API hit an unexpected error while evaluating your expression.',
      hint: 'This is a server-side problem, not your expression. Try again in a moment.',
    }
  }

  return {
    ...base,
    tone: 'danger',
    title: 'Request failed',
    message:
      error.status > 0
        ? `The API returned an error (HTTP ${error.status}): ${error.message}`
        : error.message,
    hint: 'Try again. If it keeps happening, check the backend logs.',
  }
}

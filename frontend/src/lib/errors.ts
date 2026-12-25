/**
 * Turns calculator API failures into presentation-ready error details.
 *
 * Calculation errors from the backend (HTTP 400) carry the engine's message,
 * including a 1-based position where relevant; those messages are shown
 * verbatim. Frontend syntax-validation issues use the same Go messages and
 * positions, without HTTP/code chips. Transport/configuration failures get
 * friendly titles, messages, and a concrete next step instead.
 *
 * The API key is entered in the app and verified via GET /api/v1/ping; copy
 * therefore points at CALCULATOR_API_KEY in backend/.env and the "Update API
 * key" dialog rather than at any Vite environment variable.
 */
import { ApiError, getApiBaseUrl } from '../services/calculatorApi'
import { getIssueSelection } from './expressionValidator'
import type { ExpressionSelection, ExpressionValidationIssue } from './expressionValidator'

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
  /**
   * 1-based Unicode rune position for a local syntax-validation issue (0 for
   * an empty expression). Backend/transport errors leave this unset.
   */
  position?: number
  /**
   * UTF-16 selection range used to focus and highlight the offending rune for
   * local validation issues. Never set for auth, network or backend errors.
   */
  selection?: ExpressionSelection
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
      hint: 'Check the syntax at the reported position. Parentheses, operators, and function calls must be complete.',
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
    'inexact_result',
    {
      title: 'Inexact result',
      hint: 'Float64 cannot represent every integer above 2^53 (9007199254740992). Use smaller integers or split the expression.',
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
      hint: 'Shorten the expression. The API accepts request bodies up to 16 KiB.',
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
    message: 'Type a calculation first, for example (5 + 3) * 2.',
    hint: 'Type freely or tap the keypad, then press Enter or =.',
    inputInvalid: true,
  }
}

/**
 * Maps a frontend syntax-validation issue to UI copy. Validation runs before
 * any request, so these errors carry no HTTP status or backend error code and
 * the result area shows no code chips. The rune position is mapped to a
 * UTF-16 selection range so the expression field can highlight the offending
 * character (or place the caret at the end for EOF/empty issues).
 */
export function describeValidationIssue(
  issue: ExpressionValidationIssue,
  expression: string,
): CalculationErrorInfo {
  const selection = getIssueSelection(expression, issue)

  if (issue.code === 'invalid_expression' && issue.position === 0) {
    // Go reports empty/whitespace-only input as "Expression is empty" at
    // position 0; reuse the friendly prompt shown by the expression field.
    return { ...describeEmptyExpression(), position: issue.position, selection }
  }

  if (issue.code === 'numeric_overflow') {
    return {
      tone: 'danger',
      title: 'Number too large',
      message: issue.message,
      hint: 'Numeric literals must fit in a finite 64-bit float. Use a smaller literal or split the calculation.',
      inputInvalid: true,
      position: issue.position,
      selection,
    }
  }

  return {
    tone: 'danger',
    title: 'Invalid expression',
    message: issue.message,
    hint: 'Check the syntax at the reported position. Parentheses, operators, and function calls must be complete.',
    inputInvalid: true,
    position: issue.position,
    selection,
  }
}

/**
 * Live (on-keystroke) syntax error: the same copy, title, position, and
 * `inputInvalid` flag as `describeValidationIssue`, but without the UTF-16
 * `selection` range. Moving/selecting the caret on every keystroke would fight
 * the user while typing; the selection is applied only when they attempt to
 * submit (Enter or the Calculate key), where the error is re-described with its
 * selection range.
 */
export function describeLiveValidationIssue(
  issue: ExpressionValidationIssue,
  expression: string,
): CalculationErrorInfo {
  const described = describeValidationIssue(issue, expression)
  const live = { ...described }
  delete live.selection
  return live
}

/** Local validation shown inside the API key dialog when the field is blank. */
export function describeEmptyApiKey(): CalculationErrorInfo {
  return {
    tone: 'info',
    title: 'Enter an API key',
    message: 'Type the key that matches CALCULATOR_API_KEY in backend/.env.',
    hint: 'The key is verified with the API before it is stored for this browser session.',
    inputInvalid: true,
  }
}

/** Error shown in the API key dialog after a calculation was rejected with 401. */
export function describeApiKeyRejectedAfterCalculation(): CalculationErrorInfo {
  return {
    tone: 'danger',
    title: 'API key rejected',
    message:
      'The API rejected the stored key. Enter the key that matches CALCULATOR_API_KEY in backend/.env to continue.',
    hint: 'The rejected key was removed from this browser session. Enter a valid key to continue; you can update it later with Update API key.',
    inputInvalid: false,
  }
}

/**
 * Maps a failed GET /api/v1/ping verification to modal copy. 401 marks the
 * key input invalid (the entered key is wrong); transport, rate-limit and
 * server failures keep the existing stored key untouched.
 */
export function describeApiKeyVerificationError(error: unknown): CalculationErrorInfo {
  if (error instanceof ApiError) {
    if (error.code === 'missing_api_key') {
      return describeEmptyApiKey()
    }

    if (error.status === 401 || error.code === 'unauthorized') {
      return {
        tone: 'danger',
        title: 'API key rejected',
        message: 'The API rejected that key.',
        hint: 'Check that the key matches CALCULATOR_API_KEY in backend/.env, then try again.',
        code: error.code,
        status: error.status,
        inputInvalid: true,
      }
    }

    if (error.code === 'invalid_response') {
      return {
        tone: 'danger',
        title: 'Unexpected response',
        message: 'The API answered, but not with a key verification response.',
        hint: 'Check that VITE_API_BASE_URL points at the calculator API and that the backend is up to date.',
        code: error.code,
        status: error.status,
        inputInvalid: false,
      }
    }

    if (error.status === 404) {
      return {
        tone: 'danger',
        title: 'Endpoint not found',
        message: `The API key verification endpoint was not found at ${getApiBaseUrl()}.`,
        hint: 'Check that VITE_API_BASE_URL in frontend/.env points at the calculator API, then restart the Vite dev server.',
        code: error.code,
        status: error.status,
        inputInvalid: false,
      }
    }

    if (error.status === 405) {
      return {
        tone: 'danger',
        title: 'Request method rejected',
        message: `The API rejected GET /api/v1/ping (HTTP 405): ${error.message}`,
        hint: 'Check that VITE_API_BASE_URL points at the calculator API and that the backend is up to date.',
        code: error.code,
        status: error.status,
        inputInvalid: false,
      }
    }

    if (error.status >= 500 || error.code === 'internal_error') {
      return {
        tone: 'danger',
        title: 'Server error',
        message: 'The API hit an unexpected error while verifying the key.',
        hint: 'This is a server-side problem. Try again in a moment.',
        code: error.code,
        status: error.status,
        inputInvalid: false,
      }
    }
  }

  // Network, rate-limit, generic 4xx, and non-ApiError failures share the
  // calculation mapping, whose copy is transport-focused rather than
  // expression-specific.
  return describeCalculationError(error)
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
      message: 'No API key is configured.',
      hint: 'Use Update API key to enter the key that matches CALCULATOR_API_KEY in backend/.env, then try again.',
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
      hint: 'Use Update API key to enter a key that matches CALCULATOR_API_KEY in backend/.env, then try again.',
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

import { beforeEach, describe, expect, it, vi } from 'vitest'
import {
  describeApiKeyRejectedAfterCalculation,
  describeApiKeyVerificationError,
  describeCalculationError,
  describeEmptyApiKey,
  describeEmptyExpression,
  describeLiveValidationIssue,
  describeValidationIssue,
} from './errors'
import { validateExpressionSyntax } from './expressionValidator'
import { ApiError } from '../services/calculatorApi'
import type { ApiErrorInit } from '../services/calculatorApi'

function apiError(init: ApiErrorInit): ApiError {
  return new ApiError(init)
}

beforeEach(() => {
  vi.stubEnv('VITE_API_BASE_URL', 'https://calc.example.test/')
})

describe('describeEmptyExpression', () => {
  it('returns a client-side validation nudge with no API code or status', () => {
    const info = describeEmptyExpression()

    expect(info).toMatchObject({ tone: 'info', title: 'Enter an expression', inputInvalid: true })
    expect(info.message).toMatch(/\(5 \+ 3\) \* 2/)
    expect(info.hint).toMatch(/keypad/i)
    expect(info.code).toBeUndefined()
    expect(info.status).toBeUndefined()
  })
})

describe('describeCalculationError', () => {
  it.each<[string, unknown]>([
    ['an Error', new Error('boom')],
    ['a string', 'boom'],
    ['null', null],
    ['a plain object', { code: 'boom' }],
  ])('maps %s thrown value to a generic error', (_label, thrown) => {
    const info = describeCalculationError(thrown)

    expect(info).toMatchObject({
      tone: 'danger',
      title: 'Something went wrong',
      inputInvalid: false,
    })
    expect(info.code).toBeUndefined()
    expect(info.status).toBeUndefined()
    expect(info.hint).toMatch(/reload/i)
  })

  it('maps missing_api_key to dialog guidance naming CALCULATOR_API_KEY', () => {
    const info = describeCalculationError(
      apiError({ status: 0, code: 'missing_api_key', message: 'No API key is configured. Enter an API key to continue.' }),
    )

    expect(info).toMatchObject({
      tone: 'warning',
      title: 'API key not configured',
      message: 'No API key is configured.',
      code: 'missing_api_key',
      status: 0,
      inputInvalid: false,
    })
    expect(info.hint).toMatch(/Update API key/)
    expect(info.hint).toMatch(/CALCULATOR_API_KEY/)
    expect(info.hint).not.toMatch(/VITE_/)
    expect(info.hint).not.toMatch(/frontend\/\.env\.example/i)
  })

  it('maps invalid_request to request-rejected guidance with the backend message', () => {
    const info = describeCalculationError(
      apiError({
        status: 400,
        code: 'invalid_request',
        message: 'The "expression" field is required',
      }),
    )

    expect(info).toMatchObject({
      tone: 'danger',
      title: 'Request rejected',
      code: 'invalid_request',
      status: 400,
      message: 'The "expression" field is required',
      inputInvalid: false,
    })
    expect(info.hint).toMatch(/re-entering the expression/i)
  })

  it('maps network failures to a start-the-backend hint', () => {
    const info = describeCalculationError(
      apiError({
        status: 0,
        code: 'network_error',
        message: 'Could not reach the API at https://calc.example.test.',
      }),
    )

    expect(info).toMatchObject({
      tone: 'danger',
      title: 'Cannot reach the API',
      code: 'network_error',
      inputInvalid: false,
    })
    expect(info.message).toContain('https://calc.example.test')
    expect(info.hint).toMatch(/make sure the go backend is running/i)
    expect(info.hint).toMatch(/VITE_API_BASE_URL/)
    expect(info.hint).toMatch(/CORS_ALLOWED_ORIGINS/)
  })

  it('maps a 429 without Retry-After to a wait-and-retry message', () => {
    const info = describeCalculationError(
      apiError({
        status: 429,
        code: 'rate_limit_exceeded',
        message: 'Rate limit exceeded. Try again later.',
      }),
    )

    expect(info).toMatchObject({
      tone: 'warning',
      title: 'Rate limit reached',
      code: 'rate_limit_exceeded',
      status: 429,
      inputInvalid: false,
    })
    expect(info.message).toMatch(/too many requests/i)
    expect(info.message).toMatch(/wait a moment/i)
    expect(info.hint).toMatch(/per client IP/i)
  })

  it('includes the retry delay when Retry-After was parsed', () => {
    const info = describeCalculationError(
      apiError({
        status: 429,
        code: 'rate_limit_exceeded',
        message: 'Rate limit exceeded. Try again later.',
        retryAfterSeconds: 30,
      }),
    )

    expect(info.message).toMatch(/try again in 30s/i)
  })

  it('maps 401 to dialog guidance naming CALCULATOR_API_KEY and Update API key, not env vars', () => {
    const info = describeCalculationError(
      apiError({ status: 401, code: 'unauthorized', message: 'Missing or invalid API key' }),
    )

    expect(info).toMatchObject({
      tone: 'danger',
      title: 'API key rejected',
      status: 401,
      inputInvalid: false,
    })
    expect(info.hint).toMatch(/CALCULATOR_API_KEY/)
    expect(info.hint).toMatch(/Update API key/)
    expect(info.hint).not.toMatch(/VITE_/)
    expect(info.hint).not.toMatch(/restart the Vite dev server/i)
  })

  it('maps 500 to a server-side hint', () => {
    const info = describeCalculationError(
      apiError({ status: 500, code: 'internal_error', message: 'Internal server error' }),
    )

    expect(info).toMatchObject({
      tone: 'danger',
      title: 'Server error',
      status: 500,
      inputInvalid: false,
    })
    expect(info.hint).toMatch(/server-side/i)
  })

  it('maps an unknown 400 code to the backend message with status context', () => {
    const info = describeCalculationError(
      apiError({ status: 400, code: 'mystery_code', message: 'A very specific backend message' }),
    )

    expect(info).toMatchObject({
      tone: 'danger',
      title: 'Request failed',
      code: 'mystery_code',
      status: 400,
      inputInvalid: false,
    })
    expect(info.message).toContain('HTTP 400')
    expect(info.message).toContain('A very specific backend message')
  })

  it.each(['constructor', 'toString', '__proto__', 'hasOwnProperty'])(
    'treats the inherited-property code %s as an unknown error code',
    (code) => {
      const info = describeCalculationError(
        apiError({ status: 400, code, message: 'Odd code from a proxy' }),
      )

      expect(info).toMatchObject({
        tone: 'danger',
        title: 'Request failed',
        code,
        status: 400,
        inputInvalid: false,
      })
      expect(info.message).toContain('HTTP 400')
      expect(info.message).toContain('Odd code from a proxy')
      expect(info.hint).toMatch(/check the backend logs/i)
    },
  )

  it.each([
    [401, 'http_error', 'API key rejected', 'danger'],
    [429, 'http_error', 'Rate limit reached', 'warning'],
    [500, 'http_error', 'Server error', 'danger'],
    [503, 'http_error', 'Server error', 'danger'],
    [404, 'http_error', 'Endpoint not found', 'danger'],
  ] as const)(
    'maps HTTP %i with generic code http_error by status to %s',
    (status, code, title, tone) => {
      const info = describeCalculationError(
        apiError({ status, code, message: 'Fallback message from the transport' }),
      )

      expect(info).toMatchObject({ title, tone, status, code, inputInvalid: false })
      expect(info.hint).toBeTruthy()
    },
  )

  it.each([
    ['unauthorized', 400, 'API key rejected', 'danger'],
    ['rate_limit_exceeded', 400, 'Rate limit reached', 'warning'],
    ['internal_error', 400, 'Server error', 'danger'],
  ] as const)('routes a %s code at unexpected HTTP %i to %s', (code, status, title, tone) => {
    const info = describeCalculationError(
      apiError({ status, code, message: 'Odd response from a proxy' }),
    )

    expect(info).toMatchObject({ title, tone, status, code, inputInvalid: false })
    expect(info.hint).toBeTruthy()
  })

  it('maps a status-0 ApiError with an unknown code to the unreachable message', () => {
    const info = describeCalculationError(
      apiError({ status: 0, code: 'transport_unknown', message: 'No response was received.' }),
    )

    expect(info).toMatchObject({
      tone: 'danger',
      title: 'Cannot reach the API',
      message: 'No response was received.',
      code: 'transport_unknown',
      status: 0,
      inputInvalid: false,
    })
    expect(info.hint).toMatch(/make sure the go backend is running/i)
  })

  it('uses the raw message in the final fallback for a non-positive status', () => {
    const info = describeCalculationError(
      apiError({
        status: -1,
        code: 'mystery_transport',
        message: 'Transport failed before a status was known.',
      }),
    )

    expect(info).toMatchObject({
      tone: 'danger',
      title: 'Request failed',
      message: 'Transport failed before a status was known.',
      code: 'mystery_transport',
      status: -1,
      inputInvalid: false,
    })
    expect(info.hint).toMatch(/check the backend logs/i)
  })

  it('falls back to Request failed for an unexpected HTTP status with an unknown code', () => {
    const info = describeCalculationError(
      apiError({ status: 418, code: 'teapot', message: 'Short and stout' }),
    )

    expect(info).toMatchObject({
      tone: 'danger',
      title: 'Request failed',
      code: 'teapot',
      status: 418,
      inputInvalid: false,
    })
    expect(info.message).toBe('The API returned an error (HTTP 418): Short and stout')
    expect(info.hint).toMatch(/check the backend logs/i)
  })

  it('maps a non-JSON 429 with Retry-After by status and shows the delay', () => {
    const info = describeCalculationError(
      apiError({
        status: 429,
        code: 'http_error',
        message: 'The API returned HTTP 429 (Too Many Requests).',
        retryAfterSeconds: 12,
      }),
    )

    expect(info).toMatchObject({
      tone: 'warning',
      title: 'Rate limit reached',
      status: 429,
      inputInvalid: false,
    })
    expect(info.message).toMatch(/try again in 12s/i)
  })

  it('maps payload_too_large and unsupported_media_type to actionable titles', () => {
    const tooLong = describeCalculationError(
      apiError({ status: 413, code: 'payload_too_large', message: 'Request body is too large' }),
    )
    expect(tooLong).toMatchObject({
      title: 'Expression too long',
      message: 'Request body is too large',
      status: 413,
      inputInvalid: true,
    })
    expect(tooLong.hint).toMatch(/16 KiB/)

    const wrongType = describeCalculationError(
      apiError({ status: 415, code: 'unsupported_media_type', message: 'Content-Type must be application/json' }),
    )
    expect(wrongType).toMatchObject({
      title: 'Unsupported request format',
      message: 'Content-Type must be application/json',
      status: 415,
      inputInvalid: false,
    })
  })

  it('maps 404 to a base-URL hint', () => {
    const info = describeCalculationError(
      apiError({ status: 404, code: 'not_found', message: 'Resource not found' }),
    )

    expect(info.title).toBe('Endpoint not found')
    expect(info.message).toContain('https://calc.example.test')
    expect(info.hint).toMatch(/VITE_API_BASE_URL/)
  })

  it('maps 405 to a request-method hint', () => {
    const info = describeCalculationError(
      apiError({ status: 405, code: 'method_not_allowed', message: 'Method not allowed' }),
    )

    expect(info.title).toBe('Request method rejected')
    expect(info.message).toMatch(/HTTP 405/)
  })

  it('maps invalid_response to an unexpected-response hint', () => {
    const info = describeCalculationError(
      apiError({
        status: 200,
        code: 'invalid_response',
        message: 'The API returned a response that the app could not read.',
      }),
    )

    expect(info).toMatchObject({
      tone: 'danger',
      title: 'Unexpected response',
      code: 'invalid_response',
      status: 200,
      inputInvalid: false,
    })
    expect(info.hint).toMatch(/VITE_API_BASE_URL/)
  })

  it('maps inexact_result to precision guidance naming the 2^53 limit', () => {
    const info = describeCalculationError(
      apiError({
        status: 400,
        code: 'inexact_result',
        message: 'Exact integer result is not representable in float64 at position 17',
      }),
    )

    expect(info).toMatchObject({
      tone: 'danger',
      title: 'Inexact result',
      message: 'Exact integer result is not representable in float64 at position 17',
      code: 'inexact_result',
      status: 400,
      inputInvalid: true,
    })
    expect(info.hint).toMatch(/2\^53/)
    expect(info.hint).toMatch(/9007199254740992/)
    expect(info.hint).not.toMatch(/VITE_/)
  })

  it('flags only expression-related failures as invalidating the input', () => {
    expect(describeEmptyExpression().inputInvalid).toBe(true)

    const expressionErrors = [
      apiError({ status: 400, code: 'invalid_expression', message: 'Unexpected token' }),
      apiError({ status: 400, code: 'division_by_zero', message: 'Division by zero at position 3' }),
      apiError({ status: 400, code: 'domain_error', message: 'Square root of a negative number at position 1' }),
      apiError({ status: 400, code: 'numeric_overflow', message: 'Numeric overflow at position 4' }),
      apiError({ status: 400, code: 'inexact_result', message: 'Exact integer result is not representable in float64 at position 17' }),
      apiError({ status: 413, code: 'payload_too_large', message: 'Request body is too large' }),
    ]
    for (const error of expressionErrors) {
      expect(describeCalculationError(error).inputInvalid).toBe(true)
    }

    const serviceErrors = [
      apiError({ status: 400, code: 'invalid_request', message: 'The "expression" field is required' }),
      apiError({ status: 415, code: 'unsupported_media_type', message: 'Content-Type must be application/json' }),
      apiError({ status: 0, code: 'missing_api_key', message: 'No calculator API key is configured.' }),
      apiError({ status: 0, code: 'network_error', message: 'Could not reach the API.' }),
      apiError({ status: 401, code: 'unauthorized', message: 'Missing or invalid API key' }),
      apiError({ status: 429, code: 'rate_limit_exceeded', message: 'Rate limit exceeded. Try again later.' }),
      apiError({ status: 500, code: 'internal_error', message: 'Internal server error' }),
      apiError({ status: 200, code: 'invalid_response', message: 'Unreadable response' }),
      apiError({ status: 404, code: 'not_found', message: 'Resource not found' }),
      apiError({ status: 405, code: 'method_not_allowed', message: 'Method not allowed' }),
      apiError({ status: 400, code: 'mystery_code', message: 'Unknown error code' }),
    ]
    for (const error of serviceErrors) {
      const info = describeCalculationError(error)
      expect(info.inputInvalid).toBe(false)
      expect(info.position).toBeUndefined()
      expect(info.selection).toBeUndefined()
    }
    expect(describeCalculationError(new Error('boom')).inputInvalid).toBe(false)
  })
})

describe('describeValidationIssue', () => {
  it('maps an empty expression to the friendly prompt with a collapsed caret at the end', () => {
    const issue = validateExpressionSyntax('   ')
    expect(issue).not.toBeNull()
    if (!issue) return

    const info = describeValidationIssue(issue, '   ')

    expect(info).toMatchObject({
      tone: 'info',
      title: 'Enter an expression',
      inputInvalid: true,
      position: 0,
      selection: { start: 3, end: 3 },
    })
    expect(info.code).toBeUndefined()
    expect(info.status).toBeUndefined()
  })

  it('maps a syntax error to Invalid expression with the Go message, position, and selection', () => {
    const issue = validateExpressionSyntax('(1 + 2))')
    expect(issue).not.toBeNull()
    if (!issue) return

    const info = describeValidationIssue(issue, '(1 + 2))')

    expect(info).toMatchObject({
      tone: 'danger',
      title: 'Invalid expression',
      message: "Unexpected token ')' at position 8",
      inputInvalid: true,
      position: 8,
      selection: { start: 7, end: 8 },
    })
    expect(info.hint).toMatch(/parentheses, operators, and function calls/i)
    expect(info.code).toBeUndefined()
    expect(info.status).toBeUndefined()
  })

  it('maps a literal overflow to Number too large without HTTP/code context', () => {
    const expression = `${'9'.repeat(309)}`
    const issue = validateExpressionSyntax(expression)
    expect(issue).not.toBeNull()
    if (!issue) return

    const info = describeValidationIssue(issue, expression)

    expect(info).toMatchObject({
      tone: 'danger',
      title: 'Number too large',
      message: 'Number is out of range for float64 at position 1',
      inputInvalid: true,
      position: 1,
      selection: { start: 0, end: 1 },
    })
    expect(info.hint).toMatch(/64-bit float/i)
    expect(info.code).toBeUndefined()
    expect(info.status).toBeUndefined()
  })

  it('maps the rune position of an astral-prefixed expression to the right UTF-16 selection', () => {
    const expression = '𝕏 + @'
    expect(expression.length).toBe(6)
    const issue = validateExpressionSyntax(expression)
    expect(issue).not.toBeNull()
    if (!issue) return

    const info = describeValidationIssue(issue, expression)

    expect(info.position).toBe(5)
    expect(info.selection).toEqual({ start: 5, end: 6 })
    expect(expression.slice(5, 6)).toBe('@')
  })

  it('selects an astral rune with both UTF-16 units', () => {
    const expression = '😀 + 1'
    const issue = validateExpressionSyntax(expression)
    expect(issue).not.toBeNull()
    if (!issue) return

    const info = describeValidationIssue(issue, expression)

    expect(info.position).toBe(1)
    expect(info.selection).toEqual({ start: 0, end: 2 })
  })

  it('collapses the caret at the end for an unexpected-EOF issue', () => {
    const expression = '1 + ('
    const issue = validateExpressionSyntax(expression)
    expect(issue).not.toBeNull()
    if (!issue) return

    const info = describeValidationIssue(issue, expression)

    expect(info.position).toBe(6)
    expect(info.message).toBe('Unexpected end of expression at position 6')
    expect(info.selection).toEqual({ start: 5, end: 5 })
  })
})

describe('describeLiveValidationIssue', () => {
  it('keeps the live error copy/position but drops the selection so typing never moves the caret', () => {
    const expression = '2 + * 3'
    const issue = validateExpressionSyntax(expression)
    expect(issue).not.toBeNull()
    if (!issue) return

    const submitted = describeValidationIssue(issue, expression)
    const live = describeLiveValidationIssue(issue, expression)

    expect(submitted.selection).toEqual({ start: 4, end: 5 })
    expect(live).not.toHaveProperty('selection')
    expect(live).toMatchObject({
      tone: submitted.tone,
      title: 'Invalid expression',
      message: "Unexpected token '*' at position 5",
      hint: submitted.hint,
      inputInvalid: true,
      position: 5,
    })
    expect(live.code).toBeUndefined()
    expect(live.status).toBeUndefined()
  })

  it('keeps the friendly empty prompt without a selection and does not mutate the submit error', () => {
    const expression = '   '
    const issue = validateExpressionSyntax(expression)
    expect(issue).not.toBeNull()
    if (!issue) return

    const submitted = describeValidationIssue(issue, expression)
    const live = describeLiveValidationIssue(issue, expression)

    expect(live).toMatchObject({
      tone: 'info',
      title: 'Enter an expression',
      inputInvalid: true,
      position: 0,
    })
    expect(live).not.toHaveProperty('selection')
    expect(submitted.selection).toEqual({ start: 3, end: 3 })
  })

  it('maps literal overflow live without selection', () => {
    const expression = '9'.repeat(309)
    const issue = validateExpressionSyntax(expression)
    expect(issue).not.toBeNull()
    if (!issue) return

    const live = describeLiveValidationIssue(issue, expression)
    expect(live).toMatchObject({ title: 'Number too large', inputInvalid: true, position: 1 })
    expect(live.message).toMatch(/out of range for float64/i)
    expect(live).not.toHaveProperty('selection')
  })
})

describe('API key dialog copy', () => {
  it('describes an empty key locally without HTTP/code context', () => {
    const info = describeEmptyApiKey()

    expect(info).toMatchObject({
      tone: 'info',
      title: 'Enter an API key',
      inputInvalid: true,
    })
    expect(info.message).toMatch(/CALCULATOR_API_KEY/)
    expect(info.hint).toMatch(/verified/i)
    expect(info.code).toBeUndefined()
    expect(info.status).toBeUndefined()
  })

  it('describes a calculation 401 that cleared the stored key', () => {
    const info = describeApiKeyRejectedAfterCalculation()

    expect(info).toMatchObject({
      tone: 'danger',
      title: 'API key rejected',
      inputInvalid: false,
    })
    expect(info.message).toMatch(/rejected the stored key/i)
    expect(info.message).toMatch(/CALCULATOR_API_KEY/)
    expect(info.hint).toMatch(/removed from this browser session/i)
    expect(info.hint).toMatch(/Enter a valid key to continue/i)
    expect(info.hint).toMatch(/Update API key/)
    expect(info.code).toBeUndefined()
    expect(info.status).toBeUndefined()
  })

  it('maps a verification 401 to API key rejected and marks the key input invalid', () => {
    const info = describeApiKeyVerificationError(
      apiError({ status: 401, code: 'unauthorized', message: 'Missing or invalid API key' }),
    )

    expect(info).toMatchObject({
      tone: 'danger',
      title: 'API key rejected',
      message: 'The API rejected that key.',
      code: 'unauthorized',
      status: 401,
      inputInvalid: true,
    })
    expect(info.hint).toMatch(/CALCULATOR_API_KEY/)
    expect(info.hint).toMatch(/try again/i)
    expect(info.hint).not.toMatch(/Update API key/)
    expect(info.hint).not.toMatch(/VITE_/)
  })

  it('maps a verification 429 to rate-limit guidance, not a bad-key message', () => {
    const info = describeApiKeyVerificationError(
      apiError({
        status: 429,
        code: 'rate_limit_exceeded',
        message: 'Rate limit exceeded. Try again later.',
        retryAfterSeconds: 30,
      }),
    )

    expect(info).toMatchObject({
      tone: 'warning',
      title: 'Rate limit reached',
      message: 'Too many requests. Try again in 30s.',
      status: 429,
      inputInvalid: false,
    })
    expect(info.title).not.toMatch(/rejected/i)
    expect(info.hint).toMatch(/per client IP/i)
  })

  it('maps verification network, 5xx, and malformed-2xx failures without marking input invalid', () => {
    const network = describeApiKeyVerificationError(
      apiError({ status: 0, code: 'network_error', message: 'Could not reach the API at https://calc.example.test.' }),
    )
    expect(network).toMatchObject({ title: 'Cannot reach the API', inputInvalid: false })
    expect(network.hint).toMatch(/go backend is running/i)

    const server = describeApiKeyVerificationError(
      apiError({ status: 500, code: 'internal_error', message: 'Internal server error' }),
    )
    expect(server).toMatchObject({ title: 'Server error', inputInvalid: false })
    expect(server.message).toMatch(/while verifying the key/i)
    expect(server.hint).toMatch(/server-side/i)

    const malformed = describeApiKeyVerificationError(
      apiError({ status: 200, code: 'invalid_response', message: 'The API returned a response that the app could not read.' }),
    )
    expect(malformed).toMatchObject({
      title: 'Unexpected response',
      message: 'The API answered, but not with a key verification response.',
      status: 200,
      inputInvalid: false,
    })
    expect(malformed.hint).toMatch(/VITE_API_BASE_URL/)
  })

  it('uses verification-specific copy for 404 and 405', () => {
    const notFound = describeApiKeyVerificationError(
      apiError({ status: 404, code: 'not_found', message: 'Resource not found' }),
    )
    expect(notFound.message).toMatch(/verification endpoint was not found/i)
    expect(notFound.message).toContain('https://calc.example.test')

    const method = describeApiKeyVerificationError(
      apiError({ status: 405, code: 'method_not_allowed', message: 'Method not allowed' }),
    )
    expect(method.message).toMatch(/GET \/api\/v1\/ping/)
  })

  it('falls back to calculation copy for generic 4xx verification errors and routes by code', () => {
    const generic = describeApiKeyVerificationError(
      apiError({ status: 400, code: 'mystery_code', message: 'Odd proxy response' }),
    )
    expect(generic).toMatchObject({
      title: 'Request failed',
      status: 400,
      code: 'mystery_code',
      inputInvalid: false,
    })
    expect(generic.message).toContain('HTTP 400')
    expect(generic.hint).toMatch(/backend logs/i)

    const internal = describeApiKeyVerificationError(
      apiError({ status: 400, code: 'internal_error', message: 'Odd proxy response' }),
    )
    expect(internal).toMatchObject({ title: 'Server error', status: 400, code: 'internal_error' })
    expect(internal.message).toMatch(/while verifying the key/i)

    const unauthorized = describeApiKeyVerificationError(
      apiError({ status: 400, code: 'unauthorized', message: 'Odd proxy response' }),
    )
    expect(unauthorized).toMatchObject({ title: 'API key rejected', inputInvalid: true })

    const statusOnly = describeApiKeyVerificationError(
      apiError({ status: 401, code: 'http_error', message: 'Unauthorized' }),
    )
    expect(statusOnly).toMatchObject({ title: 'API key rejected', status: 401, inputInvalid: true })
  })

  it('maps a missing key to the empty-key message and unknown throwables to generic copy', () => {
    expect(
      describeApiKeyVerificationError(
        apiError({ status: 0, code: 'missing_api_key', message: 'No API key is configured.' }),
      ),
    ).toMatchObject({ title: 'Enter an API key', inputInvalid: true })

    expect(describeApiKeyVerificationError(new Error('boom'))).toMatchObject({
      title: 'Something went wrong',
      inputInvalid: false,
    })
  })
})

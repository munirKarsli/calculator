import { beforeEach, describe, expect, it, vi } from 'vitest'
import { describeCalculationError, describeEmptyExpression } from './errors'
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
  it('maps unknown thrown values to a generic error', () => {
    const info = describeCalculationError(new Error('boom'))

    expect(info).toMatchObject({
      tone: 'danger',
      title: 'Something went wrong',
      inputInvalid: false,
    })
    expect(info.code).toBeUndefined()
    expect(info.status).toBeUndefined()
    expect(info.hint).toMatch(/reload/i)
  })

  it('maps missing_api_key to configuration guidance', () => {
    const info = describeCalculationError(
      apiError({ status: 0, code: 'missing_api_key', message: 'No calculator API key is configured.' }),
    )

    expect(info).toMatchObject({
      tone: 'warning',
      title: 'API key not configured',
      code: 'missing_api_key',
      status: 0,
      inputInvalid: false,
    })
    expect(info.hint).toMatch(/copy frontend\/\.env\.example/i)
    expect(info.hint).toMatch(/VITE_CALCULATOR_API_KEY/)
    expect(info.hint).toMatch(/restart the Vite dev server/i)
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

  it('maps 401 to env-key guidance naming both variables', () => {
    const info = describeCalculationError(
      apiError({ status: 401, code: 'unauthorized', message: 'Missing or invalid API key' }),
    )

    expect(info).toMatchObject({
      tone: 'danger',
      title: 'API key rejected',
      status: 401,
      inputInvalid: false,
    })
    expect(info.hint).toMatch(/VITE_CALCULATOR_API_KEY/)
    expect(info.hint).toMatch(/CALCULATOR_API_KEY/)
    expect(info.hint).toMatch(/restart the Vite dev server/i)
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

  it('flags only expression-related failures as invalidating the input', () => {
    expect(describeEmptyExpression().inputInvalid).toBe(true)

    const expressionErrors = [
      apiError({ status: 400, code: 'invalid_expression', message: 'Unexpected token' }),
      apiError({ status: 400, code: 'division_by_zero', message: 'Division by zero at position 3' }),
      apiError({ status: 400, code: 'domain_error', message: 'Square root of a negative number at position 1' }),
      apiError({ status: 400, code: 'numeric_overflow', message: 'Numeric overflow at position 4' }),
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
      expect(describeCalculationError(error).inputInvalid).toBe(false)
    }
    expect(describeCalculationError(new Error('boom')).inputInvalid).toBe(false)
  })
})

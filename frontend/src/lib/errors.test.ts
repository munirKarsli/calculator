import { beforeEach, describe, expect, it, vi } from 'vitest'
import { describeCalculationError, describeEmptyExpression } from './errors'
import { ApiError } from '../services/calculatorApi'

function apiError(init: {
  status: number
  code: string
  message: string
  retryAfterSeconds?: number
}): ApiError {
  return new ApiError(init)
}

beforeEach(() => {
  vi.stubEnv('VITE_API_BASE_URL', 'https://calc.example.test/')
})

describe('describeEmptyExpression', () => {
  it('returns a client-side validation nudge with no API code or status', () => {
    const info = describeEmptyExpression()

    expect(info).toMatchObject({ tone: 'info', title: 'Enter an expression' })
    expect(info.message).toMatch(/\(5 \+ 3\) \* 2/)
    expect(info.hint).toMatch(/keypad/i)
    expect(info.code).toBeUndefined()
    expect(info.status).toBeUndefined()
  })
})

describe('describeCalculationError', () => {
  it('maps unknown thrown values to a generic error', () => {
    const info = describeCalculationError(new Error('boom'))

    expect(info).toMatchObject({ tone: 'danger', title: 'Something went wrong' })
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

    expect(info).toMatchObject({ tone: 'danger', title: 'Cannot reach the API', code: 'network_error' })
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

    expect(info).toMatchObject({ tone: 'danger', title: 'API key rejected', status: 401 })
    expect(info.hint).toMatch(/VITE_CALCULATOR_API_KEY/)
    expect(info.hint).toMatch(/CALCULATOR_API_KEY/)
    expect(info.hint).toMatch(/restart the Vite dev server/i)
  })

  it('maps 500 to a server-side hint', () => {
    const info = describeCalculationError(
      apiError({ status: 500, code: 'internal_error', message: 'Internal server error' }),
    )

    expect(info).toMatchObject({ tone: 'danger', title: 'Server error', status: 500 })
    expect(info.hint).toMatch(/server-side/i)
  })

  it('maps an unknown 400 code to the backend message with status context', () => {
    const info = describeCalculationError(
      apiError({ status: 400, code: 'mystery_code', message: 'A very specific backend message' }),
    )

    expect(info).toMatchObject({ tone: 'danger', title: 'Request failed', code: 'mystery_code', status: 400 })
    expect(info.message).toContain('HTTP 400')
    expect(info.message).toContain('A very specific backend message')
  })

  it('maps payload_too_large and unsupported_media_type to actionable titles', () => {
    const tooLong = describeCalculationError(
      apiError({ status: 413, code: 'payload_too_large', message: 'Request body is too large' }),
    )
    expect(tooLong).toMatchObject({
      title: 'Expression too long',
      message: 'Request body is too large',
      status: 413,
    })
    expect(tooLong.hint).toMatch(/16 KiB/)

    const wrongType = describeCalculationError(
      apiError({ status: 415, code: 'unsupported_media_type', message: 'Content-Type must be application/json' }),
    )
    expect(wrongType).toMatchObject({
      title: 'Unsupported request format',
      message: 'Content-Type must be application/json',
      status: 415,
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
      apiError({ status: 200, code: 'invalid_response', message: 'The API returned a response that the app could not read.' }),
    )

    expect(info).toMatchObject({
      tone: 'danger',
      title: 'Unexpected response',
      code: 'invalid_response',
      status: 200,
    })
    expect(info.hint).toMatch(/VITE_API_BASE_URL/)
  })
})

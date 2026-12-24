import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError, calculateExpression, getApiBaseUrl } from './calculatorApi'

const BASE_URL = 'https://api.example.test'
const API_KEY = 'test-calculator-key'
const CALCULATE_URL = `${BASE_URL}/api/v1/calculate`

const fetchMock = vi.fn<typeof fetch>()

function jsonResponse(body: unknown, init: ResponseInit = {}): Response {
  const headers = new Headers(init.headers)
  if (!headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json')
  }
  return new Response(JSON.stringify(body), { ...init, headers })
}

function errorEnvelope(code: string, message: string) {
  return { error: { code, message } }
}

function getUrl(input: Parameters<typeof fetch>[0]): string {
  if (typeof input === 'string') {
    return input
  }
  if (input instanceof URL) {
    return input.toString()
  }
  return input.url
}

function getRequestInit(index = 0): RequestInit {
  const init = fetchMock.mock.calls[index]?.[1]
  if (!init) {
    throw new Error(`fetch call ${index} has no request init`)
  }
  return init
}

function getRequestBody(index = 0): unknown {
  return JSON.parse(String(getRequestInit(index).body))
}

async function captureError(promise: Promise<unknown>): Promise<ApiError> {
  try {
    await promise
  } catch (error) {
    if (error instanceof ApiError) {
      return error
    }
    throw error
  }
  throw new Error('Expected the request to fail, but it resolved.')
}

beforeEach(() => {
  vi.stubEnv('VITE_API_BASE_URL', BASE_URL)
  vi.stubEnv('VITE_CALCULATOR_API_KEY', API_KEY)
  fetchMock.mockReset()
  vi.stubGlobal('fetch', fetchMock)
})

describe('environment configuration', () => {
  it('defaults the base URL to http://localhost:8080', () => {
    vi.stubEnv('VITE_API_BASE_URL', '')
    expect(getApiBaseUrl()).toBe('http://localhost:8080')
  })

  it('trims whitespace and trailing slashes from the base URL', () => {
    vi.stubEnv('VITE_API_BASE_URL', '  https://api.example.test///  ')
    expect(getApiBaseUrl()).toBe('https://api.example.test')
  })

  it('reads the base URL and key lazily at request time', async () => {
    fetchMock
      .mockResolvedValueOnce(jsonResponse({ expression: '1 + 1', result: 2 }))
      .mockResolvedValueOnce(jsonResponse({ expression: '2 + 2', result: 4 }))

    await calculateExpression('1 + 1')

    vi.stubEnv('VITE_API_BASE_URL', 'https://second.example.test/')
    vi.stubEnv('VITE_CALCULATOR_API_KEY', 'second-key')
    await calculateExpression('2 + 2')

    expect(getUrl(fetchMock.mock.calls[0]![0])).toBe(CALCULATE_URL)
    expect(new Headers(getRequestInit(0).headers).get('X-API-Key')).toBe(API_KEY)
    expect(getUrl(fetchMock.mock.calls[1]![0])).toBe('https://second.example.test/api/v1/calculate')
    expect(new Headers(getRequestInit(1).headers).get('X-API-Key')).toBe('second-key')
  })
})

describe('calculateExpression request', () => {
  it('POSTs the expression as JSON with Content-Type, Accept, and X-API-Key headers', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ expression: '(5 + 3) * 2', result: 16 }))

    await expect(calculateExpression('(5 + 3) * 2')).resolves.toEqual({
      expression: '(5 + 3) * 2',
      result: 16,
    })

    expect(fetchMock).toHaveBeenCalledTimes(1)
    const [input, init] = fetchMock.mock.calls[0]!
    expect(getUrl(input)).toBe(CALCULATE_URL)
    expect(init?.method).toBe('POST')
    const headers = new Headers(init?.headers)
    expect(headers.get('Content-Type')).toBe('application/json')
    expect(headers.get('Accept')).toBe('application/json')
    expect(headers.get('X-API-Key')).toBe(API_KEY)
    expect(getRequestBody()).toEqual({ expression: '(5 + 3) * 2' })
  })

  it('returns the API echo and result untouched', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ expression: '  2 + 2  ', result: 987.5 }))

    await expect(calculateExpression('  2 + 2  ')).resolves.toEqual({
      expression: '  2 + 2  ',
      result: 987.5,
    })
  })

  it('uses the default base URL when the environment variable is unset', async () => {
    vi.stubEnv('VITE_API_BASE_URL', '')
    fetchMock.mockResolvedValue(jsonResponse({ expression: '1 + 1', result: 2 }))

    await calculateExpression('1 + 1')

    expect(getUrl(fetchMock.mock.calls[0]![0])).toBe('http://localhost:8080/api/v1/calculate')
  })

  it('passes the abort signal through to fetch', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ expression: '1 + 1', result: 2 }))
    const controller = new AbortController()

    await calculateExpression('1 + 1', { signal: controller.signal })

    expect(getRequestInit().signal).toBe(controller.signal)
  })
})

describe('missing API key', () => {
  it('short-circuits with missing_api_key and configuration guidance without making a request', async () => {
    vi.stubEnv('VITE_CALCULATOR_API_KEY', '   ')

    const error = await captureError(calculateExpression('1 + 1'))

    expect(error).toBeInstanceOf(ApiError)
    expect(error).toMatchObject({ name: 'ApiError', status: 0, code: 'missing_api_key' })
    expect(error.message).toMatch(/copy frontend\/\.env\.example/i)
    expect(error.message).toMatch(/set VITE_CALCULATOR_API_KEY/i)
    expect(error.message).toMatch(/restart the Vite dev server/i)
    expect(fetchMock).not.toHaveBeenCalled()
  })
})

describe('HTTP error mapping', () => {
  it('maps a 401 unauthorized envelope to ApiError without leaking the key', async () => {
    fetchMock.mockResolvedValue(
      jsonResponse(errorEnvelope('unauthorized', 'Missing or invalid API key'), {
        status: 401,
        statusText: 'Unauthorized',
      }),
    )

    const error = await captureError(calculateExpression('1 + 1'))

    expect(error).toBeInstanceOf(ApiError)
    expect(error).toMatchObject({
      name: 'ApiError',
      status: 401,
      code: 'unauthorized',
      message: 'Missing or invalid API key',
    })
    expect(error.message).not.toContain(API_KEY)
  })

  it('maps 400 invalid_expression with the backend message and position verbatim', async () => {
    fetchMock.mockResolvedValue(
      jsonResponse(errorEnvelope('invalid_expression', "Unexpected token ')' at position 6"), {
        status: 400,
        statusText: 'Bad Request',
      }),
    )

    const error = await captureError(calculateExpression('(5 + 3)) * 2'))

    expect(error).toMatchObject({
      status: 400,
      code: 'invalid_expression',
      message: "Unexpected token ')' at position 6",
    })
  })

  it.each([
    ['division_by_zero', 'Division by zero at position 3'],
    ['domain_error', 'Negative base requires an integer exponent at position 6'],
    ['numeric_overflow', 'Numeric overflow at position 4'],
    ['invalid_request', 'The "expression" field is required'],
  ])('maps 400 %s with the backend message verbatim', async (code, message) => {
    fetchMock.mockResolvedValue(
      jsonResponse(errorEnvelope(code, message), { status: 400, statusText: 'Bad Request' }),
    )

    const error = await captureError(calculateExpression('1 / 0'))

    expect(error).toBeInstanceOf(ApiError)
    expect(error).toMatchObject({ status: 400, code, message })
    expect(error.message).not.toContain(API_KEY)
  })

  it('captures Retry-After seconds on 429 responses', async () => {
    fetchMock.mockResolvedValue(
      jsonResponse(errorEnvelope('rate_limit_exceeded', 'Rate limit exceeded. Try again later.'), {
        status: 429,
        statusText: 'Too Many Requests',
        headers: {
          'Retry-After': '30',
          'X-RateLimit-Limit': '60',
          'X-RateLimit-Remaining': '0',
        },
      }),
    )

    const error = await captureError(calculateExpression('1 + 1'))

    expect(error).toMatchObject({
      status: 429,
      code: 'rate_limit_exceeded',
      message: 'Rate limit exceeded. Try again later.',
      retryAfterSeconds: 30,
    })
    expect(error.message).not.toContain(API_KEY)
  })

  it('parses an HTTP-date Retry-After header on 429 responses', async () => {
    const retryAt = new Date(Date.now() + 60_000).toUTCString()
    fetchMock.mockResolvedValue(
      jsonResponse(errorEnvelope('rate_limit_exceeded', 'Rate limit exceeded. Try again later.'), {
        status: 429,
        headers: { 'Retry-After': retryAt },
      }),
    )

    const error = await captureError(calculateExpression('1 + 1'))

    expect(error.status).toBe(429)
    expect(error.code).toBe('rate_limit_exceeded')
    expect(error.retryAfterSeconds).toBeGreaterThanOrEqual(55)
    expect(error.retryAfterSeconds).toBeLessThanOrEqual(60)
  })

  it('maps 500 internal_error to ApiError', async () => {
    fetchMock.mockResolvedValue(
      jsonResponse(errorEnvelope('internal_error', 'Internal server error'), {
        status: 500,
        statusText: 'Internal Server Error',
      }),
    )

    const error = await captureError(calculateExpression('1 + 1'))

    expect(error).toMatchObject({
      status: 500,
      code: 'internal_error',
      message: 'Internal server error',
    })
    expect(error.message).not.toContain(API_KEY)
  })

  it('falls back to a sensible message for non-JSON error bodies', async () => {
    fetchMock.mockResolvedValue(
      new Response('Bad Gateway', {
        status: 502,
        statusText: 'Bad Gateway',
        headers: { 'Content-Type': 'text/plain' },
      }),
    )

    const error = await captureError(calculateExpression('1 + 1'))

    expect(error).toMatchObject({
      status: 502,
      code: 'http_error',
      message: 'The API returned HTTP 502 (Bad Gateway).',
    })
    expect(error.retryAfterSeconds).toBeUndefined()
  })

  it('falls back when an error body is JSON without a valid error envelope', async () => {
    fetchMock.mockResolvedValue(
      jsonResponse({ unexpected: true }, { status: 500, statusText: 'Internal Server Error' }),
    )

    const error = await captureError(calculateExpression('1 + 1'))

    expect(error).toMatchObject({ status: 500, code: 'http_error' })
    expect(error.message).toBe('The API returned HTTP 500 (Internal Server Error).')
  })

  it('maps fetch network failures to network_error with the API base URL', async () => {
    fetchMock.mockRejectedValue(new TypeError('Failed to fetch'))

    const error = await captureError(calculateExpression('1 + 1'))

    expect(error).toBeInstanceOf(ApiError)
    expect(error).toMatchObject({ status: 0, code: 'network_error' })
    expect(error.message).toContain(BASE_URL)
    expect(error.message).toMatch(/could not reach the api/i)
    expect(error.message).not.toContain(API_KEY)
  })

  it('rethrows aborts instead of reporting them as network failures', async () => {
    const abortError = new DOMException('The request was aborted.', 'AbortError')
    fetchMock.mockRejectedValue(abortError)

    await expect(calculateExpression('1 + 1')).rejects.toBe(abortError)
  })

  it.each([
    ['a non-JSON body', new Response('ok', { status: 200, statusText: 'OK' })],
    ['a string result', jsonResponse({ expression: '1 + 1', result: '2' })],
    ['a missing echo', jsonResponse({ result: 2 })],
  ])('rejects a 2xx response with %s as invalid_response', async (_label, response) => {
    fetchMock.mockResolvedValue(response)

    const error = await captureError(calculateExpression('1 + 1'))

    expect(error).toBeInstanceOf(ApiError)
    expect(error).toMatchObject({ status: 200, code: 'invalid_response' })
    expect(error.message).toMatch(/could not read/i)
  })
})

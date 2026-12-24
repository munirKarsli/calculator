import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError, calculateExpression, getApiBaseUrl, verifyApiKey } from './calculatorApi'
import type { CalculateOptions, VerifyApiKeyOptions } from './calculatorApi'

const BASE_URL = 'https://api.example.test'
const API_KEY = 'test-calculator-key'
const CALCULATE_URL = `${BASE_URL}/api/v1/calculate`
const PING_URL = `${BASE_URL}/api/v1/ping`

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

/**
 * A Response whose body read rejects, simulating an abort or stream failure
 * after the status line and headers have already arrived.
 */
function responseWithFailingBody(status: number, statusText: string, error: unknown): Response {
  const response = new Response('ignored body', {
    status,
    statusText,
    headers: { 'Content-Type': 'application/json' },
  })
  vi.spyOn(response, 'text').mockRejectedValue(error)
  return response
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

function getFetchCall(index = 0): Parameters<typeof fetch> {
  const call = fetchMock.mock.calls[index]
  if (!call) {
    throw new Error(`fetch call ${index} was not made`)
  }
  return call
}

function getRequestUrl(index = 0): string {
  return getUrl(getFetchCall(index)[0])
}

function getRequestInit(index = 0): RequestInit {
  const init = getFetchCall(index)[1]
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

/** Calls calculateExpression with the fixture key unless a test overrides it. */
function calculate(expression: string, options: CalculateOptions = { apiKey: API_KEY }) {
  return calculateExpression(expression, options)
}

/** Calls verifyApiKey with the fixture key unless a test overrides it. */
function verify(apiKey = API_KEY, options: VerifyApiKeyOptions = {}) {
  return verifyApiKey(apiKey, options)
}

beforeEach(() => {
  vi.stubEnv('VITE_API_BASE_URL', BASE_URL)
  fetchMock.mockReset()
  vi.stubGlobal('fetch', fetchMock)
})

describe('environment configuration', () => {
  it('defaults the base URL to http://localhost:8080 when unset, blank, or slashes only', () => {
    vi.stubEnv('VITE_API_BASE_URL', '')
    expect(getApiBaseUrl()).toBe('http://localhost:8080')
    vi.stubEnv('VITE_API_BASE_URL', '   ')
    expect(getApiBaseUrl()).toBe('http://localhost:8080')
    vi.stubEnv('VITE_API_BASE_URL', '///')
    expect(getApiBaseUrl()).toBe('http://localhost:8080')
  })

  it('trims whitespace and trailing slashes from the base URL', () => {
    vi.stubEnv('VITE_API_BASE_URL', '  https://api.example.test///  ')
    expect(getApiBaseUrl()).toBe('https://api.example.test')
  })

  it('preserves a path prefix on the base URL while stripping trailing slashes', () => {
    vi.stubEnv('VITE_API_BASE_URL', '  https://gateway.example.test/calc///  ')
    expect(getApiBaseUrl()).toBe('https://gateway.example.test/calc')
  })

  it('reads the base URL lazily and sends the explicitly passed key, trimming it', async () => {
    fetchMock
      .mockResolvedValueOnce(jsonResponse({ expression: '1 + 1', result: 2 }))
      .mockResolvedValueOnce(jsonResponse({ expression: '2 + 2', result: 4 }))

    await calculate('1 + 1', { apiKey: `  ${API_KEY}  ` })

    vi.stubEnv('VITE_API_BASE_URL', 'https://second.example.test/')
    await calculate('2 + 2', { apiKey: 'second-key' })

    expect(getRequestUrl(0)).toBe(CALCULATE_URL)
    expect(new Headers(getRequestInit(0).headers).get('X-API-Key')).toBe(API_KEY)
    expect(getRequestUrl(1)).toBe('https://second.example.test/api/v1/calculate')
    expect(new Headers(getRequestInit(1).headers).get('X-API-Key')).toBe('second-key')
  })
})

describe('calculateExpression request', () => {
  it('POSTs the expression as JSON with Content-Type, Accept, and X-API-Key headers', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ expression: '(5 + 3) * 2', result: 16 }))

    await expect(calculate('(5 + 3) * 2')).resolves.toEqual({
      expression: '(5 + 3) * 2',
      result: 16,
    })

    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(getRequestUrl()).toBe(CALCULATE_URL)
    const init = getRequestInit()
    expect(init.method).toBe('POST')
    expect(init.signal).toBeNull()
    const headers = new Headers(init.headers)
    expect(headers.get('Content-Type')).toBe('application/json')
    expect(headers.get('Accept')).toBe('application/json')
    expect(headers.get('X-API-Key')).toBe(API_KEY)
    expect(getRequestBody()).toEqual({ expression: '(5 + 3) * 2' })
  })

  it('returns the API echo and result untouched, without trimming the expression', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ expression: '  2 + 2  ', result: 987.5 }))

    await expect(calculate('  2 + 2  ')).resolves.toEqual({
      expression: '  2 + 2  ',
      result: 987.5,
    })
    expect(getRequestBody()).toEqual({ expression: '  2 + 2  ' })
  })

  it('uses the default base URL when the environment variable is unset', async () => {
    vi.stubEnv('VITE_API_BASE_URL', '')
    fetchMock.mockResolvedValue(jsonResponse({ expression: '1 + 1', result: 2 }))

    await calculate('1 + 1')

    expect(getRequestUrl()).toBe('http://localhost:8080/api/v1/calculate')
  })

  it('passes the abort signal through to fetch', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ expression: '1 + 1', result: 2 }))
    const controller = new AbortController()

    await calculate('1 + 1', { apiKey: API_KEY, signal: controller.signal })

    expect(getRequestInit().signal).toBe(controller.signal)
  })
})

describe('missing API key', () => {
  it.each(['', '   '])(
    'short-circuits calculateExpression with missing_api_key for key %j without making a request',
    async (apiKey) => {
      const error = await captureError(calculate('1 + 1', { apiKey }))

      expect(error).toBeInstanceOf(ApiError)
      expect(error).toMatchObject({ name: 'ApiError', status: 0, code: 'missing_api_key' })
      expect(error.message).toMatch(/no api key is configured/i)
      expect(error.message).toMatch(/enter an api key/i)
      expect(error.message).not.toMatch(/VITE_/)
      expect(fetchMock).not.toHaveBeenCalled()
    },
  )

  it('short-circuits verifyApiKey with a blank key without making a request', async () => {
    const error = await captureError(verifyApiKey('   '))

    expect(error).toBeInstanceOf(ApiError)
    expect(error).toMatchObject({ status: 0, code: 'missing_api_key' })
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

    const error = await captureError(calculate('1 + 1'))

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

    const error = await captureError(calculate('(1+2))'))

    expect(error).toMatchObject({
      status: 400,
      code: 'invalid_expression',
      message: "Unexpected token ')' at position 6",
    })
    expect(error.message).not.toContain(API_KEY)
  })

  it.each([
    [400, 'division_by_zero', 'Division by zero at position 3'],
    [400, 'domain_error', 'Negative base requires an integer exponent at position 6'],
    [400, 'numeric_overflow', 'Numeric overflow at position 4'],
    [400, 'invalid_request', 'The "expression" field is required'],
    [413, 'payload_too_large', 'Request body is too large'],
    [415, 'unsupported_media_type', 'Content-Type must be application/json'],
  ])('maps HTTP %i %s with the backend message verbatim', async (status, code, message) => {
    fetchMock.mockResolvedValue(jsonResponse(errorEnvelope(code, message), { status }))

    const error = await captureError(calculate('1 / 0'))

    expect(error).toBeInstanceOf(ApiError)
    expect(error).toMatchObject({ status, code, message })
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

    const error = await captureError(calculate('1 + 1'))

    expect(error).toMatchObject({
      status: 429,
      code: 'rate_limit_exceeded',
      message: 'Rate limit exceeded. Try again later.',
      retryAfterSeconds: 30,
    })
    expect(error.message).not.toContain(API_KEY)
  })

  it.each([
    ['a decimal value (rounded up)', '1.5', 2],
    ['a padded whole-second value', ' 30 ', 30],
  ] as const)('parses a usable numeric Retry-After (%s)', async (_label, header, expected) => {
    fetchMock.mockResolvedValue(
      jsonResponse(errorEnvelope('rate_limit_exceeded', 'Rate limit exceeded. Try again later.'), {
        status: 429,
        headers: { 'Retry-After': header },
      }),
    )

    const error = await captureError(calculate('1 + 1'))

    expect(error).toMatchObject({
      status: 429,
      code: 'rate_limit_exceeded',
      retryAfterSeconds: expected,
    })
  })

  it('parses an HTTP-date Retry-After header on 429 responses', async () => {
    const now = Date.parse('2026-01-01T00:00:00Z')
    vi.spyOn(Date, 'now').mockReturnValue(now)
    const retryAt = new Date(now + 60_000).toUTCString()
    fetchMock.mockResolvedValue(
      jsonResponse(errorEnvelope('rate_limit_exceeded', 'Rate limit exceeded. Try again later.'), {
        status: 429,
        headers: { 'Retry-After': retryAt },
      }),
    )

    const error = await captureError(calculate('1 + 1'))

    expect(error.status).toBe(429)
    expect(error.code).toBe('rate_limit_exceeded')
    expect(error.retryAfterSeconds).toBe(60)
  })

  it('rounds a future HTTP-date Retry-After up to whole seconds', async () => {
    const base = Date.parse('2026-01-01T00:00:00Z')
    // 59.6 seconds remain: the hint must round up rather than truncate.
    vi.spyOn(Date, 'now').mockReturnValue(base + 400)
    fetchMock.mockResolvedValue(
      jsonResponse(errorEnvelope('rate_limit_exceeded', 'Rate limit exceeded. Try again later.'), {
        status: 429,
        headers: { 'Retry-After': new Date(base + 60_000).toUTCString() },
      }),
    )

    const error = await captureError(calculate('1 + 1'))

    expect(error.retryAfterSeconds).toBe(60)
  })

  it.each([
    ['a non-numeric, non-date value', 'soon'],
    ['a blank value', '   '],
    ['zero seconds', '0'],
    ['negative seconds', '-5'],
    ['positive Infinity', 'Infinity'],
    ['NaN', 'NaN'],
    ['an overflowing numeric value', '1e309'],
    ['a value beyond the safe-integer range', '9007199254740992'],
    ['an absurdly large finite delay', '1e300'],
    ['an HTTP-date in the past', 'Wed, 21 Oct 2015 07:28:00 GMT'],
  ])('ignores an unusable Retry-After header (%s)', async (_label, header) => {
    fetchMock.mockResolvedValue(
      jsonResponse(errorEnvelope('rate_limit_exceeded', 'Rate limit exceeded. Try again later.'), {
        status: 429,
        headers: { 'Retry-After': header },
      }),
    )

    const error = await captureError(calculate('1 + 1'))

    expect(error).toMatchObject({ status: 429, code: 'rate_limit_exceeded' })
    expect(error.retryAfterSeconds).toBeUndefined()
  })

  it('ignores Retry-After on responses that are not 429', async () => {
    fetchMock.mockResolvedValue(
      jsonResponse(errorEnvelope('internal_error', 'Internal server error'), {
        status: 500,
        headers: { 'Retry-After': '30' },
      }),
    )

    const error = await captureError(calculate('1 + 1'))

    expect(error).toMatchObject({ status: 500, code: 'internal_error' })
    expect(error.retryAfterSeconds).toBeUndefined()
  })

  it('keeps Retry-After for a non-JSON 429 fallback response', async () => {
    fetchMock.mockResolvedValue(
      new Response('<html>Too Many Requests</html>', {
        status: 429,
        statusText: 'Too Many Requests',
        headers: { 'Content-Type': 'text/html', 'Retry-After': '12' },
      }),
    )

    const error = await captureError(calculate('1 + 1'))

    expect(error).toMatchObject({
      status: 429,
      code: 'http_error',
      message: 'The API returned HTTP 429 (Too Many Requests).',
      retryAfterSeconds: 12,
    })
  })

  it('maps 500 internal_error to ApiError', async () => {
    fetchMock.mockResolvedValue(
      jsonResponse(errorEnvelope('internal_error', 'Internal server error'), {
        status: 500,
        statusText: 'Internal Server Error',
      }),
    )

    const error = await captureError(calculate('1 + 1'))

    expect(error).toMatchObject({
      status: 500,
      code: 'internal_error',
      message: 'Internal server error',
    })
    expect(error.message).not.toContain(API_KEY)
  })

  it('omits the status-text parentheses when the response has no reason phrase', async () => {
    fetchMock.mockResolvedValue(new Response('upstream failed', { status: 503 }))

    const error = await captureError(calculate('1 + 1'))

    expect(error).toMatchObject({
      status: 503,
      code: 'http_error',
      message: 'The API returned HTTP 503.',
    })
  })

  it('falls back to a sensible message for non-JSON error bodies', async () => {
    fetchMock.mockResolvedValue(
      new Response('Bad Gateway', {
        status: 502,
        statusText: 'Bad Gateway',
        headers: { 'Content-Type': 'text/plain' },
      }),
    )

    const error = await captureError(calculate('1 + 1'))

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

    const error = await captureError(calculate('1 + 1'))

    expect(error).toMatchObject({ status: 500, code: 'http_error' })
    expect(error.message).toBe('The API returned HTTP 500 (Internal Server Error).')
  })

  it.each([
    [
      'a missing message',
      { error: { code: 'invalid_expression' } },
      'invalid_expression',
      'The API reported "invalid_expression".',
    ],
    [
      'an empty code',
      { error: { code: '   ', message: 'nope' } },
      'http_error',
      'The API returned HTTP 400 (Bad Request).',
    ],
    [
      'a non-object error field',
      { error: 'nope' },
      'http_error',
      'The API returned HTTP 400 (Bad Request).',
    ],
    ['a JSON array body', [], 'http_error', 'The API returned HTTP 400 (Bad Request).'],
    ['a JSON null body', null, 'http_error', 'The API returned HTTP 400 (Bad Request).'],
    ['a JSON string body', 'nope', 'http_error', 'The API returned HTTP 400 (Bad Request).'],
    [
      'a null error field',
      { error: null },
      'http_error',
      'The API returned HTTP 400 (Bad Request).',
    ],
    [
      'an array error field',
      { error: [] },
      'http_error',
      'The API returned HTTP 400 (Bad Request).',
    ],
    [
      'a non-string code',
      { error: { code: 42, message: 'nope' } },
      'http_error',
      'The API returned HTTP 400 (Bad Request).',
    ],
    [
      'a non-string message',
      { error: { code: 'invalid_expression', message: 42 } },
      'invalid_expression',
      'The API reported "invalid_expression".',
    ],
    [
      'a blank message',
      { error: { code: 'invalid_expression', message: '   ' } },
      'invalid_expression',
      'The API reported "invalid_expression".',
    ],
    [
      'a padded code and message',
      { error: { code: '  invalid_expression  ', message: '  Unexpected token  ' } },
      'invalid_expression',
      'Unexpected token',
    ],
    [
      'extra envelope fields',
      { error: { code: 'invalid_expression', message: 'bad syntax', request_id: 'abc' }, request_id: 'abc' },
      'invalid_expression',
      'bad syntax',
    ],
  ])('handles a malformed error envelope (%s)', async (_label, body, code, message) => {
    fetchMock.mockResolvedValue(jsonResponse(body, { status: 400, statusText: 'Bad Request' }))

    const error = await captureError(calculate('1 + 1'))

    expect(error).toBeInstanceOf(ApiError)
    expect(error).toMatchObject({ status: 400, code, message })
    expect(error.message).not.toContain(API_KEY)
  })

  it('maps fetch network failures to network_error with the API base URL', async () => {
    fetchMock.mockRejectedValue(new TypeError('Failed to fetch'))

    const error = await captureError(calculate('1 + 1'))

    expect(error).toBeInstanceOf(ApiError)
    expect(error).toMatchObject({ status: 0, code: 'network_error' })
    expect(error.message).toContain(BASE_URL)
    expect(error.message).toMatch(/could not reach the api/i)
    expect(error.message).not.toContain(API_KEY)
  })

  it.each([
    ['a DOMException', new DOMException('The request was aborted.', 'AbortError')],
    ['an Error named AbortError', Object.assign(new Error('The request was aborted.'), { name: 'AbortError' })],
    ['an abort-like object', { name: 'AbortError' }],
  ] as const)('rethrows %s from fetch instead of reporting a network failure', async (_label, abortError) => {
    fetchMock.mockRejectedValue(abortError)

    await expect(calculate('1 + 1')).rejects.toBe(abortError)
  })

  it('rethrows an AbortError raised while reading a 2xx response body', async () => {
    const abortError = new DOMException('The response body was aborted.', 'AbortError')
    fetchMock.mockResolvedValue(responseWithFailingBody(200, 'OK', abortError))

    await expect(calculate('1 + 1')).rejects.toBe(abortError)
  })

  it('rethrows an AbortError raised while reading an error response body', async () => {
    const abortError = new DOMException('The response body was aborted.', 'AbortError')
    fetchMock.mockResolvedValue(responseWithFailingBody(400, 'Bad Request', abortError))

    await expect(calculate('1 + 1')).rejects.toBe(abortError)
  })

  it('rethrows an Error named AbortError raised while reading a response body', async () => {
    const abortError = Object.assign(new Error('The response body was aborted.'), { name: 'AbortError' })
    fetchMock.mockResolvedValue(responseWithFailingBody(200, 'OK', abortError))

    await expect(calculate('1 + 1')).rejects.toBe(abortError)
  })

  it('maps a non-abort body read failure on a 2xx response to invalid_response', async () => {
    fetchMock.mockResolvedValue(responseWithFailingBody(200, 'OK', new TypeError('stream interrupted')))

    const error = await captureError(calculate('1 + 1'))

    expect(error).toBeInstanceOf(ApiError)
    expect(error).toMatchObject({ status: 200, code: 'invalid_response' })
    expect(error.message).toMatch(/could not read/i)
  })

  it('maps a non-abort body read failure on an error response to http_error', async () => {
    fetchMock.mockResolvedValue(
      responseWithFailingBody(503, 'Service Unavailable', new TypeError('stream interrupted')),
    )

    const error = await captureError(calculate('1 + 1'))

    expect(error).toBeInstanceOf(ApiError)
    expect(error).toMatchObject({
      status: 503,
      code: 'http_error',
      message: 'The API returned HTTP 503 (Service Unavailable).',
    })
    expect(error.retryAfterSeconds).toBeUndefined()
  })

  it.each([
    ['the cache-miss shape (cached:false)', { expression: '1 + 1', result: 2, cached: false }, 2],
    ['the cache-hit shape (cached:true)', { expression: '1 + 1', result: 2, cached: true }, 2],
    ['an unknown additive field', { expression: '1 + 1', result: 2, cached: false, request_id: 'abc' }, 2],
    ['a malformed cached value (tolerated, never surfaced)', { expression: '1 + 1', result: 2, cached: 'yes' }, 2],
    ['a zero result', { expression: '0 - 0', result: 0 }, 0],
  ] as const)('accepts %s and returns only the echoed expression and result', async (_label, body, expected) => {
    fetchMock.mockResolvedValue(jsonResponse(body))

    await expect(calculate('1 + 1')).resolves.toEqual({ expression: body.expression, result: expected })
  })

  it('preserves a negative-zero result from JSON without normalizing it in the transport', async () => {
    fetchMock.mockResolvedValue(
      new Response('{"expression":"-0","result":-0}', {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      }),
    )

    const response = await calculate('-0')

    expect(response.expression).toBe('-0')
    expect(Object.is(response.result, -0)).toBe(true)
  })

  it.each([
    ['a non-JSON body', new Response('ok', { status: 200, statusText: 'OK' })],
    ['an empty body', new Response('', { status: 200, statusText: 'OK' })],
    ['a truncated JSON body', new Response('{"expression":"1 + 1",', { status: 200, headers: { 'Content-Type': 'application/json' } })],
    ['a JSON null payload', jsonResponse(null)],
    ['a JSON array payload', jsonResponse([])],
    ['a JSON string payload', jsonResponse('ok')],
    ['a JSON number payload', jsonResponse(42)],
    ['an empty JSON object', jsonResponse({})],
    ['a non-string echo', jsonResponse({ expression: 42, result: 2 })],
    ['a string result', jsonResponse({ expression: '1 + 1', result: '2' })],
    ['a null result', jsonResponse({ expression: '1 + 1', result: null })],
    ['a boolean result', jsonResponse({ expression: '1 + 1', result: true })],
    ['an array result', jsonResponse({ expression: '1 + 1', result: [2] })],
    ['a missing echo', jsonResponse({ result: 2 })],
    ['a missing result', jsonResponse({ expression: '1 + 1' })],
    [
      'a non-finite result',
      new Response('{"expression":"1 + 1","result":1e999}', {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      }),
    ],
  ])('rejects a 2xx response with %s as invalid_response', async (_label, response) => {
    fetchMock.mockResolvedValue(response)

    const error = await captureError(calculate('1 + 1'))

    expect(error).toBeInstanceOf(ApiError)
    expect(error).toMatchObject({ status: 200, code: 'invalid_response' })
    expect(error.message).toMatch(/could not read/i)
  })
})

describe('verifyApiKey request', () => {
  it('GETs /api/v1/ping with Accept and X-API-Key, and no body or Content-Type', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ message: 'pong' }))

    await expect(verify()).resolves.toEqual({ message: 'pong' })

    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(getRequestUrl()).toBe(PING_URL)
    const init = getRequestInit()
    expect(init.method).toBe('GET')
    expect(init.body).toBeUndefined()
    expect(init.signal).toBeNull()
    const headers = new Headers(init.headers)
    expect(headers.get('Accept')).toBe('application/json')
    expect(headers.get('X-API-Key')).toBe(API_KEY)
    expect(headers.get('Content-Type')).toBeNull()
  })

  it('trims a padded key before sending it', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ message: 'pong' }))

    await verify(`  ${API_KEY}  `)

    expect(new Headers(getRequestInit().headers).get('X-API-Key')).toBe(API_KEY)
  })

  it('passes the abort signal through to fetch', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ message: 'pong' }))
    const controller = new AbortController()

    await verify(API_KEY, { signal: controller.signal })

    expect(getRequestInit().signal).toBe(controller.signal)
  })

  it('uses the default base URL when the environment variable is unset', async () => {
    vi.stubEnv('VITE_API_BASE_URL', '')
    fetchMock.mockResolvedValue(jsonResponse({ message: 'pong' }))

    await verify()

    expect(getRequestUrl()).toBe('http://localhost:8080/api/v1/ping')
  })

  it('maps a 401 rejection to unauthorized without leaking the key', async () => {
    fetchMock.mockResolvedValue(
      jsonResponse(errorEnvelope('unauthorized', 'Missing or invalid API key'), {
        status: 401,
        statusText: 'Unauthorized',
      }),
    )

    const error = await captureError(verify())

    expect(error).toBeInstanceOf(ApiError)
    expect(error).toMatchObject({
      status: 401,
      code: 'unauthorized',
      message: 'Missing or invalid API key',
    })
    expect(error.message).not.toContain(API_KEY)
  })

  it('captures Retry-After on a 429 rejection', async () => {
    fetchMock.mockResolvedValue(
      jsonResponse(errorEnvelope('rate_limit_exceeded', 'Rate limit exceeded. Try again later.'), {
        status: 429,
        statusText: 'Too Many Requests',
        headers: { 'Retry-After': '15' },
      }),
    )

    const error = await captureError(verify())

    expect(error).toMatchObject({
      status: 429,
      code: 'rate_limit_exceeded',
      retryAfterSeconds: 15,
    })
  })

  it('maps a 500 rejection to internal_error', async () => {
    fetchMock.mockResolvedValue(
      jsonResponse(errorEnvelope('internal_error', 'Internal server error'), {
        status: 500,
        statusText: 'Internal Server Error',
      }),
    )

    const error = await captureError(verify())

    expect(error).toMatchObject({ status: 500, code: 'internal_error' })
    expect(error.message).not.toContain(API_KEY)
  })

  it('maps fetch network failures to network_error with the API base URL', async () => {
    fetchMock.mockRejectedValue(new TypeError('Failed to fetch'))

    const error = await captureError(verify())

    expect(error).toBeInstanceOf(ApiError)
    expect(error).toMatchObject({ status: 0, code: 'network_error' })
    expect(error.message).toContain(BASE_URL)
    expect(error.message).not.toContain(API_KEY)
  })

  it('rethrows aborts from fetch instead of reporting network failures', async () => {
    const abortError = new DOMException('The request was aborted.', 'AbortError')
    fetchMock.mockRejectedValue(abortError)

    await expect(verify()).rejects.toBe(abortError)
  })

  it('rethrows an AbortError raised while reading the ping response body', async () => {
    const abortError = new DOMException('The response body was aborted.', 'AbortError')
    fetchMock.mockResolvedValue(responseWithFailingBody(200, 'OK', abortError))

    await expect(verify()).rejects.toBe(abortError)
  })

  it.each([
    ['a non-JSON body', new Response('pong', { status: 200, statusText: 'OK' })],
    ['an empty body', new Response('', { status: 200, statusText: 'OK' })],
    ['a JSON null payload', jsonResponse(null)],
    ['a missing message', jsonResponse({})],
    ['a non-string message', jsonResponse({ message: 42 })],
    ['a blank message', jsonResponse({ message: '   ' })],
    ['a different message', jsonResponse({ message: 'nope' })],
    ['a longer pong message', jsonResponse({ message: 'pong!' })],
    ['a 200 HTML page (misconfigured proxy)', new Response('<html><body>OK</body></html>', { status: 200, headers: { 'Content-Type': 'text/html' } })],
    ['a 200 JSON array', jsonResponse(['pong'])],
  ])('rejects a 2xx ping response with %s as invalid_response', async (_label, response) => {
    fetchMock.mockResolvedValue(response)

    const error = await captureError(verify())

    expect(error).toBeInstanceOf(ApiError)
    expect(error).toMatchObject({ status: 200, code: 'invalid_response' })
    expect(error.message).toMatch(/could not read/i)
    expect(error.message).not.toContain(API_KEY)
  })
})

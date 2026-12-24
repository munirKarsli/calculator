import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError, getApiBaseUrl, getHealth, getPing, isApiKeyConfigured } from './api'

const BASE_URL = 'https://api.example.test'
const API_KEY = 'test-secret-key'

const fetchMock = vi.fn<typeof fetch>()

function jsonResponse(body: unknown, init: ResponseInit = {}): Response {
  const headers = new Headers(init.headers)
  if (!headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json')
  }
  return new Response(JSON.stringify(body), { ...init, headers })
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
  vi.stubEnv('VITE_API_KEY', API_KEY)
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

  it('reports whether an API key is configured without exposing its value', () => {
    expect(isApiKeyConfigured()).toBe(true)
    vi.stubEnv('VITE_API_KEY', '   ')
    expect(isApiKeyConfigured()).toBe(false)
  })
})

describe('getHealth', () => {
  it('calls GET /healthz on the configured base URL without an API key', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ status: 'ok' }))

    await expect(getHealth()).resolves.toEqual({ status: 'ok' })

    expect(fetchMock).toHaveBeenCalledTimes(1)
    const [input, init] = fetchMock.mock.calls[0]!
    expect(getUrl(input)).toBe(`${BASE_URL}/healthz`)
    expect(init?.method).toBe('GET')
    const headers = new Headers(init?.headers)
    expect(headers.has('X-API-Key')).toBe(false)
  })

  it('uses the default base URL when the environment variable is unset', async () => {
    vi.stubEnv('VITE_API_BASE_URL', '')
    fetchMock.mockResolvedValue(jsonResponse({ status: 'ok' }))

    await getHealth()

    expect(getUrl(fetchMock.mock.calls[0]![0])).toBe('http://localhost:8080/healthz')
  })

  it('reads the base URL lazily at request time', async () => {
    fetchMock
      .mockResolvedValueOnce(jsonResponse({ status: 'ok' }))
      .mockResolvedValueOnce(jsonResponse({ status: 'ok' }))

    await getHealth()
    vi.stubEnv('VITE_API_BASE_URL', 'https://second.example.test/')
    await getHealth()

    expect(getUrl(fetchMock.mock.calls[0]![0])).toBe(`${BASE_URL}/healthz`)
    expect(getUrl(fetchMock.mock.calls[1]![0])).toBe('https://second.example.test/healthz')
  })

  it('passes the abort signal through to fetch', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ status: 'ok' }))
    const controller = new AbortController()

    await getHealth({ signal: controller.signal })

    expect(fetchMock.mock.calls[0]![1]?.signal).toBe(controller.signal)
  })

  it('rethrows aborts instead of reporting them as a network failure', async () => {
    const abortError = new DOMException('The request was aborted.', 'AbortError')
    fetchMock.mockRejectedValue(abortError)

    await expect(getHealth()).rejects.toBe(abortError)
  })

  it('rejects a success response with an unreadable payload', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ message: 'pong' }))

    const error = await captureError(getHealth())

    expect(error).toMatchObject({ status: 200, code: 'invalid_response' })
  })
})

describe('getPing', () => {
  it('calls GET /api/v1/ping with the X-API-Key header', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ message: 'pong' }))

    await expect(getPing()).resolves.toEqual({ message: 'pong' })

    expect(fetchMock).toHaveBeenCalledTimes(1)
    const [input, init] = fetchMock.mock.calls[0]!
    expect(getUrl(input)).toBe(`${BASE_URL}/api/v1/ping`)
    expect(init?.method).toBe('GET')
    expect(new Headers(init?.headers).get('X-API-Key')).toBe(API_KEY)
  })

  it('short-circuits with a missing_api_key error and makes no request', async () => {
    vi.stubEnv('VITE_API_KEY', '')

    const error = await captureError(getPing())

    expect(error).toBeInstanceOf(ApiError)
    expect(error).toMatchObject({ name: 'ApiError', status: 0, code: 'missing_api_key' })
    expect(error.message).toMatch(/copy frontend\/\.env\.example/i)
    expect(error.message).toMatch(/set VITE_API_KEY/i)
    expect(error.message).toMatch(/restart the Vite dev server/i)
    expect(fetchMock).not.toHaveBeenCalled()
  })
})

describe('error mapping', () => {
  it('maps a JSON error envelope to ApiError fields without leaking the key', async () => {
    fetchMock.mockResolvedValue(
      jsonResponse(
        { error: { code: 'unauthorized', message: 'Missing or invalid API key' } },
        { status: 401, statusText: 'Unauthorized' },
      ),
    )

    const error = await captureError(getPing())

    expect(error).toBeInstanceOf(ApiError)
    expect(error).toMatchObject({
      name: 'ApiError',
      status: 401,
      code: 'unauthorized',
      message: 'Missing or invalid API key',
    })
    expect(error.message).not.toContain(API_KEY)
  })

  it('captures the Retry-After hint on 429 responses', async () => {
    fetchMock.mockResolvedValue(
      jsonResponse(
        { error: { code: 'rate_limit_exceeded', message: 'Too many requests' } },
        { status: 429, statusText: 'Too Many Requests', headers: { 'Retry-After': '30' } },
      ),
    )

    const error = await captureError(getPing())

    expect(error).toMatchObject({
      status: 429,
      code: 'rate_limit_exceeded',
      message: 'Too many requests',
      retryAfterSeconds: 30,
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

    const error = await captureError(getHealth())

    expect(error).toMatchObject({
      status: 502,
      code: 'http_error',
      message: 'The API returned HTTP 502 (Bad Gateway).',
    })
  })

  it('falls back when an error body is JSON but not a valid error envelope', async () => {
    fetchMock.mockResolvedValue(jsonResponse({ unexpected: true }, { status: 500 }))

    const error = await captureError(getHealth())

    expect(error).toMatchObject({ status: 500, code: 'http_error' })
    expect(error.message).toMatch(/HTTP 500/)
  })

  it('maps fetch network failures to a network_error ApiError', async () => {
    fetchMock.mockRejectedValue(new TypeError('Failed to fetch'))

    const error = await captureError(getHealth())

    expect(error).toBeInstanceOf(ApiError)
    expect(error).toMatchObject({ status: 0, code: 'network_error' })
    expect(error.message).toContain(BASE_URL)
    expect(error.message).toMatch(/make sure the backend is running/i)
  })
})

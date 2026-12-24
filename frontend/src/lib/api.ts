/**
 * Typed client for the Calculator API.
 *
 * Environment variables are read lazily on each request so tests can stub
 * them after this module is imported and so a Vite restart picks up changes.
 * The API key is only ever attached to protected requests; it is never
 * included in error messages or surfaced to the UI.
 */

const DEFAULT_BASE_URL = 'http://localhost:8080'
const HEALTH_PATH = '/healthz'
const PING_PATH = '/api/v1/ping'

export interface HealthResponse {
  status: string
}

export interface PingResponse {
  message: string
}

export interface RequestOptions {
  /** Optional abort signal so callers can cancel in-flight checks. */
  signal?: AbortSignal
}

interface ApiErrorInit {
  status: number
  code: string
  message: string
  retryAfterSeconds?: number
}

/**
 * Error raised for any failed API call. `status` is the HTTP status code, or
 * `0` when no response was received (network failure, missing API key).
 */
export class ApiError extends Error {
  readonly status: number
  readonly code: string
  readonly retryAfterSeconds?: number

  constructor({ status, code, message, retryAfterSeconds }: ApiErrorInit) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
    this.retryAfterSeconds = retryAfterSeconds
  }
}

/** Base URL for the API, read lazily from the environment. */
export function getApiBaseUrl(): string {
  const configured = (import.meta.env.VITE_API_BASE_URL ?? '').trim()
  const base = configured || DEFAULT_BASE_URL
  return base.replace(/\/+$/, '') || DEFAULT_BASE_URL
}

/** Whether an API key is configured. The key itself is never exposed. */
export function isApiKeyConfigured(): boolean {
  return readApiKey().length > 0
}

function readApiKey(): string {
  return (import.meta.env.VITE_API_KEY ?? '').trim()
}

type ResponseParser<T> = (payload: unknown) => T | null

interface RequestConfig {
  headers?: Record<string, string>
  signal?: AbortSignal
}

async function request<T>(path: string, config: RequestConfig, parse: ResponseParser<T>): Promise<T> {
  const url = `${getApiBaseUrl()}${path}`

  let response: Response
  try {
    response = await fetch(url, {
      method: 'GET',
      headers: { Accept: 'application/json', ...config.headers },
      signal: config.signal,
    })
  } catch (error) {
    if (isAbortError(error)) {
      throw error
    }
    throw new ApiError({
      status: 0,
      code: 'network_error',
      message: `Could not reach the API at ${getApiBaseUrl()}. Make sure the backend is running, then try again.`,
    })
  }

  if (!response.ok) {
    throw await toHttpError(response)
  }

  const payload = await readJson(response)
  const parsed = parse(payload)
  if (parsed === null) {
    throw new ApiError({
      status: response.status,
      code: 'invalid_response',
      message: 'The API returned a response that the app could not read.',
    })
  }
  return parsed
}

/** Public health endpoint. Deliberately sends no API key. */
export function getHealth(options: RequestOptions = {}): Promise<HealthResponse> {
  return request(
    HEALTH_PATH,
    { signal: options.signal },
    (payload): HealthResponse | null => {
      if (!isRecord(payload) || typeof payload.status !== 'string') {
        return null
      }
      return { status: payload.status }
    },
  )
}

/**
 * Protected ping endpoint. Sends the configured key as `X-API-Key`.
 * Short-circuits before any network call when no key is configured.
 */
export async function getPing(options: RequestOptions = {}): Promise<PingResponse> {
  const apiKey = readApiKey()
  if (!apiKey) {
    throw new ApiError({
      status: 0,
      code: 'missing_api_key',
      message:
        'No API key is configured. Copy frontend/.env.example to frontend/.env, set VITE_API_KEY, then restart the Vite dev server.',
    })
  }

  return request(
    PING_PATH,
    { headers: { 'X-API-Key': apiKey }, signal: options.signal },
    (payload): PingResponse | null => {
      if (!isRecord(payload) || typeof payload.message !== 'string') {
        return null
      }
      return { message: payload.message }
    },
  )
}

async function toHttpError(response: Response): Promise<ApiError> {
  const payload = await readJson(response)
  const envelope = extractErrorEnvelope(payload)
  const retryAfterSeconds = response.status === 429 ? readRetryAfter(response.headers.get('Retry-After')) : undefined

  if (envelope) {
    return new ApiError({
      status: response.status,
      code: envelope.code,
      message: envelope.message,
      retryAfterSeconds,
    })
  }

  const statusText = response.statusText ? ` (${response.statusText})` : ''
  return new ApiError({
    status: response.status,
    code: 'http_error',
    message: `The API returned HTTP ${response.status}${statusText}.`,
    retryAfterSeconds,
  })
}

async function readJson(response: Response): Promise<unknown> {
  try {
    const text = await response.text()
    if (!text.trim()) {
      return undefined
    }
    return JSON.parse(text) as unknown
  } catch {
    return undefined
  }
}

function extractErrorEnvelope(payload: unknown): { code: string; message: string } | null {
  if (!isRecord(payload) || !isRecord(payload.error)) {
    return null
  }
  const { code, message } = payload.error
  if (typeof code !== 'string' || code.trim().length === 0) {
    return null
  }
  const trimmedCode = code.trim()
  const trimmedMessage = typeof message === 'string' ? message.trim() : ''
  return {
    code: trimmedCode,
    message: trimmedMessage || `The API reported "${trimmedCode}".`,
  }
}

function readRetryAfter(header: string | null): number | undefined {
  if (!header) {
    return undefined
  }
  const seconds = Number(header)
  if (Number.isFinite(seconds)) {
    const rounded = Math.ceil(seconds)
    return rounded > 0 ? rounded : undefined
  }
  const retryAt = Date.parse(header)
  if (Number.isNaN(retryAt)) {
    return undefined
  }
  const remaining = Math.ceil((retryAt - Date.now()) / 1000)
  return remaining > 0 ? remaining : undefined
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function isAbortError(error: unknown): boolean {
  return (
    typeof error === 'object' &&
    error !== null &&
    'name' in error &&
    (error as { name?: unknown }).name === 'AbortError'
  )
}

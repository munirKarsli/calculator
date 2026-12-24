/**
 * Transport layer for the calculator API:
 *   - POST /api/v1/calculate — evaluate an expression (protected)
 *   - GET  /api/v1/ping      — verify an API key     (protected)
 *
 * This module is the only place that talks to the backend. It reads the base
 * URL lazily from the environment, sends the API key explicitly in the
 * `X-API-Key` header on every protected request, and normalises every failure
 * into a typed `ApiError`.
 *
 * The API key is never read from a build-time environment variable and never
 * compiled into the bundle: the user enters it in the API key dialog, it is
 * verified with the ping endpoint, and then kept in sessionStorage. It is
 * still a browser-side credential — anyone with access to the browser can read
 * it — and it is never echoed into error messages.
 */

const DEFAULT_BASE_URL = 'http://localhost:8080'
const CALCULATE_PATH = '/api/v1/calculate'
const PING_PATH = '/api/v1/ping'

const MISSING_API_KEY_MESSAGE = 'No API key is configured. Enter an API key to continue.'

export interface CalculateRequest {
  expression: string
}

export interface CalculateResponse {
  expression: string
  result: number
}

export interface PingResponse {
  message: 'pong'
}

export interface CalculateOptions {
  /** API key entered by the user; sent as X-API-Key. */
  apiKey: string
  /** Optional abort signal so callers can cancel in-flight requests. */
  signal?: AbortSignal
}

export interface VerifyApiKeyOptions {
  /** Optional abort signal so callers can cancel an in-flight verification. */
  signal?: AbortSignal
}

export interface ApiErrorInit {
  status: number
  code: string
  message: string
  retryAfterSeconds?: number
}

/**
 * Error raised for any failed calculator request. `status` is the HTTP status
 * code, or `0` when no response was received (network failure, missing key).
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
    if (retryAfterSeconds !== undefined) {
      this.retryAfterSeconds = retryAfterSeconds
    }
  }
}

/** Base URL for the API, read lazily from the environment and trimmed. */
export function getApiBaseUrl(): string {
  const configured = (import.meta.env.VITE_API_BASE_URL ?? '').trim()
  const base = configured || DEFAULT_BASE_URL
  return base.replace(/\/+$/, '') || DEFAULT_BASE_URL
}

interface JsonRequest {
  method: 'GET' | 'POST'
  path: string
  apiKey: string
  body?: string
  signal?: AbortSignal | undefined
}

/**
 * Sends one protected request and validates its JSON payload.
 *
 * `parse` returns null when the 2xx payload does not match the expected shape;
 * that becomes an `invalid_response` ApiError. HTTP errors, network failures,
 * and aborts are normalised the same way for every endpoint.
 */
async function requestJson<T>(
  request: JsonRequest,
  parse: (payload: unknown) => T | null,
): Promise<T> {
  const baseUrl = getApiBaseUrl()
  const apiKey = request.apiKey.trim()
  if (!apiKey) {
    throw new ApiError({
      status: 0,
      code: 'missing_api_key',
      message: MISSING_API_KEY_MESSAGE,
    })
  }

  const headers: Record<string, string> = {
    Accept: 'application/json',
    'X-API-Key': apiKey,
  }
  if (request.body !== undefined) {
    headers['Content-Type'] = 'application/json'
  }

  let response: Response
  try {
    response = await fetch(`${baseUrl}${request.path}`, {
      method: request.method,
      headers,
      ...(request.body !== undefined ? { body: request.body } : {}),
      signal: request.signal ?? null,
    })
  } catch (error) {
    if (isAbortError(error)) {
      throw error
    }
    throw new ApiError({
      status: 0,
      code: 'network_error',
      message: `Could not reach the API at ${baseUrl}.`,
    })
  }

  if (!response.ok) {
    throw await toHttpError(response)
  }

  const payload = await readJson(response)
  const parsed = parse(payload)
  if (!parsed) {
    throw new ApiError({
      status: response.status,
      code: 'invalid_response',
      message: 'The API returned a response that the app could not read.',
    })
  }

  return parsed
}

/**
 * Sends an expression to `POST /api/v1/calculate` and returns the API's echoed
 * expression and numeric result. No arithmetic is performed here or anywhere
 * else in the frontend.
 */
export async function calculateExpression(
  expression: string,
  options: CalculateOptions,
): Promise<CalculateResponse> {
  const requestBody: CalculateRequest = { expression }
  return requestJson(
    {
      method: 'POST',
      path: CALCULATE_PATH,
      apiKey: options.apiKey,
      body: JSON.stringify(requestBody),
      signal: options.signal,
    },
    parseCalculateResponse,
  )
}

/**
 * Verifies an API key with `GET /api/v1/ping` (protected by the same auth as
 * calculation). Resolves only on HTTP 200 with the exact `{"message":"pong"}`
 * payload; any 401/429/5xx/network/malformed-2xx failure throws `ApiError`.
 */
export async function verifyApiKey(
  apiKey: string,
  options: VerifyApiKeyOptions = {},
): Promise<PingResponse> {
  return requestJson(
    {
      method: 'GET',
      path: PING_PATH,
      apiKey,
      signal: options.signal,
    },
    parsePingResponse,
  )
}

async function toHttpError(response: Response): Promise<ApiError> {
  const payload = await readJson(response)
  const envelope = extractErrorEnvelope(payload)
  const retryAfterSeconds =
    response.status === 429 ? readRetryAfter(response.headers.get('Retry-After')) : undefined

  const retryAfter = retryAfterSeconds !== undefined ? { retryAfterSeconds } : {}

  if (envelope) {
    return new ApiError({
      status: response.status,
      code: envelope.code,
      message: envelope.message,
      ...retryAfter,
    })
  }

  const statusText = response.statusText ? ` (${response.statusText})` : ''
  return new ApiError({
    status: response.status,
    code: 'http_error',
    message: `The API returned HTTP ${response.status}${statusText}.`,
    ...retryAfter,
  })
}

/**
 * Reads and parses a JSON body, returning `undefined` for empty or malformed
 * bodies so callers can fall back to a sensible error message. Aborts raised
 * while reading the body are rethrown instead: cancellation is not a malformed
 * response, and callers rely on AbortError to ignore stale requests.
 */
async function readJson(response: Response): Promise<unknown> {
  try {
    const text = await response.text()
    if (!text.trim()) {
      return undefined
    }
    return JSON.parse(text) as unknown
  } catch (error) {
    if (isAbortError(error)) {
      throw error
    }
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

function parseCalculateResponse(payload: unknown): CalculateResponse | null {
  if (!isRecord(payload)) {
    return null
  }
  const { expression, result } = payload
  if (typeof expression !== 'string' || typeof result !== 'number' || !Number.isFinite(result)) {
    return null
  }
  return { expression, result }
}

function parsePingResponse(payload: unknown): PingResponse | null {
  // Verification succeeds only for the exact contract response; a 200 from a
  // misconfigured proxy or HTML fallback must not count as a verified key.
  if (!isRecord(payload) || payload.message !== 'pong') {
    return null
  }
  return { message: 'pong' }
}

function readRetryAfter(header: string | null): number | undefined {
  if (!header) {
    return undefined
  }
  const seconds = Number(header)
  if (Number.isFinite(seconds)) {
    const rounded = Math.ceil(seconds)
    // The UI hint must be a positive safe integer it can display faithfully:
    // fractional delay-seconds round up, while non-finite/overflowing values
    // and values beyond Number.MAX_SAFE_INTEGER (which cannot be represented
    // exactly and would render as imprecise/exponential seconds) are treated
    // as unusable so the caller falls back to the generic "wait a moment" hint.
    return Number.isSafeInteger(rounded) && rounded > 0 ? rounded : undefined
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
  return typeof error === 'object' && error !== null && 'name' in error && error.name === 'AbortError'
}

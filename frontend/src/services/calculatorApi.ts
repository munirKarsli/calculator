/**
 * Transport layer for the calculator API: POST /api/v1/calculate.
 *
 * This module is the only place that talks to the backend. It reads the base
 * URL and the API key lazily on every call, sends the expression as JSON, and
 * normalises every failure into a typed `ApiError`.
 *
 * The API key is compiled into the browser bundle (Vite exposes `VITE_*`
 * variables to client code), so it is a demo credential, not a secret. It is
 * still never echoed into error messages.
 */

const DEFAULT_BASE_URL = 'http://localhost:8080'
const CALCULATE_PATH = '/api/v1/calculate'

export interface CalculateRequest {
  expression: string
}

export interface CalculateResponse {
  expression: string
  result: number
}

export interface CalculateOptions {
  /** Optional abort signal so callers can cancel in-flight requests. */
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

function readCalculatorApiKey(): string {
  return (import.meta.env.VITE_CALCULATOR_API_KEY ?? '').trim()
}

/**
 * Sends an expression to `POST /api/v1/calculate` and returns the API's echoed
 * expression and numeric result. No arithmetic is performed here or anywhere
 * else in the frontend.
 */
export async function calculateExpression(
  expression: string,
  options: CalculateOptions = {},
): Promise<CalculateResponse> {
  const baseUrl = getApiBaseUrl()
  const apiKey = readCalculatorApiKey()

  if (!apiKey) {
    throw new ApiError({
      status: 0,
      code: 'missing_api_key',
      message:
        'No calculator API key is configured. Copy frontend/.env.example to frontend/.env, set VITE_CALCULATOR_API_KEY, then restart the Vite dev server.',
    })
  }

  const requestBody: CalculateRequest = { expression }

  let response: Response
  try {
    response = await fetch(`${baseUrl}${CALCULATE_PATH}`, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Accept: 'application/json',
        'X-API-Key': apiKey,
      },
      body: JSON.stringify(requestBody),
      signal: options.signal ?? null,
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
  const parsed = parseCalculateResponse(payload)
  if (!parsed) {
    throw new ApiError({
      status: response.status,
      code: 'invalid_response',
      message: 'The API returned a response that the app could not read.',
    })
  }

  return parsed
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
  return typeof error === 'object' && error !== null && 'name' in error && error.name === 'AbortError'
}

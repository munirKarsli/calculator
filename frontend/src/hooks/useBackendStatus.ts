import { useCallback, useEffect, useRef, useState } from 'react'
import { ApiError, getHealth, getPing } from '../lib/api'
import type { HealthResponse, PingResponse } from '../lib/api'

export type CheckState = 'checking' | 'ok' | 'error'
export type CheckTone = 'neutral' | 'positive' | 'warning' | 'danger'

/** Presentation-ready result for one connectivity check. */
export interface BackendCheck {
  state: CheckState
  tone: CheckTone
  label: string
  detail: string
  /** Machine-readable error code, when the check failed. */
  code?: string
  /** HTTP status code, when the failure came from a response. */
  httpStatus?: number
}

export interface BackendStatus {
  health: BackendCheck
  ping: BackendCheck
  isChecking: boolean
  lastCheckedAt: number | null
  refresh: () => void
}

const CHECKING_HEALTH: BackendCheck = {
  state: 'checking',
  tone: 'neutral',
  label: 'Checking',
  detail: 'Waiting for GET /healthz to answer…',
}

const CHECKING_PING: BackendCheck = {
  state: 'checking',
  tone: 'neutral',
  label: 'Checking',
  detail: 'Waiting for GET /api/v1/ping to answer…',
}

function describeHealthOk(result: HealthResponse): BackendCheck {
  return {
    state: 'ok',
    tone: 'positive',
    label: 'Reachable',
    detail: `GET /healthz answered 200 OK and reported status "${result.status}".`,
  }
}

function describePingOk(result: PingResponse): BackendCheck {
  return {
    state: 'ok',
    tone: 'positive',
    label: 'Authenticated',
    detail: `The API accepted the key and answered "${result.message}".`,
  }
}

function trimTrailingPunctuation(value: string): string {
  return value.trim().replace(/[.!?]+$/, '')
}

function describeRateLimited(error: ApiError): BackendCheck {
  const retryHint =
    error.retryAfterSeconds !== undefined
      ? `Try again in ${error.retryAfterSeconds}s.`
      : 'Wait a moment, then recheck.'
  const serverNote =
    error.code === 'http_error' ? '' : ` The API said: ${trimTrailingPunctuation(error.message)}.`

  return {
    state: 'error',
    tone: 'warning',
    label: 'Rate limited',
    detail: `The API is rate limiting requests. ${retryHint}${serverNote}`,
    code: error.code,
    httpStatus: error.status > 0 ? error.status : undefined,
  }
}

function describeUnexpectedError(error: unknown): BackendCheck {
  if (error instanceof ApiError) {
    if (error.code === 'invalid_response') {
      return {
        state: 'error',
        tone: 'danger',
        label: 'Unexpected response',
        detail: error.message,
        code: error.code,
      }
    }
    return {
      state: 'error',
      tone: 'danger',
      label: 'Request failed',
      detail:
        error.status > 0
          ? `The API returned an error (HTTP ${error.status}): ${error.message}`
          : error.message,
      code: error.code,
      httpStatus: error.status > 0 ? error.status : undefined,
    }
  }
  return {
    state: 'error',
    tone: 'danger',
    label: 'Request failed',
    detail: 'Something unexpected went wrong while checking the API. Recheck in a moment.',
  }
}

function describeHealthError(error: unknown): BackendCheck {
  if (!(error instanceof ApiError)) {
    return describeUnexpectedError(error)
  }
  if (error.code === 'network_error') {
    return {
      state: 'error',
      tone: 'danger',
      label: 'Unreachable',
      detail: error.message,
      code: error.code,
    }
  }
  if (error.status === 429 || error.code === 'rate_limit_exceeded') {
    return describeRateLimited(error)
  }
  return describeUnexpectedError(error)
}

function describePingError(error: unknown): BackendCheck {
  if (!(error instanceof ApiError)) {
    return describeUnexpectedError(error)
  }
  if (error.code === 'missing_api_key') {
    return {
      state: 'error',
      tone: 'warning',
      label: 'Not configured',
      detail: error.message,
      code: error.code,
    }
  }
  if (error.status === 401 || error.code === 'unauthorized') {
    return {
      state: 'error',
      tone: 'danger',
      label: 'Key rejected',
      detail:
        'The API rejected the configured key. Check VITE_API_KEY in frontend/.env, then restart the Vite dev server.',
      code: error.code,
      httpStatus: error.status > 0 ? error.status : 401,
    }
  }
  if (error.status === 429 || error.code === 'rate_limit_exceeded') {
    return describeRateLimited(error)
  }
  if (error.code === 'network_error') {
    return {
      state: 'error',
      tone: 'danger',
      label: 'Unreachable',
      detail: error.message,
      code: error.code,
    }
  }
  return describeUnexpectedError(error)
}

/**
 * Runs the public health check and the authenticated ping in parallel on mount.
 *
 * A run id plus an AbortController make overlapping refreshes and unmounts
 * safe: stale responses are ignored and aborted requests never update state.
 */
export function useBackendStatus(): BackendStatus {
  const [health, setHealth] = useState<BackendCheck>(CHECKING_HEALTH)
  const [ping, setPing] = useState<BackendCheck>(CHECKING_PING)
  const [lastCheckedAt, setLastCheckedAt] = useState<number | null>(null)
  const runIdRef = useRef(0)
  const controllerRef = useRef<AbortController | null>(null)

  const refresh = useCallback(() => {
    const runId = runIdRef.current + 1
    runIdRef.current = runId
    controllerRef.current?.abort()
    const controller = new AbortController()
    controllerRef.current = controller

    setHealth(CHECKING_HEALTH)
    setPing(CHECKING_PING)
    setLastCheckedAt(null)

    const isCurrent = () => runId === runIdRef.current && !controller.signal.aborted

    const healthTask = getHealth({ signal: controller.signal })
      .then((result) => {
        if (isCurrent()) {
          setHealth(describeHealthOk(result))
        }
      })
      .catch((error: unknown) => {
        if (isCurrent()) {
          setHealth(describeHealthError(error))
        }
      })

    const pingTask = getPing({ signal: controller.signal })
      .then((result) => {
        if (isCurrent()) {
          setPing(describePingOk(result))
        }
      })
      .catch((error: unknown) => {
        if (isCurrent()) {
          setPing(describePingError(error))
        }
      })

    void Promise.allSettled([healthTask, pingTask]).then(() => {
      if (isCurrent()) {
        setLastCheckedAt(Date.now())
      }
    })
  }, [])

  useEffect(() => {
    refresh()
    return () => {
      runIdRef.current += 1
      controllerRef.current?.abort()
    }
  }, [refresh])

  const isChecking = health.state === 'checking' || ping.state === 'checking'

  return { health, ping, isChecking, lastCheckedAt, refresh }
}

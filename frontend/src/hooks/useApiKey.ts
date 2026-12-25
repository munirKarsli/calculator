import { useCallback, useRef, useState } from 'react'
import { clearStoredApiKey, readStoredApiKey, storeApiKey } from '../lib/apiKeyStorage'
import { describeApiKeyRejectedAfterCalculation } from '../lib/errors'
import type { CalculationErrorInfo } from '../lib/errors'

export type ApiKeyModalMode = 'initial' | 'update'

export interface ApiKeyModalRequest {
  /**
   * Monotonic id for this modal request. App uses it as the React key so a
   * request that replaces the current dialog while it is open (for example a
   * calculation 401 arriving while the Update dialog is open) remounts the
   * dialog with the new mode/prefill/error instead of keeping stale local state.
   */
  requestId: number
  mode: ApiKeyModalMode
  /** Prefill for the dialog: empty in initial mode, the stored key in update mode. */
  initialValue: string
  /** Error shown when the dialog opens (e.g. "API key rejected" after a 401). */
  initialError: CalculationErrorInfo | null
  /**
   * Element to refocus after this dialog closes, captured before the page
   * becomes `inert`. Null falls back to the expression field.
   */
  returnFocusTo: HTMLElement | null
}

export interface UseApiKeyResult {
  apiKey: string
  isConfigured: boolean
  modal: ApiKeyModalRequest | null
  openKeyModal: () => void
  /** Calculation 401: clear the stored key, open the dialog with an error. */
  handleKeyRejected: () => void
  /** Called only after the API verified the key (HTTP 200 + {"message":"pong"}). */
  handleKeyVerified: (apiKey: string) => void
  /**
   * Closes the dialog in update mode without changing the stored key (Cancel,
   * Close, Escape, or backdrop). Ignored for the initial dialog, which stays
   * non-dismissible until a key is verified.
   */
  closeKeyModal: () => void
}

/**
 * Owns the session API key and API key dialog state.
 *
 * - On load, a key is read from sessionStorage. If present, no dialog and no
 *   network request happen (keys are only ever stored after verification).
 * - With no stored key, the dialog opens automatically in initial mode.
 * - "Update API key" opens the dialog in update mode, prefilled with the
 *   verified key; the old key stays stored until a replacement is verified.
 * - A verification success is the only path that stores a key and closes the
 *   dialog. A failed verification never overwrites the stored key.
 * - The initial dialog is non-dismissible. The update dialog can be cancelled
 *   (button, close icon, Escape, or backdrop); cancelling closes it, aborts any
 *   in-flight verification, and keeps the stored key unchanged.
 * - Every new modal request gets a monotonic requestId. Replacing an open
 *   dialog's request (a calculation 401 while Update is open) therefore
 *   remounts it, resetting field/error/verification state and aborting any
 *   in-flight update verification.
 */
export function useApiKey(): UseApiKeyResult {
  const [apiKey, setApiKey] = useState<string>(() => readStoredApiKey() ?? '')
  const requestIdRef = useRef(1)
  const [modal, setModal] = useState<ApiKeyModalRequest | null>(() =>
    readStoredApiKey()
      ? null
      : { requestId: 1, mode: 'initial', initialValue: '', initialError: null, returnFocusTo: null },
  )

  const createModalRequest = useCallback(
    (
      mode: ApiKeyModalMode,
      initialValue: string,
      initialError: CalculationErrorInfo | null,
      returnFocusTo: HTMLElement | null,
    ): ApiKeyModalRequest => {
      requestIdRef.current += 1
      return { requestId: requestIdRef.current, mode, initialValue, initialError, returnFocusTo }
    },
    [],
  )

  const openKeyModal = useCallback(() => {
    // Capture the trigger now, before React commits `inert` on the background:
    // by the time the dialog's layout effect runs, a real browser may already
    // have blurred the focused trigger element.
    const active = typeof document === 'undefined' ? null : document.activeElement
    const trigger = active instanceof HTMLElement && active !== document.body ? active : null
    setModal((current) => {
      if (current) {
        // Already open (e.g. background is inert): never reset the live request.
        return current
      }
      return apiKey
        ? createModalRequest('update', apiKey, null, trigger)
        : createModalRequest('initial', '', null, null)
    })
  }, [apiKey, createModalRequest])

  const handleKeyRejected = useCallback(() => {
    clearStoredApiKey()
    setApiKey('')
    // Always a fresh request id: if the Update dialog (or an in-flight update
    // verification) is open, it remounts as an empty initial dialog with the
    // rejection error, and the unmounted dialog aborts its ping request. Focus
    // falls back to the expression field after recovery, not a stale trigger.
    setModal(
      createModalRequest('initial', '', describeApiKeyRejectedAfterCalculation(), null),
    )
  }, [createModalRequest])

  const handleKeyVerified = useCallback((nextApiKey: string) => {
    const trimmed = nextApiKey.trim()
    if (!trimmed) {
      return
    }
    // Only called after GET /api/v1/ping returned 200 with {"message":"pong"}.
    storeApiKey(trimmed)
    setApiKey(trimmed)
    setModal(null)
  }, [])

  const closeKeyModal = useCallback(() => {
    // Only the update dialog is cancellable. If a calculation 401 has already
    // replaced it with an initial dialog, keep that protected dialog open.
    setModal((current) => (current && current.mode === 'update' ? null : current))
  }, [])

  return {
    apiKey,
    isConfigured: apiKey.length > 0,
    modal,
    openKeyModal,
    handleKeyRejected,
    handleKeyVerified,
    closeKeyModal,
  }
}

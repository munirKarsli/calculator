import { useCallback, useState } from 'react'
import { clearStoredApiKey, readStoredApiKey, storeApiKey } from '../lib/apiKeyStorage'
import { describeApiKeyRejectedAfterCalculation } from '../lib/errors'
import type { CalculationErrorInfo } from '../lib/errors'

export type ApiKeyModalMode = 'initial' | 'update'

export interface ApiKeyModalRequest {
  mode: ApiKeyModalMode
  /** Prefill for the dialog: empty in initial mode, the stored key in update mode. */
  initialValue: string
  /** Error shown when the dialog opens (e.g. "API key rejected" after a 401). */
  initialError: CalculationErrorInfo | null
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
 */
export function useApiKey(): UseApiKeyResult {
  const [apiKey, setApiKey] = useState<string>(() => readStoredApiKey() ?? '')
  const [modal, setModal] = useState<ApiKeyModalRequest | null>(() =>
    readStoredApiKey() ? null : { mode: 'initial', initialValue: '', initialError: null },
  )

  const openKeyModal = useCallback(() => {
    setModal((current) => {
      if (current) {
        return current
      }
      return apiKey
        ? { mode: 'update', initialValue: apiKey, initialError: null }
        : { mode: 'initial', initialValue: '', initialError: null }
    })
  }, [apiKey])

  const handleKeyRejected = useCallback(() => {
    clearStoredApiKey()
    setApiKey('')
    setModal({
      mode: 'initial',
      initialValue: '',
      initialError: describeApiKeyRejectedAfterCalculation(),
    })
  }, [])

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

  return {
    apiKey,
    isConfigured: apiKey.length > 0,
    modal,
    openKeyModal,
    handleKeyRejected,
    handleKeyVerified,
  }
}

/**
 * Session-only API key storage.
 *
 * The key is kept in `sessionStorage` (never `localStorage`, never a cookie)
 * so it survives reloads in the same tab but disappears when the tab/session
 * ends. Callers must only write a key after the API has verified it.
 *
 * Anyone with access to this browser profile or its devtools can read the
 * value; it is a demo credential, not a protected secret.
 */

export const API_KEY_STORAGE_KEY = 'calculator.api-key'

function getSessionStorage(): Storage | null {
  try {
    return typeof window === 'undefined' ? null : window.sessionStorage
  } catch {
    // Access can throw in sandboxed contexts or when storage is disabled.
    return null
  }
}

/** Returns the stored key (trimmed), or null when absent/blank/storage is unavailable. */
export function readStoredApiKey(): string | null {
  try {
    const stored = getSessionStorage()?.getItem(API_KEY_STORAGE_KEY)
    const trimmed = stored?.trim() ?? ''
    return trimmed.length > 0 ? trimmed : null
  } catch {
    return null
  }
}

/**
 * Stores a trimmed key for this browser session. A blank key clears storage.
 * Storage failures are swallowed so verification can still succeed in memory.
 */
export function storeApiKey(apiKey: string): void {
  const trimmed = apiKey.trim()
  if (!trimmed) {
    clearStoredApiKey()
    return
  }
  try {
    getSessionStorage()?.setItem(API_KEY_STORAGE_KEY, trimmed)
  } catch {
    // Storage is unavailable; the caller keeps the verified key in memory.
  }
}

/** Removes the stored key, if any. Storage failures are ignored. */
export function clearStoredApiKey(): void {
  try {
    getSessionStorage()?.removeItem(API_KEY_STORAGE_KEY)
  } catch {
    // Nothing else to do when storage is unavailable.
  }
}

import { beforeEach, describe, expect, it, vi } from 'vitest'
import {
  API_KEY_STORAGE_KEY,
  clearStoredApiKey,
  readStoredApiKey,
  storeApiKey,
} from './apiKeyStorage'

const KEY = 'fixture-session-key'

beforeEach(() => {
  sessionStorage.clear()
  localStorage.clear()
})

describe('API key session storage', () => {
  it('uses a stable, namespaced sessionStorage key', () => {
    expect(API_KEY_STORAGE_KEY).toBe('calculator.api-key')
  })

  it('returns null when no key is stored', () => {
    expect(readStoredApiKey()).toBeNull()
  })

  it('stores a trimmed key in sessionStorage and reads it back', () => {
    storeApiKey(`  ${KEY}  `)

    expect(sessionStorage.getItem(API_KEY_STORAGE_KEY)).toBe(KEY)
    expect(readStoredApiKey()).toBe(KEY)
  })

  it('never reads or writes localStorage', () => {
    localStorage.setItem(API_KEY_STORAGE_KEY, 'stale-local-key')
    expect(readStoredApiKey()).toBeNull()

    storeApiKey(KEY)

    expect(localStorage.getItem(API_KEY_STORAGE_KEY)).toBe('stale-local-key')
    expect(localStorage.length).toBe(1)
    expect(sessionStorage.getItem(API_KEY_STORAGE_KEY)).toBe(KEY)

    clearStoredApiKey()
    expect(localStorage.getItem(API_KEY_STORAGE_KEY)).toBe('stale-local-key')
  })

  it('treats a blank stored value as absent and clears it when asked', () => {
    sessionStorage.setItem(API_KEY_STORAGE_KEY, '   ')
    expect(readStoredApiKey()).toBeNull()

    storeApiKey(KEY)
    storeApiKey('   ')
    expect(sessionStorage.getItem(API_KEY_STORAGE_KEY)).toBeNull()
    expect(readStoredApiKey()).toBeNull()
  })

  it('clears a stored key', () => {
    storeApiKey(KEY)
    expect(readStoredApiKey()).toBe(KEY)

    clearStoredApiKey()
    expect(readStoredApiKey()).toBeNull()
    expect(sessionStorage.getItem(API_KEY_STORAGE_KEY)).toBeNull()
  })

  it('degrades gracefully when sessionStorage throws', () => {
    const getItem = vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('storage blocked')
    })
    const setItem = vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('storage blocked')
    })
    const removeItem = vi.spyOn(Storage.prototype, 'removeItem').mockImplementation(() => {
      throw new Error('storage blocked')
    })

    expect(() => {
      expect(readStoredApiKey()).toBeNull()
      storeApiKey(KEY)
      clearStoredApiKey()
    }).not.toThrow()

    expect(getItem).toHaveBeenCalled()
    expect(setItem).toHaveBeenCalled()
    expect(removeItem).toHaveBeenCalled()
  })
})

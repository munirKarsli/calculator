import '@testing-library/jest-dom/vitest'
import { cleanup } from '@testing-library/react'
import { afterEach, vi } from 'vitest'

afterEach(() => {
  cleanup()
  // Leave no mocks, globals, env stubs, or session/localStorage state behind
  // even if an assertion failed mid-test; order independence must not depend
  // on the next file's beforeEach.
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
  vi.unstubAllEnvs()
  delete document.documentElement.dataset.theme
  try {
    sessionStorage.clear()
    localStorage.clear()
  } catch {
    // A test may deliberately make storage unavailable; mocks are restored
    // above and by the test config before the next test runs.
  }
})

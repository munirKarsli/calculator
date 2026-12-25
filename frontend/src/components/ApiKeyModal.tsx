import { useCallback, useLayoutEffect, useRef, useState } from 'react'
import type { ChangeEvent, FormEvent, KeyboardEvent, MouseEvent } from 'react'
import type { ApiKeyModalMode } from '../hooks/useApiKey'
import {
  describeApiKeyVerificationError,
  describeEmptyApiKey,
} from '../lib/errors'
import type { CalculationErrorInfo } from '../lib/errors'
import { verifyApiKey } from '../services/calculatorApi'
import { ErrorPanel } from './ErrorPanel'
import { CloseIcon, EyeIcon, EyeOffIcon, KeyIcon, LoaderIcon } from './Icons'

export interface ApiKeyModalProps {
  mode: ApiKeyModalMode
  /** Empty in initial mode; the stored verified key in update mode. */
  initialValue: string
  /** Error shown immediately on open (e.g. after a calculation 401). */
  initialError: CalculationErrorInfo | null
  /**
   * Element focused before the dialog opened (captured before the background
   * became inert), to refocus on close. Null falls back to the expression field.
   */
  returnFocusTo?: HTMLElement | null
  /** Called only after GET /api/v1/ping returns 200 with {"message":"pong"}. */
  onVerified: (apiKey: string) => void
  /**
   * Closes the update dialog without changing the stored key. Only wired up in
   * update mode; initial mode ignores it.
   */
  onCancel?: () => void
}

/** DOM ids used by the dialog's labelling and error wiring. */
export const API_KEY_MODAL_ERROR_ID = 'api-key-modal-error'
const TITLE_ID = 'api-key-modal-title'
const DESCRIPTION_ID = 'api-key-modal-description'
const HINT_ID = 'api-key-modal-hint'
const INPUT_ID = 'api-key-input'
const FOCUSABLE_SELECTOR =
  'input, button, [href], select, textarea, [tabindex]:not([tabindex="-1"])'

/**
 * API key dialog.
 *
 * Initial mode: closes only after the API verifies the key. There is no
 * Cancel, Escape, backdrop click, or close button. Update mode can be
 * cancelled via the Cancel button, the close icon, Escape, or a backdrop click;
 * cancelling closes the dialog and keeps the stored key unchanged. Update mode
 * also offers "Restore current key", which refills the stored verified key and
 * clears the error without closing. Failed verifications never overwrite or
 * clear the stored key (the parent only writes storage in `onVerified`).
 *
 * Focus is trapped inside the dialog, the field is focused on open, and focus
 * returns to the previously focused element (or the expression field) on
 * close.
 */
export function ApiKeyModal({
  mode,
  initialValue,
  initialError,
  returnFocusTo = null,
  onVerified,
  onCancel,
}: ApiKeyModalProps) {
  const [value, setValue] = useState(initialValue)
  const [showKey, setShowKey] = useState(false)
  const [isVerifying, setIsVerifying] = useState(false)
  const [error, setError] = useState<CalculationErrorInfo | null>(initialError)

  const inputRef = useRef<HTMLInputElement | null>(null)
  const dialogRef = useRef<HTMLDivElement | null>(null)
  const runIdRef = useRef(0)
  const controllerRef = useRef<AbortController | null>(null)
  const previouslyFocusedRef = useRef<HTMLElement | null>(null)
  const pendingSelectRef = useRef(false)

  const isUpdate = mode === 'update'
  const canRestoreCurrentKey = isUpdate && initialValue.length > 0

  // Focus the field on open (selecting a prefilled current key so typing
  // replaces it while Enter verifies it unchanged), lock background scroll,
  // and restore scroll/focus on unmount. The layout effect mounts/cleans up
  // synchronously: body overflow is released and pending verification is
  // aborted in the same commit that removes the dialog. Focus restoration is
  // deferred by one microtask because the background page is `inert` until the
  // parent commit finishes; calling `.focus()` inside the layout-effect cleanup
  // would be a no-op in a real browser. The microtask skips restoring focus if
  // a replacement dialog mounted in the meantime (the new dialog owns focus).
  useLayoutEffect(() => {
    // Prefer the trigger captured before `inert` was applied; a real browser
    // may already have moved focus to <body> by the time layout effects run.
    const previous =
      returnFocusTo && returnFocusTo.isConnected ? returnFocusTo : document.activeElement
    previouslyFocusedRef.current =
      previous instanceof HTMLElement && previous !== document.body ? previous : null
    const previousOverflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'

    const input = inputRef.current
    input?.focus()
    if (initialValue) {
      input?.select()
    }

    return () => {
      document.body.style.overflow = previousOverflow
      runIdRef.current += 1
      controllerRef.current?.abort()
      const target = previouslyFocusedRef.current
      // Defer focus until the parent commit has removed `inert` and this
      // dialog from the DOM. If a new dialog replaced this one (for example a
      // calculation 401 remount), leave focus to that dialog's own effect.
      queueMicrotask(() => {
        if (document.querySelector('[role="dialog"]')) {
          return
        }
        if (target && target.isConnected) {
          target.focus()
        } else {
          document.getElementById('expression-input')?.focus()
        }
      })
    }
  }, [initialValue, returnFocusTo])

  // After "Restore current key" the controlled value updates; wait for the
  // commit, then focus and select the refilled key.
  useLayoutEffect(() => {
    if (!pendingSelectRef.current) {
      return
    }
    pendingSelectRef.current = false
    const input = inputRef.current
    input?.focus()
    input?.select()
  }, [value])

  // Update mode closes without changing the stored key. Abort any in-flight
  // verification first so a late response cannot store the attempted key or
  // touch unmounted state (the unmount cleanup also aborts).
  const handleCancel = useCallback(() => {
    if (!isUpdate || !onCancel) {
      return
    }
    runIdRef.current += 1
    controllerRef.current?.abort()
    controllerRef.current = null
    onCancel()
  }, [isUpdate, onCancel])

  const handleBackdropClick = useCallback(
    (event: MouseEvent<HTMLDivElement>) => {
      if (isUpdate && event.target === event.currentTarget) {
        handleCancel()
      }
    },
    [handleCancel, isUpdate],
  )

  const handleDialogKeyDown = useCallback(
    (event: KeyboardEvent<HTMLDivElement>) => {
      if (event.key === 'Escape') {
        // Initial setup is non-dismissible: swallow Escape. Update mode cancels.
        event.preventDefault()
        event.stopPropagation()
        if (isUpdate) {
          handleCancel()
        }
        return
      }
      if (event.key !== 'Tab') {
        return
      }
      const dialog = dialogRef.current
      if (!dialog) {
        return
      }
      const focusables = Array.from(dialog.querySelectorAll<HTMLElement>(FOCUSABLE_SELECTOR)).filter(
        (element) => !element.hasAttribute('disabled') && element.tabIndex !== -1,
      )
      const first = focusables[0]
      const last = focusables[focusables.length - 1]
      if (!first || !last) {
        event.preventDefault()
        return
      }
      const active = document.activeElement
      const index = active instanceof HTMLElement ? focusables.indexOf(active) : -1
      let next: HTMLElement
      if (event.shiftKey) {
        next = index <= 0 ? last : (focusables[index - 1] ?? last)
      } else {
        next = index === -1 || index === focusables.length - 1 ? first : (focusables[index + 1] ?? first)
      }
      event.preventDefault()
      next.focus()
    },
    [handleCancel, isUpdate],
  )

  const handleChange = useCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      setValue(event.target.value)
      if (error) {
        setError(null)
      }
    },
    [error],
  )

  const handleRestoreCurrentKey = useCallback(() => {
    if (isVerifying) {
      return
    }
    const input = inputRef.current
    const alreadyCurrent = value === initialValue
    setError(null)
    setShowKey(false)
    if (alreadyCurrent) {
      // No value change means the [value] layout effect will never run; clear
      // any pending flag and select directly so a later edit cannot trigger a
      // stale select-all (which would make the next keystroke replace the key).
      pendingSelectRef.current = false
      input?.focus()
      input?.select()
      return
    }
    // The value changes, so the layout effect below will focus/select it after
    // the commit. Only defer the selection in this branch.
    pendingSelectRef.current = true
    setValue(initialValue)
  }, [initialValue, isVerifying, value])

  const handleSubmit = useCallback(
    (event: FormEvent<HTMLFormElement>) => {
      event.preventDefault()
      if (isVerifying) {
        return
      }
      const candidate = value.trim()
      if (!candidate) {
        setError(describeEmptyApiKey())
        inputRef.current?.focus()
        return
      }

      const runId = runIdRef.current + 1
      runIdRef.current = runId
      controllerRef.current?.abort()
      const controller = new AbortController()
      controllerRef.current = controller
      const isCurrent = () => runId === runIdRef.current && !controller.signal.aborted

      setError(null)
      setIsVerifying(true)
      // Keep focus inside the dialog while the submit button is disabled.
      inputRef.current?.focus()

      verifyApiKey(candidate, { signal: controller.signal })
        .then(() => {
          if (!isCurrent()) {
            return
          }
          // Parent stores the key and unmounts the dialog only on success.
          onVerified(candidate)
        })
        .catch((verificationError: unknown) => {
          if (!isCurrent()) {
            return
          }
          setIsVerifying(false)
          setError(describeApiKeyVerificationError(verificationError))
          inputRef.current?.focus()
        })
    },
    [isVerifying, onVerified, value],
  )

  const describedBy = error ? `${HINT_ID} ${API_KEY_MODAL_ERROR_ID}` : HINT_ID

  return (
    <div className="modal-overlay" onClick={handleBackdropClick}>
      <div className="modal-scrim" onClick={handleBackdropClick}>
        <div
          ref={dialogRef}
          role="dialog"
          aria-modal="true"
          aria-labelledby={TITLE_ID}
          aria-describedby={DESCRIPTION_ID}
          aria-busy={isVerifying || undefined}
          onKeyDown={handleDialogKeyDown}
          onClick={(event) => event.stopPropagation()}
          className="api-key-dialog"
        >
          <div className="dialog-header">
            <h2 id={TITLE_ID} className="dialog-title">
              {isUpdate ? 'Update API key' : 'Enter your API key'}
            </h2>
            {isUpdate ? (
              <button
                type="button"
                onClick={handleCancel}
                aria-label="Close update dialog"
                title="Close update dialog"
                className="icon-control dialog-close"
              >
                <CloseIcon />
              </button>
            ) : null}
          </div>

          <p id={DESCRIPTION_ID} className="dialog-description">
            {isUpdate
              ? 'Enter a new key to replace the one stored in this browser tab, or submit the current key to keep it. The current key stays active until a new key is verified.'
              : 'Enter the API key for this calculator. It is checked once with the API before it is stored for this browser tab.'}
          </p>

          <form onSubmit={handleSubmit} noValidate className="dialog-form">
            <label htmlFor={INPUT_ID} className="field-label">
              API key
            </label>
            <div className="key-input-wrap">
              <input
                id={INPUT_ID}
                ref={inputRef}
                type={showKey ? 'text' : 'password'}
                value={value}
                onChange={handleChange}
                readOnly={isVerifying}
                autoComplete="off"
                autoCapitalize="off"
                autoCorrect="off"
                spellCheck={false}
                placeholder="Paste your API key"
                aria-invalid={error?.inputInvalid || undefined}
                aria-describedby={describedBy}
                className="key-input"
              />
              <button
                type="button"
                onClick={() => setShowKey((current) => !current)}
                aria-label={showKey ? 'Hide API key' : 'Show API key'}
                aria-pressed={showKey}
                disabled={isVerifying}
                title={showKey ? 'Hide API key' : 'Show API key'}
                className="key-reveal"
              >
                {showKey ? <EyeOffIcon /> : <EyeIcon />}
              </button>
            </div>

            <p id={HINT_ID} className="dialog-hint">
              Verified with <code>GET /api/v1/ping</code>, then stored in <code>sessionStorage</code> for
              this tab. Anyone with access to this browser can read it; use a demo key.
            </p>

            {error ? <ErrorPanel id={API_KEY_MODAL_ERROR_ID} error={error} className="dialog-error" /> : null}

            <button
              type="submit"
              disabled={isVerifying}
              className="pill-button pill-button--primary dialog-submit"
            >
              {isVerifying ? <LoaderIcon className="h-4 w-4 motion-safe:animate-spin" /> : <KeyIcon className="h-4 w-4" />}
              {isVerifying ? 'Verifying…' : 'Submit & verify'}
            </button>

            {canRestoreCurrentKey ? (
              <button
                type="button"
                onClick={handleRestoreCurrentKey}
                disabled={isVerifying}
                className="pill-button pill-button--secondary"
              >
                Restore current key
              </button>
            ) : null}

            {isUpdate ? (
              <button type="button" onClick={handleCancel} className="dialog-cancel">
                Cancel
              </button>
            ) : null}
          </form>

          <p className="dialog-note">
            {isUpdate
              ? 'Changes are saved only after the API verifies the key. Cancel keeps the current key.'
              : 'This dialog closes only after the API verifies the key.'}
          </p>
        </div>
      </div>
    </div>
  )
}

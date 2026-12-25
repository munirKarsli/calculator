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
    <div
      className="fixed inset-0 z-50 overflow-y-auto bg-ink/60"
      onClick={handleBackdropClick}
    >
      <div
        className="flex min-h-dvh items-center justify-center p-3 pb-[max(0.75rem,env(safe-area-inset-bottom))] sm:p-6"
        onClick={handleBackdropClick}
      >
        <div
          ref={dialogRef}
          role="dialog"
          aria-modal="true"
          aria-labelledby={TITLE_ID}
          aria-describedby={DESCRIPTION_ID}
          aria-busy={isVerifying || undefined}
          onKeyDown={handleDialogKeyDown}
          onClick={(event) => event.stopPropagation()}
          className="relative max-h-[calc(100dvh-1.5rem)] w-full max-w-md overflow-y-auto rounded-[4px] border border-ink bg-paper-light p-5 shadow-[8px_8px_0_rgba(31,29,25,0.3)] sm:p-7"
        >
          <div className="flex items-start gap-3">
            <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-[2px] border border-ink bg-accent text-paper-light">
              <KeyIcon className="h-5 w-5" />
            </span>
            <div className="min-w-0 flex-1">
              <h2
                id={TITLE_ID}
                className="font-serif text-[1.65rem] font-semibold leading-tight tracking-[-0.015em] text-ink sm:text-3xl"
              >
                {isUpdate ? 'Update API key' : 'Enter your API key'}
              </h2>
            </div>
            {isUpdate ? (
              <button
                type="button"
                onClick={handleCancel}
                aria-label="Close update dialog"
                title="Close update dialog"
                className="-mr-1 -mt-1 inline-flex h-11 w-11 shrink-0 items-center justify-center rounded-[2px] text-ink-soft transition-colors hover:bg-paper-dark hover:text-ink"
              >
                <CloseIcon className="h-4 w-4" />
              </button>
            ) : null}
          </div>

          <p id={DESCRIPTION_ID} className="mt-3.5 font-serif text-[14px] leading-relaxed text-ink-soft">
            {isUpdate
              ? 'Verify a new key to replace the one stored for this browser session, or submit the current key to keep it. A key is only saved after the API accepts it; Cancel keeps the current key.'
              : 'This calculator sends your key as X-API-Key on API requests. Enter the key that matches CALCULATOR_API_KEY in backend/.env; it is verified with GET /api/v1/ping.'}
          </p>

          <form onSubmit={handleSubmit} noValidate className="mt-5">
            <label htmlFor={INPUT_ID} className="block font-mono text-[11px] font-medium text-ink-soft">
              API key
            </label>
            <div className="relative mt-2">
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
                className="h-12 w-full rounded-[2px] border border-ink/50 bg-paper pl-4 pr-12 font-mono text-base text-ink transition-colors placeholder:text-ink-faint focus:border-accent aria-invalid:border-danger aria-invalid:ring-2 aria-invalid:ring-danger/20"
              />
              <button
                type="button"
                onClick={() => setShowKey((current) => !current)}
                aria-label={showKey ? 'Hide API key' : 'Show API key'}
                aria-pressed={showKey}
                disabled={isVerifying}
                title={showKey ? 'Hide API key' : 'Show API key'}
                className="absolute right-0.5 top-1/2 inline-flex h-11 w-11 -translate-y-1/2 items-center justify-center rounded-[2px] text-ink-soft transition-colors hover:bg-paper-dark hover:text-ink disabled:cursor-not-allowed disabled:opacity-50"
              >
                {showKey ? <EyeOffIcon className="h-4 w-4" /> : <EyeIcon className="h-4 w-4" />}
              </button>
            </div>

            <p id={HINT_ID} className="mt-2.5 font-sans text-[12px] leading-relaxed text-ink-soft">
              Verified with <code className="font-mono text-[11px] text-ink">GET /api/v1/ping</code>, then
              saved to this browser&apos;s <code className="font-mono text-[11px] text-ink">sessionStorage</code>{' '}
              for this session only. It is never built into the app bundle. Anyone with access to this browser
              can read it.
            </p>

            {error ? <ErrorPanel id={API_KEY_MODAL_ERROR_ID} error={error} className="mt-3" /> : null}

            <button
              type="submit"
              disabled={isVerifying}
              className="mt-5 inline-flex h-12 w-full items-center justify-center gap-2 rounded-[2px] border border-ink bg-accent px-5 font-sans text-sm font-semibold text-paper-light transition-colors duration-150 hover:bg-accent-strong active:translate-y-px disabled:cursor-not-allowed disabled:opacity-60"
            >
              {isVerifying ? (
                <LoaderIcon className="h-4 w-4 motion-safe:animate-spin" />
              ) : (
                <KeyIcon className="h-4 w-4" />
              )}
              {isVerifying ? 'Verifying…' : 'Submit & verify'}
            </button>

            {canRestoreCurrentKey ? (
              <button
                type="button"
                onClick={handleRestoreCurrentKey}
                disabled={isVerifying}
                className="mt-2 inline-flex h-11 w-full items-center justify-center rounded-[2px] border border-ink/40 bg-paper px-4 font-sans text-sm font-medium text-ink transition-colors hover:border-ink hover:bg-paper-dark disabled:cursor-not-allowed disabled:opacity-60"
              >
                Restore current key
              </button>
            ) : null}

            {isUpdate ? (
              <button
                type="button"
                onClick={handleCancel}
                className="mt-1.5 inline-flex h-11 w-full items-center justify-center rounded-[2px] px-4 font-sans text-sm font-medium text-ink-soft underline decoration-ink/30 underline-offset-4 transition-colors hover:text-ink hover:decoration-ink"
              >
                Cancel
              </button>
            ) : null}
          </form>

          <p className="mt-4 text-center font-sans text-[11.5px] leading-relaxed text-ink-faint">
            {isUpdate
              ? 'Changes are saved only after the API verifies the key. Cancel, Escape, or clicking outside closes this dialog and keeps the current key.'
              : 'This dialog closes only after the API verifies the key.'}
          </p>
        </div>
      </div>
    </div>
  )
}

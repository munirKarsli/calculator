import { useCallback, useLayoutEffect, useRef, useState } from 'react'
import { useCalculation } from '../hooks/useCalculation'
import { EXAMPLE_EXPRESSIONS } from '../lib/examples'
import { CalculatorHelp } from './CalculatorHelp'
import { ExampleExpressions } from './ExampleExpressions'
import { ExpressionInput } from './ExpressionInput'
import { CheckCircleIcon } from './Icons'
import { Kbd } from './Kbd'
import { Keypad } from './Keypad'
import { CALCULATION_ERROR_ID, ResultDisplay } from './ResultDisplay'

/** True on phones/tablets, where auto-focusing the field would pop the keyboard. */
function prefersCoarsePointer(): boolean {
  return (
    typeof window !== 'undefined' &&
    typeof window.matchMedia === 'function' &&
    window.matchMedia('(pointer: coarse)').matches
  )
}

export interface CalculatorProps {
  /** Session API key, passed explicitly to the service. */
  apiKey: string
  /** Called when the API rejects the key (401): clears the key and opens the dialog. */
  onKeyRejected: () => void
}

/**
 * Expression calculator workspace.
 *
 * Owns the expression text, caret-aware keypad insertion, and the calculation
 * lifecycle (via `useCalculation`). Every result and every arithmetic error
 * comes from the Go API — the only local expression processing is syntax
 * validation (no evaluation) and slicing the text to insert/delete tokens.
 */
export function Calculator({ apiKey, onKeyRejected }: CalculatorProps) {
  const [expression, setExpression] = useState('')
  const [isCoarsePointer] = useState(prefersCoarsePointer)
  const {
    status,
    result,
    error,
    isCalculating,
    isLocallyInvalid,
    validateExpression,
    calculate,
  } = useCalculation({
    apiKey,
    onUnauthorized: onKeyRejected,
  })
  const inputRef = useRef<HTMLTextAreaElement | null>(null)
  const pendingCaretRef = useRef<number | null>(null)
  const expressionRef = useRef(expression)
  expressionRef.current = expression

  // Only expression-level failures mark the field itself as invalid (local
  // syntax/overflow errors and backend expression errors); auth, rate-limit,
  // network and server errors still describe the field through the alert, but
  // they are not the user's input's fault.
  const hasError = status === 'error' && error !== null
  const expressionInvalid = status === 'error' && error?.inputInvalid === true
  const validationSelection = status === 'error' && error ? (error.selection ?? null) : null

  // A key change resets transient calculation state inside useCalculation
  // (before this effect runs). Re-apply live validation so an invalid
  // expression keeps its error and disabled Calculate state across a key
  // update/rotation, while a valid/empty one stays idle.
  useLayoutEffect(() => {
    validateExpression(expressionRef.current)
  }, [apiKey, validateExpression])

  // Restore the caret after a token is inserted or deleted. Runs after React
  // commits the new value so the browser does not move the caret to the end.
  useLayoutEffect(() => {
    const caret = pendingCaretRef.current
    if (caret === null) return
    pendingCaretRef.current = null
    inputRef.current?.setSelectionRange(caret, caret)
  }, [expression])

  // Submit-time local syntax errors carry a UTF-16 selection range (mapped from
  // the Go rune position) so the offending rune — or the end of the field for
  // EOF or empty submits — is highlighted when the user presses Enter/Calculate.
  // Live typing errors deliberately carry no selection, so the caret is never
  // moved while typing; backend/auth/rate-limit/network errors also never move it.
  useLayoutEffect(() => {
    if (!validationSelection) return
    const input = inputRef.current
    if (!input) return
    input.focus()
    input.setSelectionRange(validationSelection.start, validationSelection.end)
  }, [validationSelection])

  // Pointer clicks on keys never steal focus from the field, so the caret is
  // still there. Keyboard users tabbing through the keypad keep their place on
  // the buttons; only refocus the field if nothing (or the field) was focused.
  // On touch devices we leave focus alone so the on-screen keyboard stays out
  // of the way while tapping keys.
  const maybeFocusInput = useCallback(() => {
    if (isCoarsePointer) return
    const input = inputRef.current
    if (!input) return
    const active = document.activeElement
    if (active === input || active === document.body || active === null) {
      input.focus()
    }
  }, [isCoarsePointer])

  const handleExpressionChange = useCallback(
    (value: string) => {
      pendingCaretRef.current = null
      setExpression(value)
      // Validate immediately on every edit: stale results/errors are cleared,
      // in-flight requests are aborted, and invalid input shows its error and
      // disables Calculate without waiting for Enter/Calculate.
      validateExpression(value)
    },
    [validateExpression],
  )

  const handleInsert = useCallback(
    (token: string) => {
      const input = inputRef.current
      const start = input?.selectionStart ?? expression.length
      const end = input?.selectionEnd ?? expression.length
      const next = expression.slice(0, start) + token + expression.slice(end)

      maybeFocusInput()
      pendingCaretRef.current = start + token.length
      setExpression(next)
      validateExpression(next)
    },
    [expression, maybeFocusInput, validateExpression],
  )

  const handleBackspace = useCallback(() => {
    const input = inputRef.current
    const start = input?.selectionStart ?? expression.length
    const end = input?.selectionEnd ?? expression.length

    if (start === 0 && end === 0) {
      maybeFocusInput()
      return
    }

    const next =
      start === end
        ? expression.slice(0, start - 1) + expression.slice(start)
        : expression.slice(0, start) + expression.slice(end)
    const caret = start === end ? start - 1 : start

    maybeFocusInput()
    pendingCaretRef.current = caret
    setExpression(next)
    validateExpression(next)
  }, [expression, maybeFocusInput, validateExpression])

  const handleClear = useCallback(() => {
    pendingCaretRef.current = 0
    setExpression('')
    validateExpression('')
    const input = inputRef.current
    if (!input) return
    if (!isCoarsePointer) {
      input.focus()
    }
    if (expression === '') {
      input.setSelectionRange(0, 0)
    }
  }, [expression, isCoarsePointer, validateExpression])

  const handleSubmit = useCallback(() => {
    if (isCalculating) return
    pendingCaretRef.current = null
    calculate(expression)
  }, [calculate, expression, isCalculating])

  const handleExample = useCallback(
    (example: string) => {
      pendingCaretRef.current = example.length
      setExpression(example)
      if (!isCoarsePointer) {
        inputRef.current?.focus()
      }
      calculate(example)
    },
    [calculate, isCoarsePointer],
  )

  return (
    <div className="grid gap-8 pb-2 lg:grid-cols-[minmax(0,1.18fr)_minmax(0,0.82fr)] lg:items-start lg:gap-10 xl:gap-14">
      <section aria-labelledby="calculator-heading" className="min-w-0">
        <h2 id="calculator-heading" className="sr-only">
          Calculator
        </h2>

        <div className="sheet-shadow relative overflow-hidden rounded-[4px] border border-ink/85 border-l-4 border-l-accent bg-paper-light">
          <div className="p-4 sm:p-6">
            {/* Display: expression field + result */}
            <div
              data-invalid={expressionInvalid || undefined}
              className={`rounded-[2px] border bg-paper p-2.5 transition-colors sm:p-5 ${
                expressionInvalid ? 'border-danger/70' : 'border-ink/25 focus-within:border-ink/60'
              }`}
            >
              <ExpressionInput
                id="expression-input"
                value={expression}
                onChange={handleExpressionChange}
                onSubmit={handleSubmit}
                inputRef={inputRef}
                autoFocus={!isCoarsePointer}
                hasError={hasError}
                invalid={expressionInvalid}
                errorAlertId={hasError ? CALCULATION_ERROR_ID : undefined}
              />
              <div className="mt-2.5 border-t-2 border-ink pt-2.5 sm:mt-4 sm:pt-4">
                <ResultDisplay
                  status={status}
                  result={result}
                  error={error}
                  isCalculating={isCalculating}
                />
              </div>
            </div>

            {/* Keypad */}
            <div className="mt-3 sm:mt-5">
              <Keypad
                onInsert={handleInsert}
                onBackspace={handleBackspace}
                onClear={handleClear}
                onCalculate={handleSubmit}
                isCalculating={isCalculating}
                isExpressionInvalid={isLocallyInvalid}
              />
            </div>

            <p className="mt-3.5 flex items-start gap-2 font-sans text-[12px] leading-relaxed text-ink-soft sm:mt-4">
              <CheckCircleIcon className="mt-0.5 h-3.5 w-3.5 shrink-0 text-success" />
              <span>
                Syntax is checked as you type. Fix errors to enable Calculate; the Go API does the math. Press{' '}
                <Kbd>Enter</Kbd> or <Kbd>=</Kbd>; <span className="font-medium text-ink">Clear</span> resets the
                field.
              </span>
            </p>
          </div>
        </div>
      </section>

      <aside aria-label="Examples and help" className="flex min-w-0 flex-col gap-8">
        <ExampleExpressions examples={EXAMPLE_EXPRESSIONS} onSelect={handleExample} />
        <CalculatorHelp />
      </aside>
    </div>
  )
}

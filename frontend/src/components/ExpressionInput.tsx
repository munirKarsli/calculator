import { useLayoutEffect } from 'react'
import type { KeyboardEvent, RefObject } from 'react'

export interface ExpressionInputProps {
  id: string
  value: string
  onChange: (value: string) => void
  onSubmit: () => void
  inputRef: RefObject<HTMLTextAreaElement | null>
  autoFocus?: boolean
  /** Links the current error alert as the field's description. */
  hasError?: boolean
  /** Sets aria-invalid; true only when the expression itself is at fault. */
  invalid?: boolean
  /** DOM id of the error alert, when one is rendered. */
  errorAlertId?: string | undefined
}

const FALLBACK_MIN_HEIGHT = 44
const FALLBACK_MAX_HEIGHT = 100

/**
 * The auto-grow bounds follow the responsive size tiers via CSS custom
 * properties (44–56px minimum, 100–130px maximum). When CSS is not loaded
 * (jsdom tests), fall back to the mobile values.
 */
function heightBounds(input: HTMLTextAreaElement): { min: number; max: number } {
  const styles = getComputedStyle(input)
  const min = Number.parseFloat(styles.getPropertyValue('--expr-min-height'))
  const max = Number.parseFloat(styles.getPropertyValue('--expr-max-height'))
  return {
    min: Number.isFinite(min) && min > 0 ? min : FALLBACK_MIN_HEIGHT,
    max: Number.isFinite(max) && max > 0 ? max : FALLBACK_MAX_HEIGHT,
  }
}

/**
 * Right-aligned expression display that is also the editable field. Typing is
 * free-form; Enter and `=` submit instead of inserting a newline, and the
 * keypad inserts tokens at the caret. Grows up to three lines, then scrolls.
 */
export function ExpressionInput({
  id,
  value,
  onChange,
  onSubmit,
  inputRef,
  autoFocus = false,
  hasError = false,
  invalid = false,
  errorAlertId,
}: ExpressionInputProps) {
  useLayoutEffect(() => {
    const input = inputRef.current
    if (!input) return
    input.style.height = 'auto'
    const { min, max } = heightBounds(input)
    const nextHeight = Math.min(Math.max(input.scrollHeight, min), max)
    input.style.height = `${nextHeight}px`
  }, [value, inputRef])

  const handleKeyDown = (event: KeyboardEvent<HTMLTextAreaElement>) => {
    if (event.nativeEvent.isComposing) return
    const isSubmitKey =
      event.key === 'Enter' ||
      (event.key === '=' && !event.ctrlKey && !event.metaKey && !event.altKey)
    if (!isSubmitKey) return
    event.preventDefault()
    onSubmit()
  }

  return (
    <div>
      <label htmlFor={id} className="sr-only">
        Expression
      </label>
      <textarea
        id={id}
        ref={inputRef}
        value={value}
        onChange={(event) => onChange(event.target.value)}
        onKeyDown={handleKeyDown}
        rows={1}
        autoFocus={autoFocus}
        spellCheck={false}
        autoComplete="off"
        autoCapitalize="off"
        autoCorrect="off"
        enterKeyHint="go"
        placeholder="Type an expression"
        aria-invalid={invalid || undefined}
        aria-describedby={hasError && errorAlertId ? `${id}-hint ${errorAlertId}` : `${id}-hint`}
        className="expression-input"
      />
      <p id={`${id}-hint`} className="sr-only">
        Type a calculation with numbers, parentheses, decimals, and the operators plus, minus, times,
        divide, power, percent, and sqrt. Press Enter or equals to calculate. The keypad inserts tokens
        at the cursor.
      </p>
    </div>
  )
}

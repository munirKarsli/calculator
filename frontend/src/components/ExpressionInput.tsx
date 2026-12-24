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

const MIN_HEIGHT = 64
const MAX_HEIGHT = 200

/**
 * Auto-growing expression field. Typing is completely free-form; Enter and the
 * `=` key submit instead of inserting a newline, and the keypad inserts tokens
 * at the caret.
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
    const nextHeight = Math.min(Math.max(input.scrollHeight, MIN_HEIGHT), MAX_HEIGHT)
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
      <div className="flex items-center justify-between gap-3">
        <label
          htmlFor={id}
          className="font-mono text-[10px] font-medium uppercase tracking-[0.18em] text-teal-300"
        >
          Expression
        </label>
        <span className="hidden font-mono text-[10px] uppercase tracking-[0.12em] text-slate-400 sm:inline">
          Free typing · Enter or = to calculate
        </span>
      </div>
      <textarea
        id={id}
        ref={inputRef}
        value={value}
        onChange={(event) => onChange(event.target.value)}
        onKeyDown={handleKeyDown}
        rows={2}
        autoFocus={autoFocus}
        spellCheck={false}
        autoComplete="off"
        autoCapitalize="off"
        autoCorrect="off"
        enterKeyHint="go"
        placeholder="e.g. (5 + 3) * 2"
        aria-invalid={invalid || undefined}
        aria-describedby={hasError && errorAlertId ? `${id}-hint ${errorAlertId}` : `${id}-hint`}
        className="mt-2 block w-full resize-none overflow-y-auto bg-transparent font-mono text-[1.35rem] leading-[1.35] tracking-[-0.01em] text-white caret-teal-300 placeholder:text-slate-400 focus:outline-none sm:text-[1.6rem]"
      />
      <p id={`${id}-hint`} className="sr-only">
        Type any expression using numbers, parentheses, decimals, spaces, and the operators plus, minus, times,
        divide, power, percent, and sqrt. Press Enter or equals to calculate. The keypad inserts tokens at the
        cursor.
      </p>
    </div>
  )
}

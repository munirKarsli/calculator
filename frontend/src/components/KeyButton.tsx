import type { PointerEvent, ReactNode } from 'react'

export type KeyButtonVariant = 'digit' | 'operator' | 'function' | 'utility' | 'clear' | 'primary'

export interface KeyButtonProps {
  /** Visible key label. Symbol keys should also pass a descriptive `ariaLabel`. */
  children: ReactNode
  /** Accessible name announced for the key. */
  ariaLabel: string
  onPress: () => void
  variant?: KeyButtonVariant
  disabled?: boolean
  title?: string
  className?: string
}

const VARIANT_CLASSES: Record<KeyButtonVariant, string> = {
  digit:
    'border-ink/25 bg-key text-[17px] font-medium text-ink hover:border-ink/50 hover:bg-white active:bg-paper-dark',
  operator:
    'border-ink bg-ink text-[18px] font-medium text-paper-light hover:bg-[#2e2c27] active:bg-[#11100e]',
  function:
    'border-ink/25 bg-paper-dark/70 text-[15px] font-medium text-ink hover:border-ink/45 hover:bg-paper-dark active:bg-[#ddd4c3]',
  utility:
    'border-ink/25 bg-paper-light text-sm font-medium text-ink-soft hover:border-ink/45 hover:bg-paper-dark active:bg-[#ddd4c3]',
  clear:
    'border-accent/30 bg-accent-soft text-[13px] font-medium text-accent-ink hover:border-accent/60 hover:bg-[#ecd4cd] active:bg-[#e4c6bd]',
  primary:
    'border-ink bg-accent text-xl font-semibold text-paper-light hover:bg-accent-strong active:bg-[#842817]',
}

/**
 * Single calculator key. Clicking it keeps focus (and the caret) in the
 * expression field so tokens can be inserted at the cursor; keyboard users can
 * still tab to any key and activate it.
 */
export function KeyButton({
  children,
  ariaLabel,
  onPress,
  variant = 'digit',
  disabled = false,
  title,
  className = '',
}: KeyButtonProps) {
  const handlePointerDown = (event: PointerEvent<HTMLButtonElement>) => {
    // Mouse and pen clicks keep focus (and the caret) in the expression field.
    // Touch taps keep the browser default so the on-screen keyboard can close.
    if (event.pointerType !== 'touch') {
      event.preventDefault()
    }
  }

  return (
    <button
      type="button"
      aria-label={ariaLabel}
      title={title}
      disabled={disabled}
      onPointerDown={handlePointerDown}
      onClick={onPress}
      className={`inline-flex h-12 min-h-12 select-none items-center justify-center rounded-[3px] border font-mono leading-none transition-[background-color,border-color,color,transform] duration-100 active:translate-y-px disabled:cursor-not-allowed disabled:opacity-45 sm:h-14 ${VARIANT_CLASSES[variant]} ${className}`}
    >
      {children}
    </button>
  )
}

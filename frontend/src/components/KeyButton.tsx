import type { PointerEvent, ReactNode } from 'react'

export type KeyButtonVariant = 'default' | 'accent' | 'destructive' | 'primary'

export interface KeyButtonProps {
  /** Visible key label. Symbol keys should also pass a descriptive `ariaLabel`. */
  children: ReactNode
  /** Accessible name announced for the key. */
  ariaLabel: string
  onPress: () => void
  variant?: KeyButtonVariant
  /** Compact labels (for example sqrt() use the 19px compact type size. */
  compact?: boolean
  disabled?: boolean
  title?: string
  className?: string
}

const VARIANT_CLASSES: Record<KeyButtonVariant, string> = {
  default: '',
  accent: 'key--accent',
  destructive: 'key--destructive',
  primary: 'key--primary',
}

/** Single calculator key. Flat fill changes on hover/press; no scale or shadow. */
export function KeyButton({
  children,
  ariaLabel,
  onPress,
  variant = 'default',
  compact = false,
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
      className={`key ${VARIANT_CLASSES[variant]} ${compact ? 'key--compact' : ''} ${className}`.trim()}
    >
      {children}
    </button>
  )
}

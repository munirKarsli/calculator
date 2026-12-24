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
    'border-white/10 bg-white/[0.06] text-[17px] font-medium text-slate-50 hover:bg-white/[0.11] active:bg-white/[0.15]',
  operator:
    'border-teal-300/20 bg-teal-300/[0.08] text-lg font-medium text-teal-100 hover:border-teal-300/35 hover:bg-teal-300/[0.14] active:bg-teal-300/20',
  function:
    'border-white/[0.08] bg-white/[0.03] text-[15px] text-slate-200 hover:border-white/15 hover:bg-white/[0.07] active:bg-white/[0.1]',
  utility:
    'border-white/[0.08] bg-white/[0.03] text-sm text-slate-300 hover:border-white/15 hover:bg-white/[0.07] active:bg-white/[0.1]',
  clear:
    'border-rose-300/15 bg-rose-400/[0.06] text-[13px] text-rose-100 hover:border-rose-300/30 hover:bg-rose-400/[0.12] active:bg-rose-400/[0.16]',
  primary:
    'border-transparent bg-linear-to-r from-teal-300 via-sky-300 to-indigo-300 text-xl font-semibold text-slate-950 shadow-lg shadow-teal-500/20 hover:brightness-110 active:brightness-95',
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
      className={`inline-flex h-12 select-none items-center justify-center rounded-xl border font-mono leading-none transition-colors disabled:cursor-not-allowed disabled:opacity-50 sm:h-[3.25rem] ${VARIANT_CLASSES[variant]} ${className}`}
    >
      {children}
    </button>
  )
}

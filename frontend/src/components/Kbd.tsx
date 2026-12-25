import type { ReactNode } from 'react'

/** Small keyboard key hint used in helper copy. */
export function Kbd({ children }: { children: ReactNode }) {
  return (
    <kbd className="inline-flex min-w-5 items-center justify-center rounded-[2px] border border-ink/40 bg-key px-1.5 py-0.5 font-mono text-[10px] font-medium leading-none text-ink shadow-[0_1px_0_rgba(31,29,25,0.25)]">
      {children}
    </kbd>
  )
}

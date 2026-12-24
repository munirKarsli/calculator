import type { ReactNode } from 'react'

/** Small keyboard key hint used in helper copy. */
export function Kbd({ children }: { children: ReactNode }) {
  return (
    <kbd className="inline-flex min-w-5 items-center justify-center rounded border border-white/15 bg-white/[0.06] px-1.5 py-0.5 font-mono text-[10px] font-medium leading-none text-slate-200">
      {children}
    </kbd>
  )
}

import { Calculator } from './components/Calculator'
import { LogoMark } from './components/Icons'

export default function App() {
  return (
    <div className="relative min-h-dvh overflow-x-clip bg-canvas text-slate-100 antialiased">
      <a
        href="#main"
        className="sr-only focus:not-sr-only focus:fixed focus:left-4 focus:top-4 focus:z-50 focus:inline-flex focus:h-10 focus:items-center focus:rounded-full focus:bg-teal-300 focus:px-4 focus:text-sm focus:font-semibold focus:text-slate-950 focus:outline-white"
      >
        Skip to content
      </a>

      <div aria-hidden="true" className="pointer-events-none fixed inset-0 z-0 overflow-hidden">
        <div className="page-atmosphere absolute inset-0" />
        <div className="page-grid absolute inset-0" />
        <div className="absolute inset-x-0 top-0 h-px bg-linear-to-r from-transparent via-teal-300/50 to-transparent" />
      </div>

      <div className="relative z-10 mx-auto flex min-h-dvh w-full max-w-6xl flex-col px-5 sm:px-8 lg:px-10">
        <header className="flex items-center justify-between gap-4 border-b border-white/[0.07] py-5">
          <div className="flex min-w-0 items-center gap-3">
            <LogoMark className="h-9 w-9 shrink-0" />
            <span className="text-[17px] font-semibold tracking-tight text-white">Calculator</span>
          </div>
          <span className="inline-flex shrink-0 items-center gap-2 rounded-full border border-white/10 bg-white/[0.03] px-3 py-1.5 font-mono text-[10px] font-medium uppercase tracking-[0.14em] text-slate-300">
            <span aria-hidden="true" className="h-1.5 w-1.5 rounded-full bg-teal-300" />
            Go API<span className="hidden sm:inline"> engine</span>
          </span>
        </header>

        <main id="main" className="flex-1">
          <section aria-labelledby="hero-title" className="pt-8 pb-7 sm:pt-10 sm:pb-8">
            <p className="inline-flex items-center gap-2 rounded-full border border-teal-300/20 bg-teal-300/[0.06] px-3 py-1.5 font-mono text-[10px] font-medium uppercase tracking-[0.18em] text-teal-200">
              <span
                aria-hidden="true"
                className="h-1.5 w-1.5 rounded-full bg-teal-300 ring-2 ring-teal-300/20"
              />
              Expression calculator
            </p>
            <h1
              id="hero-title"
              className="mt-5 text-balance text-[2.35rem] font-semibold leading-[1.05] tracking-[-0.035em] text-white sm:text-[2.9rem] lg:text-[3.25rem]"
            >
              Expressions in.{' '}
              <span className="bg-linear-to-r from-teal-200 via-sky-300 to-indigo-300 bg-clip-text text-transparent">
                Answers out.
              </span>
            </h1>
            <p className="mt-4 max-w-4xl text-pretty text-[15px] leading-relaxed text-slate-400 sm:text-base">
              Type freely or tap the keys — parentheses, precedence, powers, roots, and percentages are evaluated
              by the Go API.
            </p>
          </section>

          <Calculator />
        </main>

        <footer className="mt-auto flex flex-col gap-2.5 border-t border-white/[0.07] py-6 text-xs leading-relaxed text-slate-400 sm:flex-row sm:items-start sm:justify-between sm:gap-8">
          <p className="shrink-0">Calculator — React + Go expression engine.</p>
          <p className="max-w-xl text-pretty sm:text-right">
            <span className="font-medium text-slate-300">Demo credential:</span>{' '}
            <code className="font-mono text-[11px] text-slate-300">VITE_CALCULATOR_API_KEY</code> ships in this
            browser bundle and is visible to anyone — it is not a secret. Keep real API keys server-side.
          </p>
        </footer>
      </div>
    </div>
  )
}

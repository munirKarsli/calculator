import type { ComponentType, ReactNode, SVGProps } from 'react'
import { StatusPanel } from './components/StatusPanel'
import {
  AppWindowIcon,
  ArrowDownIcon,
  CodeIcon,
  FlaskIcon,
  LogoMark,
  ServerIcon,
  ShieldCheckIcon,
} from './components/Icons'
import { useBackendStatus } from './hooks/useBackendStatus'
import { getApiBaseUrl, isApiKeyConfigured } from './lib/api'

const STACK = ['React 19', 'TypeScript 7', 'Vite 8', 'Tailwind CSS 4', 'Vitest 5', 'Go + Chi']

function Code({ children }: { children: ReactNode }) {
  return (
    <code className="rounded-md border border-white/10 bg-white/[0.05] px-1.5 py-0.5 font-mono text-[0.85em] text-teal-100">
      {children}
    </code>
  )
}

interface WiredItem {
  icon: ComponentType<SVGProps<SVGSVGElement>>
  title: string
  body: ReactNode
}

const WIRED_ITEMS: WiredItem[] = [
  {
    icon: AppWindowIcon,
    title: 'Frontend foundation',
    body: (
      <>
        React 19 + TypeScript 7 in strict mode, bundled by Vite 8 and styled with Tailwind CSS 4. No
        UI kit, no external fonts, no images.
      </>
    ),
  },
  {
    icon: CodeIcon,
    title: 'Typed API client',
    body: (
      <>
        <Code>getHealth()</Code> and <Code>getPing()</Code> wrap fetch with lazy env config, safe JSON
        parsing, and a structured <Code>ApiError</Code>.
      </>
    ),
  },
  {
    icon: ShieldCheckIcon,
    title: 'Key-based auth & rate limits',
    body: (
      <>
        The API key travels only on protected requests. 401, 429, and network failures map to
        plain-language guidance.
      </>
    ),
  },
  {
    icon: ServerIcon,
    title: 'Go + Chi backend',
    body: (
      <>
        Public <Code>/healthz</Code>, key-protected <Code>/api/v1/ping</Code>, rate limiting, and one
        JSON error envelope.
      </>
    ),
  },
  {
    icon: FlaskIcon,
    title: 'Tests without the network',
    body: (
      <>
        Vitest 5 and Testing Library cover the client and every page state with mocked fetch.
      </>
    ),
  },
]

interface RoadmapItem {
  step: string
  title: string
  body: ReactNode
}

const ROADMAP_ITEMS: RoadmapItem[] = [
  {
    step: '01',
    title: 'Expression engine',
    body: 'A parser and evaluator with parentheses, operator precedence, and clear error messages.',
  },
  {
    step: '02',
    title: 'Calculate endpoint',
    body: (
      <>
        A dedicated <Code>POST /api/v1/calculate</Code> route that validates expressions and returns
        structured results.
      </>
    ),
  },
  {
    step: '03',
    title: 'Keypad interface',
    body: 'A responsive keypad and display with keyboard support, wired to the live engine.',
  },
]

export default function App() {
  const { health, ping, isChecking, lastCheckedAt, refresh } = useBackendStatus()
  const baseUrl = getApiBaseUrl()
  const apiKeyConfigured = isApiKeyConfigured()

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
        <header className="flex items-center justify-between gap-4 border-b border-white/[0.07] py-5 sm:py-6">
          <div className="flex min-w-0 items-center gap-3">
            <LogoMark className="h-9 w-9 shrink-0" />
            <div className="flex min-w-0 items-center gap-3">
              <span className="text-[17px] font-semibold tracking-tight text-white">Calculator</span>
              <span aria-hidden="true" className="hidden h-4 w-px bg-white/15 sm:block" />
              <span className="hidden font-mono text-[10px] font-medium uppercase tracking-[0.18em] text-slate-400 sm:inline">
                Foundation
              </span>
            </div>
          </div>
          <span className="inline-flex shrink-0 items-center gap-2 rounded-full border border-white/10 bg-white/[0.03] px-3 py-1.5 font-mono text-[10px] font-medium uppercase tracking-[0.14em] text-slate-300">
            <span aria-hidden="true" className="h-1.5 w-1.5 rounded-full bg-teal-300" />
            Milestone 01<span className="hidden sm:inline">{' / 02'}</span>
          </span>
        </header>

        <main id="main" className="flex-1">
          <div className="grid gap-10 py-10 sm:gap-12 sm:py-14 lg:grid-cols-[minmax(0,1.08fr)_minmax(0,0.92fr)] lg:items-center lg:gap-14 lg:py-16">
            <section aria-labelledby="hero-title" className="min-w-0">
              <p className="inline-flex items-center gap-2 rounded-full border border-teal-300/20 bg-teal-300/[0.06] px-3 py-1.5 font-mono text-[10px] font-medium uppercase tracking-[0.18em] text-teal-200">
                <span
                  aria-hidden="true"
                  className="h-1.5 w-1.5 rounded-full bg-teal-300 ring-2 ring-teal-300/20"
                />
                Foundation ready
              </p>

              <h1
                id="hero-title"
                className="mt-6 text-balance text-[2.35rem] font-semibold leading-[1.06] tracking-[-0.035em] text-white sm:text-[3.2rem] lg:text-[3.65rem]"
              >
                <span className="block">The foundation is ready.</span>
                <span className="mt-1 block bg-linear-to-r from-teal-200 via-sky-300 to-indigo-300 bg-clip-text text-transparent">
                  The calculator is next.
                </span>
              </h1>

              <p className="mt-6 max-w-xl text-pretty text-[15px] leading-relaxed text-slate-400 sm:text-base">
                Milestone 01 connects the React + TypeScript frontend to the Go API: a typed client,
                env-based config, API-key auth, and rate-limit handling. The expression engine and
                keypad land in Milestone 02 — there's nothing to calculate yet.
              </p>

              <ul aria-label="Technology stack" className="mt-7 flex flex-wrap gap-2">
                {STACK.map((item) => (
                  <li
                    key={item}
                    className="rounded-full border border-white/10 bg-white/[0.03] px-2.5 py-1 font-mono text-[11px] text-slate-300"
                  >
                    {item}
                  </li>
                ))}
              </ul>

              <div className="mt-8 flex flex-wrap items-center gap-x-5 gap-y-3">
                <a
                  href="#whats-wired"
                  className="inline-flex h-11 items-center gap-2 rounded-full border border-white/15 bg-white/[0.04] px-5 text-sm font-medium text-white transition-colors hover:border-teal-300/40 hover:bg-teal-300/10"
                >
                  See what's wired
                  <ArrowDownIcon className="h-4 w-4" />
                </a>
                <p className="font-mono text-[10px] uppercase tracking-[0.14em] text-slate-400">
                  Platform only — no keypad or evaluator yet
                </p>
              </div>
            </section>

            <StatusPanel
              health={health}
              ping={ping}
              isChecking={isChecking}
              lastCheckedAt={lastCheckedAt}
              onRecheck={refresh}
              baseUrl={baseUrl}
              apiKeyConfigured={apiKeyConfigured}
            />
          </div>

          <div className="grid gap-10 border-t border-white/[0.07] py-12 sm:py-14 lg:grid-cols-[1.05fr_0.95fr] lg:gap-14">
            <section
              id="whats-wired"
              aria-labelledby="wired-heading"
              className="min-w-0 scroll-mt-8"
            >
              <p className="font-mono text-[10px] font-medium uppercase tracking-[0.2em] text-teal-300">
                In this milestone
              </p>
              <h2
                id="wired-heading"
                className="mt-2.5 text-2xl font-semibold tracking-tight text-white sm:text-[1.75rem]"
              >
                What's wired
              </h2>
              <p className="mt-2.5 max-w-lg text-sm leading-relaxed text-slate-400">
                The platform pieces are in place and covered by tests — ready for the engine to plug
                into.
              </p>

              <ul className="mt-6 divide-y divide-white/[0.06] border-y border-white/[0.06]">
                {WIRED_ITEMS.map(({ icon: Icon, title, body }) => (
                  <li key={title} className="flex gap-4 py-4">
                    <span className="mt-0.5 flex h-9 w-9 shrink-0 items-center justify-center rounded-xl border border-teal-300/15 bg-teal-300/[0.06] text-teal-200">
                      <Icon className="h-[18px] w-[18px]" />
                    </span>
                    <div className="min-w-0">
                      <h3 className="text-sm font-semibold tracking-tight text-slate-100 sm:text-[15px]">
                        {title}
                      </h3>
                      <p className="mt-1 text-[13px] leading-relaxed text-slate-400 sm:text-sm">
                        {body}
                      </p>
                    </div>
                  </li>
                ))}
              </ul>
            </section>

            <section id="roadmap" aria-labelledby="next-heading" className="min-w-0">
              <div className="relative overflow-hidden rounded-3xl border border-white/10 bg-panel/80 p-6 shadow-xl shadow-black/40 sm:p-7">
                <div
                  aria-hidden="true"
                  className="pointer-events-none absolute -right-20 -top-24 h-56 w-56 rounded-full bg-indigo-500/10 blur-3xl"
                />
                <div
                  aria-hidden="true"
                  className="pointer-events-none absolute -bottom-24 -left-16 h-48 w-48 rounded-full bg-teal-400/10 blur-3xl"
                />
                <span
                  aria-hidden="true"
                  className="pointer-events-none absolute -right-2 -top-5 select-none font-mono text-[8.5rem] leading-none text-white/[0.035]"
                >
                  ÷
                </span>

                <div className="relative">
                  <p className="font-mono text-[10px] font-medium uppercase tracking-[0.2em] text-teal-300">
                    Roadmap · Milestone 02
                  </p>
                  <h2
                    id="next-heading"
                    className="mt-2.5 text-2xl font-semibold tracking-tight text-white sm:text-[1.75rem]"
                  >
                    Next: the calculator itself
                  </h2>
                  <p className="mt-2.5 max-w-md text-sm leading-relaxed text-slate-400">
                    Milestone 02 turns this foundation into a working calculator.
                  </p>

                  <ol className="mt-7 space-y-5">
                    {ROADMAP_ITEMS.map(({ step, title, body }) => (
                      <li key={step} className="flex gap-3.5">
                        <span className="mt-0.5 flex h-7 w-7 shrink-0 items-center justify-center rounded-full border border-teal-300/25 bg-teal-300/[0.08] font-mono text-[10px] font-medium text-teal-200">
                          {step}
                        </span>
                        <div className="min-w-0">
                          <h3 className="text-sm font-semibold tracking-tight text-white sm:text-[15px]">
                            {title}
                          </h3>
                          <p className="mt-1 text-[13px] leading-relaxed text-slate-400 sm:text-sm">
                            {body}
                          </p>
                        </div>
                      </li>
                    ))}
                  </ol>

                  <p className="mt-7 border-t border-white/[0.07] pt-5 text-[13px] leading-relaxed text-slate-400">
                    The calculator itself is not implemented yet — Milestone 01 ships the platform
                    only.
                  </p>
                </div>
              </div>
            </section>
          </div>
        </main>

        <footer className="mt-auto flex flex-col gap-2.5 border-t border-white/[0.07] py-6 text-xs text-slate-400 sm:flex-row sm:items-center sm:justify-between sm:gap-4">
          <p>Calculator — Foundation milestone 01</p>
          <p className="font-mono text-[10px] uppercase tracking-[0.14em]">
            No UI kit · no external fonts · inline SVG only
          </p>
        </footer>
      </div>
    </div>
  )
}

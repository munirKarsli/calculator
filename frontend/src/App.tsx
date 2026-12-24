import { ApiKeyModal } from './components/ApiKeyModal'
import { Calculator } from './components/Calculator'
import { KeyIcon, LogoMark } from './components/Icons'
import { useApiKey } from './hooks/useApiKey'

export default function App() {
  const { apiKey, isConfigured, modal, openKeyModal, handleKeyRejected, handleKeyVerified } = useApiKey()
  const isModalOpen = modal !== null
  const keyActionLabel = isConfigured ? 'Update API key' : 'Set API key'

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

      {/* The page behind the API key dialog is inert while the dialog is open:
          it cannot be focused or clicked, and the dialog traps Tab. */}
      <div
        inert={isModalOpen}
        className="relative z-10 mx-auto flex min-h-dvh w-full max-w-6xl flex-col px-5 sm:px-8 lg:px-10"
      >
        <header className="flex flex-col gap-3 border-b border-white/[0.07] py-4 sm:flex-row sm:items-center sm:justify-between sm:gap-4 sm:py-5">
          <div className="flex min-w-0 items-center gap-3">
            <LogoMark className="h-9 w-9 shrink-0" />
            <span className="text-[17px] font-semibold tracking-tight text-white">Calculator</span>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <span
              className={`inline-flex min-h-7 items-center gap-2 rounded-full border px-3 py-1.5 font-mono text-[10px] font-medium uppercase tracking-[0.12em] ${
                isConfigured
                  ? 'border-teal-300/20 bg-teal-300/[0.06] text-teal-100'
                  : 'border-amber-300/25 bg-amber-300/[0.07] text-amber-100'
              }`}
            >
              <span
                aria-hidden="true"
                className={`h-1.5 w-1.5 rounded-full ${isConfigured ? 'bg-teal-300' : 'bg-amber-300'}`}
              />
              {isConfigured ? 'API key configured' : 'API key required'}
            </span>
            <button
              type="button"
              onClick={openKeyModal}
              className="inline-flex h-10 items-center gap-2 rounded-full border border-white/15 bg-white/[0.04] px-3.5 text-xs font-medium text-slate-100 transition-colors hover:border-teal-300/40 hover:bg-teal-300/10 focus:outline-none focus-visible:ring-2 focus-visible:ring-teal-300/40"
            >
              <KeyIcon className="h-3.5 w-3.5" />
              {keyActionLabel}
            </button>
          </div>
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

          <Calculator apiKey={apiKey} onKeyRejected={handleKeyRejected} />
        </main>

        <footer className="mt-auto flex flex-col gap-2.5 border-t border-white/[0.07] py-6 text-xs leading-relaxed text-slate-400 sm:flex-row sm:items-start sm:justify-between sm:gap-8">
          <p className="shrink-0">Calculator — React + Go expression engine.</p>
          <p className="max-w-xl text-pretty sm:text-right">
            <span className="font-medium text-slate-300">Session key:</span> your API key is entered in this
            browser, verified with the API, and kept in{' '}
            <code className="font-mono text-[11px] text-slate-300">sessionStorage</code> for this browser
            session only — never compiled into the bundle. Anyone with access to this browser or its devtools
            can read it, so use a demo key, not a production secret.
          </p>
        </footer>
      </div>

      {modal ? (
        <ApiKeyModal
          // A replaced request (e.g. calculation 401 while Update is open) must
          // remount the dialog so local field/error/verification state resets.
          key={modal.requestId}
          mode={modal.mode}
          initialValue={modal.initialValue}
          initialError={modal.initialError}
          returnFocusTo={modal.returnFocusTo}
          onVerified={handleKeyVerified}
        />
      ) : null}
    </div>
  )
}

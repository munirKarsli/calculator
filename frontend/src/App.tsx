import { ApiKeyModal } from './components/ApiKeyModal'
import { Calculator } from './components/Calculator'
import { KeyIcon, LogoMark } from './components/Icons'
import { useApiKey } from './hooks/useApiKey'

export default function App() {
  const {
    apiKey,
    isConfigured,
    modal,
    openKeyModal,
    handleKeyRejected,
    handleKeyVerified,
    closeKeyModal,
  } = useApiKey()
  const isModalOpen = modal !== null
  const keyActionLabel = isConfigured ? 'Update API key' : 'Set API key'

  return (
    <div className="min-h-dvh bg-paper text-ink antialiased">
      <a
        href="#main"
        className="sr-only focus:not-sr-only focus:fixed focus:left-4 focus:top-4 focus:z-50 focus:inline-flex focus:h-11 focus:items-center focus:border focus:border-ink focus:bg-ink focus:px-4 focus:text-sm focus:font-medium focus:text-paper-light"
      >
        Skip to content
      </a>

      {/* The page behind the API key dialog is inert while the dialog is open:
          it cannot be focused or clicked, and the dialog traps Tab. */}
      <div inert={isModalOpen} className="flex min-h-dvh flex-col">
        <header className="border-b-2 border-ink">
          <div className="mx-auto flex w-full max-w-[1180px] flex-wrap items-center gap-x-2 gap-y-2 px-4 py-3 sm:gap-x-3 sm:px-6 sm:py-4 lg:px-8">
            <div className="mr-auto flex min-w-0 items-center gap-3">
              <LogoMark className="h-8 w-8 shrink-0 sm:h-9 sm:w-9" />
              <div className="min-w-0">
                <span className="block font-serif text-[1.2rem] font-semibold leading-none tracking-[-0.01em] text-ink sm:text-[1.35rem]">
                  Calculator
                </span>
                <span className="mt-1 hidden font-mono text-[10px] leading-none text-ink-faint sm:block">
                  expression engine
                </span>
              </div>
            </div>

            <span className="order-3 inline-flex w-full items-center gap-2 font-mono text-[11px] text-ink-soft sm:order-2 sm:w-auto">
              <span
                aria-hidden="true"
                className={`h-2 w-2 ${isConfigured ? 'bg-success' : 'bg-warning'}`}
              />
              {isConfigured ? 'API key configured' : 'API key required'}
            </span>
            <button
              type="button"
              onClick={openKeyModal}
              className="order-2 inline-flex min-h-11 items-center gap-1.5 rounded-[2px] border border-ink/70 bg-paper-light px-2.5 font-sans text-[11px] font-medium text-ink transition-colors duration-150 hover:bg-ink hover:text-paper-light active:translate-y-px sm:order-3 sm:gap-2 sm:px-3.5 sm:text-[12px]"
            >
              <KeyIcon className="h-3.5 w-3.5" />
              {keyActionLabel}
            </button>
          </div>
        </header>

        <main
          id="main"
          className="mx-auto w-full max-w-[1180px] flex-1 px-4 pt-4 pb-10 sm:px-6 sm:pt-10 sm:pb-16 lg:px-8"
        >
          <section
            aria-labelledby="hero-title"
            className="grid gap-3 border-b border-ink/20 pb-4 sm:gap-4 sm:pb-8 lg:grid-cols-12 lg:items-end lg:gap-8"
          >
            <h1
              id="hero-title"
              className="text-balance font-serif text-[clamp(1.95rem,8.4vw,3.1rem)] font-semibold leading-[0.98] tracking-[-0.025em] text-ink sm:text-[clamp(2.6rem,6.4vw,4.1rem)] lg:col-span-7"
            >
              The <em className="italic">whole expression</em>,<br className="hidden sm:block" /> in one line
              <span className="text-accent">.</span>
            </h1>
            <p className="max-w-md text-pretty font-serif text-[15px] leading-relaxed text-ink-soft sm:text-base lg:col-span-5 lg:justify-self-end lg:pb-1">
              Parentheses, powers, roots, and percentages, evaluated by the Go API. The browser checks the
              syntax first.
            </p>
          </section>

          <div className="pt-5 sm:pt-8">
            <Calculator apiKey={apiKey} onKeyRejected={handleKeyRejected} />
          </div>
        </main>

        <footer className="mt-auto border-t-2 border-ink">
          <div className="mx-auto grid w-full max-w-[1180px] gap-4 px-4 py-5 pb-[max(1.25rem,env(safe-area-inset-bottom))] sm:grid-cols-[minmax(0,0.8fr)_minmax(0,1.4fr)] sm:gap-8 sm:px-6 sm:py-6 lg:px-8">
            <div className="flex flex-col gap-1">
              <p className="font-serif text-base font-semibold text-ink">Calculator</p>
              <p className="font-mono text-[11px] leading-relaxed text-ink-faint">
                React frontend, Go expression engine.
              </p>
              <a
                href="https://github.com/munirKarsli/calculator"
                target="_blank"
                rel="noreferrer"
                className="inline-flex min-h-11 w-fit items-center font-mono text-[11px] text-ink-soft underline decoration-ink/30 underline-offset-4 transition-colors hover:text-accent"
              >
                Source on GitHub
              </a>
            </div>
            <p className="max-w-2xl font-sans text-[12px] leading-relaxed text-ink-soft sm:justify-self-end">
              <span className="font-medium text-ink">Session key:</span> entered in this browser, verified with
              the API, and kept in <code className="font-mono text-[11px]">sessionStorage</code> for this session
              only. It is never compiled into the bundle. Anyone with access to this browser or devtools can read
              it, so use a demo key, not a production secret.
            </p>
          </div>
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
          onCancel={closeKeyModal}
        />
      ) : null}
    </div>
  )
}

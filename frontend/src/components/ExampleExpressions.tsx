import { ArrowRightIcon } from './Icons'

export interface ExampleExpressionsProps {
  examples: readonly string[]
  /** Fills the expression field with the example and submits it to the API. */
  onSelect: (expression: string) => void
}

/** One-click example expressions; each button fills the input and calculates. */
export function ExampleExpressions({ examples, onSelect }: ExampleExpressionsProps) {
  return (
    <section
      aria-labelledby="examples-heading"
      className="relative overflow-clip rounded-3xl border border-white/10 bg-panel/80 p-5 shadow-xl shadow-black/30 sm:p-6"
    >
      <div
        aria-hidden="true"
        className="pointer-events-none absolute -right-20 -top-24 h-44 w-44 rounded-full bg-indigo-500/10 blur-3xl"
      />
      <div className="relative">
        <p className="font-mono text-[10px] font-medium uppercase tracking-[0.2em] text-teal-300">
          One-click demos
        </p>
        <h2 id="examples-heading" className="mt-2 text-lg font-semibold tracking-tight text-white sm:text-xl">
          Try an example
        </h2>
        <p className="mt-1.5 text-[13px] leading-relaxed text-slate-400">
          Each one fills the expression and sends it to the API.
        </p>
        <ul className="mt-4 space-y-2">
          {examples.map((example) => (
            <li key={example}>
              <button
                type="button"
                onClick={() => onSelect(example)}
                aria-label={`Use example: ${example}`}
                className="group flex min-h-11 w-full items-center justify-between gap-3 rounded-xl border border-white/[0.08] bg-white/[0.03] px-3.5 py-2.5 text-left font-mono text-[13px] text-slate-200 transition-colors hover:border-teal-300/30 hover:bg-teal-300/[0.08] hover:text-white"
              >
                <span className="break-all">{example}</span>
                <ArrowRightIcon className="h-3.5 w-3.5 shrink-0 text-slate-400 transition-colors group-hover:text-teal-200" />
              </button>
            </li>
          ))}
        </ul>
      </div>
    </section>
  )
}

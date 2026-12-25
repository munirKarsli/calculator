import { ArrowRightIcon } from './Icons'

export interface ExampleExpressionsProps {
  examples: readonly string[]
  /** Fills the expression field with the example and submits it to the API. */
  onSelect: (expression: string) => void
}

/** One-click example expressions; each button fills the input and calculates. */
export function ExampleExpressions({ examples, onSelect }: ExampleExpressionsProps) {
  return (
    <section aria-labelledby="examples-heading" className="min-w-0">
      <div className="flex items-baseline justify-between gap-3">
        <h2
          id="examples-heading"
          className="font-serif text-[1.6rem] font-semibold leading-tight tracking-[-0.015em] text-ink"
        >
          Try an example
        </h2>
        <span className="hidden font-mono text-[10px] text-ink-faint sm:inline">Click to run</span>
      </div>
      <p className="mt-2 max-w-sm font-sans text-[12.5px] leading-relaxed text-ink-soft">
        Each one fills the field and sends it to the API.
      </p>
      <ol className="mt-4 grid grid-cols-2 gap-2 sm:block sm:border-t sm:border-ink/20">
        {examples.map((example, index) => {
          const isLastOdd = index === examples.length - 1 && examples.length % 2 === 1
          return (
            <li
              key={example}
              className={`${isLastOdd ? 'col-span-2 sm:col-span-1' : ''} sm:border-b sm:border-ink/15`}
            >
              <button
                type="button"
                onClick={() => onSelect(example)}
                aria-label={`Use example: ${example}`}
                className="group flex min-h-12 w-full items-center justify-between gap-2 rounded-[2px] border border-ink/25 bg-paper-light px-3 py-2 text-left font-mono text-[12.5px] leading-snug text-ink transition-colors duration-150 hover:border-ink hover:bg-white active:bg-paper-dark sm:min-h-11 sm:border-0 sm:bg-transparent sm:px-0 sm:py-2.5 sm:hover:border-0 sm:hover:bg-transparent"
              >
                <span className="hidden w-6 shrink-0 font-mono text-[10px] text-accent sm:inline">
                  {String(index + 1).padStart(2, '0')}
                </span>
                <span className="min-w-0 flex-1 break-all">{example}</span>
                <ArrowRightIcon className="hidden h-3.5 w-3.5 shrink-0 text-ink-faint transition-colors duration-150 group-hover:text-accent sm:block" />
              </button>
            </li>
          )
        })}
      </ol>
    </section>
  )
}

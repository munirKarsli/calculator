interface SyntaxNote {
  token: string
  description: string
}

const SYNTAX_NOTES: SyntaxNote[] = [
  { token: '( … )', description: 'Grouping — nest as deep as you need.' },
  { token: 'sqrt( … )', description: 'Square root; parentheses required.' },
  { token: '^', description: 'Power, right-associative: 2 ^ 3 ^ 2 = 512.' },
  { token: '%', description: 'Postfix percent: 50% is 0.5, 200 * 10% is 20.' },
  { token: '-', description: 'Unary minus binds looser than ^: -2 ^ 2 = -4.' },
]

/**
 * Compact syntax cheat sheet. The demo-credential disclosure lives in the page
 * footer, so it is visible without opening any help panel.
 */
export function CalculatorHelp() {
  return (
    <section
      aria-labelledby="help-heading"
      className="relative overflow-clip rounded-3xl border border-white/10 bg-panel/80 p-5 shadow-xl shadow-black/30 sm:p-6"
    >
      <div
        aria-hidden="true"
        className="pointer-events-none absolute -bottom-24 -left-16 h-44 w-44 rounded-full bg-teal-400/10 blur-3xl"
      />
      <div className="relative">
        <p className="font-mono text-[10px] font-medium uppercase tracking-[0.2em] text-teal-300">
          Good to know
        </p>
        <h2 id="help-heading" className="mt-2 text-lg font-semibold tracking-tight text-white sm:text-xl">
          How it works
        </h2>
        <p className="mt-1.5 text-[13px] leading-relaxed text-slate-400">
          Your expression is sent to{' '}
          <code className="font-mono text-[11px] text-slate-300">POST /api/v1/calculate</code> and evaluated by the
          Go engine — no math runs in the browser.
        </p>

        <ul className="mt-4 divide-y divide-white/[0.06] border-y border-white/[0.06]">
          {SYNTAX_NOTES.map((note) => (
            <li key={note.token} className="flex items-center gap-3 py-1.5">
              <code className="w-[4.75rem] shrink-0 rounded-md border border-white/10 bg-white/[0.05] px-1.5 py-1 text-center font-mono text-[11px] leading-none text-teal-100">
                {note.token}
              </code>
              <span className="text-pretty text-[12px] leading-relaxed text-slate-400">
                {note.description}
              </span>
            </li>
          ))}
        </ul>

        <p className="mt-3 text-[12px] leading-relaxed text-slate-400">
          Explicit operators only: write <code className="font-mono text-[11px] text-slate-300">2 * (3)</code>, not{' '}
          <code className="font-mono text-[11px] text-slate-300">2(3)</code>.{' '}
          <code className="font-mono text-[11px] text-slate-300">sqrt</code> is the only function.
        </p>
      </div>
    </section>
  )
}

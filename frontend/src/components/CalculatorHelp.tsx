import { KeyIcon } from './Icons'

interface SyntaxNote {
  token: string
  description: string
}

const SYNTAX_NOTES: SyntaxNote[] = [
  { token: '( … )', description: 'Grouping. Nest as deep as you need.' },
  { token: 'sqrt( … )', description: 'Square root. Parentheses required.' },
  { token: '^', description: 'Power, right-associative: 2 ^ 3 ^ 2 = 512.' },
  { token: '%', description: 'Postfix percent: 50% is 0.5; 200 * 10% is 20.' },
  { token: '-', description: 'Unary minus binds looser than ^: -2 ^ 2 = -4.' },
]

/**
 * Compact syntax cheat sheet plus the honest session-key disclosure (the same
 * caveat also appears in the page footer and the API key dialog).
 */
export function CalculatorHelp() {
  return (
    <section aria-labelledby="help-heading" className="min-w-0 border-t border-ink/20 pt-6 sm:border-t-0 sm:pt-0">
      <h2
        id="help-heading"
        className="font-serif text-[1.6rem] font-semibold leading-tight tracking-[-0.015em] text-ink"
      >
        How it works
      </h2>
      <p className="mt-2.5 max-w-prose font-serif text-[14px] leading-relaxed text-ink-soft sm:text-[15px]">
        Syntax is checked in your browser as you type; fix any highlighted error to enable calculation. Then
        your expression is sent to{' '}
        <code className="break-all font-mono text-[12px] text-ink">POST /api/v1/calculate</code> and evaluated
        by the Go engine. No math runs in the browser.
      </p>

      <dl className="mt-5 border-y border-ink/20">
        {SYNTAX_NOTES.map((note, index) => (
          <div
            key={note.token}
            className={`grid grid-cols-[4.5rem_minmax(0,1fr)] gap-3 py-2 sm:grid-cols-[5.25rem_minmax(0,1fr)] ${
              index < SYNTAX_NOTES.length - 1 ? 'border-b border-ink/15' : ''
            }`}
          >
            <dt className="font-mono text-[11.5px] leading-relaxed text-accent">{note.token}</dt>
            <dd className="text-pretty font-sans text-[12.5px] leading-relaxed text-ink-soft">
              {note.description}
            </dd>
          </div>
        ))}
      </dl>

      <p className="mt-4 font-sans text-[12.5px] leading-relaxed text-ink-soft">
        Write explicit operators:{' '}
        <code className="break-all font-mono text-[11.5px] text-ink">2 * (3)</code>, not{' '}
        <code className="font-mono text-[11.5px] text-ink">2(3)</code>.{' '}
        <code className="font-mono text-[11.5px] text-ink">sqrt</code> is the only function.
      </p>

      <aside className="mt-5 border-l-[3px] border-accent bg-accent-wash px-4 py-3.5">
        <p className="flex items-start gap-2 font-sans text-[12px] leading-relaxed text-ink-soft">
          <KeyIcon className="mt-0.5 h-3.5 w-3.5 shrink-0 text-accent" />
          <span>
            <span className="font-medium text-ink">Your API key:</span> verified with{' '}
            <code className="break-all font-mono text-[11px] text-ink">GET /api/v1/ping</code>, then kept in
            this browser&apos;s <code className="font-mono text-[11px] text-ink">sessionStorage</code> for this
            session and sent as <code className="font-mono text-[11px] text-ink">X-API-Key</code>. It is never
            built into the bundle. Anyone with access to this browser or its devtools can read it; use a demo
            key, not a production secret.
          </span>
        </p>
      </aside>
    </section>
  )
}

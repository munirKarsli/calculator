# No AI slop design eval

Run this after a design pass. Answer each item pass or fail. Fix failures before presenting the work.

## Subject and concept

1. Is there one visual idea derived from this product's task, not a generic "modern minimal" template?
2. Would the page fail the portability test if the logo and name were removed?
3. Does the design avoid replacing one cliché with another (neo-brutalism, terminal, generic editorial beige) without a product reason?

## Visual tells

1. Are gradients, glow blobs, blurred glass, gradient text, and luminous borders absent unless the metaphor requires them?
2. Are pill badges, tracked uppercase eyebrow labels, emoji/sparkle icons, decorative card stacks, and fake metrics removed?
3. Is the accent color used sparingly and consistently?
4. Are type families limited to deliberate roles (display/prose, computation, UI) with a consistent scale?
5. Is the layout built from a clear grid, rules, and spacing rather than nested rounded cards and shadows?

## Copy

1. Does every heading, label, empty state, error, and helper line pass the `no-ai-slop` rules (no binary contrasts, dramatic fragments, colon reveals, throat-clearing, puffery, fake-profound endings)?
2. Does the page state what the tool does in concrete terms instead of marketing slogans?
3. Are security and session-key caveats plain facts, not fine print hidden by design?

## States and accessibility

1. Are idle, loading, result, local error, backend error, modal, and update states designed, not default browser boxes?
2. Do focus states, heading order, labels, `aria-invalid`, `aria-describedby`, live regions, focus trap, and focus restore remain intact?
3. Does motion stay limited to feedback and respect `prefers-reduced-motion`?
4. Do colors meet WCAG AA contrast for text and controls?

## Mobile adaptation

1. At 320px and 390px, is the primary task visible before secondary copy, with no horizontal page overflow?
2. Are touch targets at least 44×44px, keypad keys at least 48px tall, and inputs at least 16px type?
3. Do layouts reflow meaningfully (single column, examples grid, wrapped long values) instead of shrinking?
4. Is the API key dialog usable at 320px and short viewport heights with internal scrolling and reachable actions?
5. Are safe areas and `100dvh` handled, and does the keypad work without stealing focus or opening the keyboard unexpectedly?

## Evidence

1. Were screenshots captured at 1440, 768, 390, and 320 widths?
2. Were mobile overflow, tap-target sizes, modal fit, keyboard flow, and the full calculate flow verified in a real browser?
3. Were tests and docs updated for intentional copy and markup changes?

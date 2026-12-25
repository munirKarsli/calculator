---
name: no-ai-slop-design
description: Design, redesign, or audit web interfaces so they stop reading as generic AI-generated UI. Use for layout, typography, color, copy, motion, state design, and mobile adaptation when the result should feel specific, deliberate, and made for its subject.
---

# No AI slop design

Design the interface the way `no-ai-slop` edits prose: keep what is specific to this product, remove the tells that could belong to any AI-generated landing page, and make deliberate choices instead of stacking safe defaults.

Pair this skill with `no-ai-slop` for every line of UI copy. Visual slop and copy slop usually arrive together.

## Tells to remove

**Default AI-startup look.** Dark navy or black canvas, teal/indigo/violet gradients, radial glow blobs, blurred glass cards, gradient text, luminous borders. These are defaults, not decisions.

**Hero template.** Tiny uppercase tracked eyebrow inside a pill, a two-line slogan ("X in. Y out."), vague subhead, then features. If the product is a tool, show the tool.

**Decoration as structure.** Everything in a rounded-3xl card; pill badges for plain facts; mono uppercase micro-labels over tiny sections; emoji or sparkle icons; bento grids; fake metrics, logos, testimonials, or "trusted by" rows. Rule: if removing an element loses no meaning, it is decoration.

**Copy tells.** Binary contrasts, dramatic fragments, colon reveals, throat-clearing openers, faux-insight setups, importance puffery, fake-profound kickers, summary recaps, em dashes used as rhythm. Follow `no-ai-slop` and cut them.

**Responsive as afterthought.** A desktop composition squeezed onto a phone: tiny tap targets, 12px inputs that trigger iOS zoom, clipped tables, horizontal scroll, key controls below decorative copy, modals taller than the viewport.

**Replacement clichés.** Don't trade dark SaaS slop for glossy neo-brutalism (thick black borders, sticker shadows, marquee), retro terminal, or generic "editorial beige" applied without a reason. A new costume is still slop if it does not come from the subject.

## Process

1. **Name the subject.** Write one sentence for what the page is for and who uses it. Pick one visual metaphor that belongs to that task (worksheet, ledger, lab notebook, ticket, instrument panel, catalogue page). Discard metaphors that would fit any SaaS.
2. **Set type voice.** Use at most three families with distinct jobs: display/prose (serif), computation/data (mono), and compact UI (sans). Prefer a specific pairing over system default; self-host fonts when the build allows. Define a small scale and stick to it. No gradient or outlined display type.
3. **Pick a tight palette.** One base surface, one ink, one accent, plus semantic status colors. Use flat fills, rules, and contrast. No gradients, glows, blur, or translucent glass unless a physical metaphor genuinely requires it. Check WCAG AA contrast.
4. **Build hierarchy with scale, rules, and space.** Pick one dominant artifact and one grid. Prefer hairline rules and whitespace over nested cards and shadows. Use hard or near-hard edges unless softness is part of the metaphor. Spend the accent in one or two places.
5. **Write the copy after the structure.** Use plain section names ("Examples", "How it works"), concrete task language, and sentence case. State security or data caveats as facts. Cut marketing framing. Run `no-ai-slop` over every heading, label, empty state, error, and helper line.
6. **Design every state.** Idle, loading, success, local validation error, backend error, rate limit, empty expression, key dialog, update mode. Make errors part of the visual system (annotations, margin notes, plain rules) instead of generic glowing red boxes. Status is a word or short phrase, not a pill.
7. **Use motion for feedback only.** Short transitions (100–200 ms), press feedback, focus rings. No floating, pulsing, breathing, or glow loops. Honor `prefers-reduced-motion`.
8. **Make mobile the starting layout.** Design 320 and 390 before 1440:
   - Primary task (the input, result, and main controls) appears before secondary copy; do not stack a marketing hero between the user and the tool.
   - No horizontal overflow at 320px. Long expressions, results, URLs, and code wrap or scroll inside their own region, never the page.
   - Interactive targets are at least 44×44px; keypad keys stay at least 48px tall where thumbs land. Inputs use at least 16px type to avoid iOS zoom.
   - Reflow, don't merely shrink: examples become a 2-column grid, sections stack in task order, multi-column desktop layouts become one column, sticky elements do not cover content.
   - Account for safe areas (`env(safe-area-inset-*)`) and `100dvh`; modals fit the viewport and scroll internally when needed.
   - Check touch behavior: key taps must not steal focus or open the keyboard unexpectedly; buttons use `touch-action: manipulation`.
9. **Keep accessibility intact.** Landmarks, heading order, labels, `aria-invalid`, `aria-describedby`, live regions, focus trap/restore, visible focus. A redesign may change markup but must not trade semantics for looks.
10. **Verify in a real browser.** Capture 1440, 768, 390, and 320 widths; check 320/390 overflow, target sizes, modal fit, focus order, keypad usability, and visual comparison before/after. Update stale tests instead of keeping slop to satisfy assertions.

## Portability test

Cover the logo and product name. If the page could be a template for any SaaS, calculator, or AI startup, redesign it. If the same metaphor could apply to a different product without explanation, it is costume, not concept.

## Evaluation

Run `eval.md` before calling the work done. Report what changed, what was removed, and the browser evidence gathered.

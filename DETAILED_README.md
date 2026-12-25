# Calculator — detailed documentation

> **Short overview and run instructions:** see the root [README.md](README.md). This file is the full documentation: architecture, API reference, authentication and security, deployment records, tests and coverage, design decisions, limitations, and troubleshooting. The chronological prompt log lives in [PROMPTS.md](PROMPTS.md).

A full-stack expression calculator built as a technical assignment: a React + TypeScript + Vite + Tailwind CSS frontend and a Go + Chi REST API with a hand-written expression engine, API-key authentication, per-client-IP rate limiting, and a 5-minute in-memory result cache.

The browser sends expressions to the Go API, which validates, evaluates, and caches them. The frontend validates syntax locally for fast feedback (never evaluates math), prompts for an API key, verifies it with the API, and renders only results returned by the backend.

> **Live deployment:** [Frontend](https://calculator-frontend-175230600837.europe-west1.run.app) · [Backend API](https://calculator-backend-175230600837.europe-west1.run.app) — Google Cloud Run, project `blissful-epoch-495813-j7`, region `europe-west1` ([details](#deployed-on-google-cloud-run)).
>
> **Quick links:** [Run locally](#5-installation) · [Run with Docker Compose](#run-with-docker-compose) · [Live Cloud Run deployment](#deployed-on-google-cloud-run) · [API key authentication](#9-api-key-authentication) · [API reference](#11-api-endpoint-documentation) · [Curl examples](#12-example-curl-requests-and-responses) · [Tests](#13-how-to-run-backend-and-frontend-tests) · [Known limitations](#16-known-limitations)

## Table of contents

1. [Project overview](#1-project-overview)
- [Design and no-AI-slop skills](#design-and-no-ai-slop-skills)
2. [Technologies used](#2-technologies-used)
3. [Architecture and folder structure](#3-architecture-and-folder-structure)
4. [Prerequisites](#4-prerequisites)
5. [Installation](#5-installation)
6. [How to run the backend](#6-how-to-run-the-backend)
7. [How to run the frontend](#7-how-to-run-the-frontend)
- [Run with Docker Compose](#run-with-docker-compose)
- [Deployed on Google Cloud Run](#deployed-on-google-cloud-run)
8. [Required environment variables](#8-required-environment-variables)
9. [API key authentication](#9-api-key-authentication)
10. [Rate limiting](#10-rate-limiting)
11. [API endpoint documentation](#11-api-endpoint-documentation)
12. [Example curl requests and responses](#12-example-curl-requests-and-responses)
13. [How to run backend and frontend tests](#13-how-to-run-backend-and-frontend-tests)
14. [Test coverage information](#14-test-coverage-information)
15. [Design decisions and assumptions](#15-design-decisions-and-assumptions)
16. [Known limitations](#16-known-limitations)
- [Security notes](#security-notes)
- [Troubleshooting](#troubleshooting)

---

## 1. Project overview

**Calculator** is a small production-style web application for evaluating mathematical expressions:

- **Expression engine (Go, standard library only).** Hand-written tokenizer, recursive-descent parser, AST evaluator, and typed errors with `float64` semantics and an exact-integer precision guard. Successful results are normalized at the API layer (`calculator.NormalizeResult`): non-integers are rounded to 15 significant digits, while exact integers keep their digits. Integers around `2^53` are handled explicitly: `9007199254740992` and `9007199254740992+2` return exactly, while `9007199254740992+1` (not representable in float64) returns `400 inexact_result` instead of a silently rounded integer. Supports nested parentheses, operator precedence and associativity, unary minus, decimals, postfix percentage, exponentiation, and `sqrt`. Explicitly rejects invalid syntax, division by zero, domain errors, overflow/non-finite results, and non-representable integer literals/results below `1e21`.
- **HTTP API (Go + Chi).** `POST /api/v1/calculate` evaluates expressions; `GET /api/v1/ping` verifies an API key; `GET /health` is the canonical public liveness probe (`/healthz` remains a local legacy alias; Cloud Run's edge intercepts exact `/healthz`). All `/api/v1/*` routes require `X-API-Key` and are rate limited per direct client IP. Success responses carry `expression`, `result`, and `cached`; all errors share one JSON envelope.
- **In-memory result cache.** Successful results are cached for 5 minutes keyed by the exact expression, with `sync.RWMutex` concurrency safety and lazy/opportunistic expired-entry cleanup (no Redis, database, or external cache library).
- **React frontend.** A calculator-only, flat-tactile UI that follows [`frontend/design.md`](frontend/design.md): green canvas (mint `#9BE7A4` light, deep forest `#14321E` dark), one elevated rounded panel (304px on phones, 344px on tablets/short laptops, 400px on desktops), self-hosted Inter with tabular numerals, light/dark themes, and a 4-column keypad of 57/66/76px circular dual-bordered keys. Free typing plus keypad (digits, operators, parentheses, `sqrt(`, `%`, `^`), loading/error/result states, and a syntax-only validator that mirrors the Go parser's grammar — **checked live on every edit, silently**: empty, whitespace-only, incomplete, or otherwise invalid input only disables the `=` key; no warning box, error text, `aria-invalid`, or caret jump is shown, and Enter is a no-op. Valid input enables `=` and submits to the API; backend/calculation errors (division by zero, domain, overflow, rate limit, network, auth) still render as inline annotations.
- **API key dialog and session.** On first use the app prompts for the API key, verifies it with `GET /api/v1/ping`, stores it in `sessionStorage` only after a successful `200 {"message":"pong"}`, and sends it as `X-API-Key` on both protected requests. A header key icon carries a small configured/required dot and accessible status text; **Update API key**, **Restore current key**, update-dialog cancellation (Cancel, close icon, Escape, or backdrop, without changing the stored key), and calculation-`401` recovery are supported. The light/dark preference is the only value stored in `localStorage`; the API key never goes there.
- **Docker Compose stack.** Multi-stage, multi-platform Dockerfiles build a static Go binary (non-root Alpine runtime) and a static frontend bundle served by nginx (PORT-aware). `docker compose up --build` runs both services with health checks and runtime-injected configuration.
- **Google Cloud Run deployment (live).** Separate frontend and backend services run in `europe-west1` in project `blissful-epoch-495813-j7`: [frontend](https://calculator-frontend-175230600837.europe-west1.run.app) and [backend API](https://calculator-backend-175230600837.europe-west1.run.app). `CALCULATOR_API_KEY` lives in Secret Manager and is injected into the backend at runtime; the frontend is built with the backend URL and never contains the key. Both services scale to zero (`min-instances=0`, `max-instances=3`), with exact-origin CORS. See [Deployed on Google Cloud Run](#deployed-on-google-cloud-run).

### Project status

All milestones are implemented and reviewed:

- Foundation, expression engine, API-key auth, rate limiting, frontend calculator, API key dialog/session flow, client-side syntax validation, in-memory result cache, whole-project test/reliability hardening, Docker/Compose packaging, and a live Google Cloud Run deployment.
- Latest independent review before deployment: **signed off clean** (on the then-523-test frontend, 194-test backend, and initial `frontend:v1` deployment). Subsequent post-deployment changes: live-validation frontend update, decimal-result normalization, exact-integer precision guards, a decimal/root/exponent tolerance contract (backend **209 test functions + 2 fuzz targets**, **98.6%** Go coverage), a no-AI-slop design/mobile redesign, API-key update-dialog cancellation, a calculator-only flat-tactile redesign, and silent local validation (frontend **525 tests**). `-race`, `-shuffle`, fuzz, fresh-clone, real-browser, Docker Compose, and live Cloud Run verification all passed.
- No backend production bugs were found in the final review; the one runtime fix was rejecting unrepresentable/huge `Retry-After` hints on the frontend. Deployment-specific fixes were: multi-platform (`linux/amd64`) image builds for Cloud Run, PORT-aware nginx, and the canonical `/health` endpoint because Cloud Run's edge intercepts exact `/healthz`.
- Post-deployment UX update: **live syntax validation on every edit** (typing, keypad, Backspace, Clear) — empty/whitespace/invalid expressions silently disable Calculate/`=` until fixed; no warning box or error text is shown and Enter is a no-op. Backend/calculation errors still appear as inline annotations. See [Frontend structure](#frontend-structure), [How to run the frontend](#7-how-to-run-the-frontend), and [Design decisions and assumptions](#15-design-decisions-and-assumptions).
- Post-deployment precision fix: integer literals and `+`, `-`, `*`, `/`, `%` results below `1e21` are exactness-checked; non-representable integer results/literals (for example `9007199254740992+1` or `9007199254740993`) return a defined `inexact_result` error instead of a wrong integer. Exact 16-digit integers are preserved by result normalization. Deployed at that time as `backend:v4` / revision `calculator-backend-00007-xbf` and `frontend:v4` / revision `calculator-frontend-00004-4b7`; the frontend now runs `frontend:v9` / revision `calculator-frontend-00009-vr6` (backend unchanged). The exact-vs-tolerance tests for decimal addition, division, roots, and exponents are documented under [Precision and tolerance contract](#expression-language). See [Expression language](#expression-language) and [Error format](#error-format).
- Post-deployment API-key dialog fix: the **Update API key** dialog can be cancelled via **Cancel**, the close icon, Escape, or a backdrop click without changing the stored key, expression, or sending a verification request; cancelling aborts an in-flight verification and returns focus to the trigger. Initial setup remains non-dismissible. Deployed as `frontend:v5` / revision `calculator-frontend-00005-9jd` at that time (backend unchanged: `backend:v4` / `calculator-backend-00007-xbf`); **16/16** live browser checks. The behavior remains in `frontend:v9`. See [API key authentication](#9-api-key-authentication) and [Deployment verification record](#deployment-verification-record).
- Post-deployment dark background: dark mode now changes the page canvas as well as the panel — light mode keeps the mint `#9BE7A4`, dark mode uses a deep forest green `#14321E` with its own soft green ambient light, so the `#414141` panel reads clearly. `<meta name="theme-color">` follows the active theme (`#9BE7A4` / `#14321E`) in the pre-paint bootstrap and `useTheme`. Deployed as `frontend:v9` / revision `calculator-frontend-00009-vr6` (backend unchanged: `backend:v4` / `calculator-backend-00007-xbf`); **11/11** live browser checks. See [Design and no-AI-slop skills](#design-and-no-ai-slop-skills) and [Deployment verification record](#deployment-verification-record).
- Post-deployment responsive sizing: the calculator now scales in three tiers while mobile stays unchanged — **304px panel / 57px keys** on phones, **344px / 66px keys** on tablets and short laptops (≥640px wide, ≥760px tall), and **400px / 76px keys** on desktops (≥1024px wide, ≥900px tall), with type, icon controls, result auto-scale, expression bounds, and dialog width scaling together. Deployed as `frontend:v8` / revision `calculator-frontend-00008-nm8` at that time (now `frontend:v9`); **25/25** live browser checks across ten viewports (1440×1000, 1440×900, 1366×768, 1024×900, 1024×768, 768×900, 768×768, 640×720, 390×844, 320×568). See [Design and no-AI-slop skills](#design-and-no-ai-slop-skills) and [Deployment verification record](#deployment-verification-record).
- Post-deployment silent validation: typing an incomplete or invalid expression now **only disables `=`** — the “Invalid expression” warning box, inline error copy, `aria-invalid`, and Enter selection are removed. Empty/whitespace input is blocked the same way; Enter on any blocked expression is a no-op. Backend/calculation errors (e.g. division by zero, rate limit, network, auth) still render as annotations, while a backend `invalid_expression` response is suppressed as a silent block. The error-mapping copy for local syntax issues was removed (`errors.ts` now maps API/transport/dialog failures only). Frontend tests are **525** (App 112, errors 42); deployed as `frontend:v7` / revision `calculator-frontend-00007-9xq` at that time (now `frontend:v9`); **20/20** browser checks. See [How to run the frontend](#7-how-to-run-the-frontend) and [Deployment verification record](#deployment-verification-record).
- Post-deployment calculator-only redesign: the UI now applies [`frontend/design.md`](frontend/design.md) — green canvas, elevated rounded panel, Inter, light/dark themes, circular flat-tactile keys, and a 22px/46px expression/result display — and removes the hero, examples, help, footer, result echo, status copy, HTTP/code chips, and error cards. Deployed as `frontend:v6` / revision `calculator-frontend-00006-jml` (backend unchanged: `backend:v4` / `calculator-backend-00007-xbf`); full local suite plus **37/37** live browser checks at 1440/768/390/320 in both themes (frontend **536 tests** at that time). See [Design and no-AI-slop skills](#design-and-no-ai-slop-skills) and [Deployment verification record](#deployment-verification-record).
- This README's Docker and Cloud Run sections document exactly what was built and verified; see [Run with Docker Compose](#run-with-docker-compose) and [Deployed on Google Cloud Run](#deployed-on-google-cloud-run) for the verification records.

> **Security model in one sentence:** the frontend API key is **exposed to browser users** by design (it is a shared demo credential in `sessionStorage`, and the live Cloud Run backend is publicly reachable behind it); a production deployment should use a **server-side proxy / backend-for-frontend or another secure credential-management approach** instead of shipping a shared key to the browser. See [API key authentication](#9-api-key-authentication), [Known limitations](#16-known-limitations), and [Security notes](#security-notes).

## Design and no-AI-slop skills

The UI applies [`frontend/design.md`](frontend/design.md), a **flat-tactile calculator** system. One green canvas with a quiet ambient light holds one elevated, 40px-rounded panel: mint `#9BE7A4` in light mode, deep forest `#14321E` in dark mode (with its own soft green ambient light). It scales in three tiers: **304px / 57px keys** on phones (the design's base), **344px / 66px keys** at ≥640×760, and **400px / 76px keys** at ≥1024×900. The panel is at least 660/730/850px tall, `#F5F5F5` in light mode and `#414141` in dark mode. Inter is self-hosted and carries every role with `tabular-nums`; headings are 18/20/22px 600 centered, the expression is 22/24/26px 400 right-aligned, and the result is 46/52/60px 500 right-aligned with proportional auto-scaling (base 36/28/22px; large 48/38/30px). A 1px divider separates the display from a 4-column keypad (12/12/14px gap) of flat circular keys with the design's dual border (1.5px white inner border, 1px grey outer outline), accent-green operators, a red destructive Clear, and a wide green `=`. A light/dark toggle sits left of the title; the API key icon sits right with a small status dot.

The whole app is the calculator: expression/result, keypad, theme toggle, key dialog, and a skip link. The earlier marketing hero, examples, syntax-help panel, footer/session-key prose, GitHub link, visible "API key configured" copy, "From Go API" badge, echoed expression, HTTP/code chips, error cards, logo, and IBM Plex/paper-ink styling are gone. Local syntax/empty validation is silent: it only disables `=`, with no warning box, error copy, `aria-invalid`, or caret jump. Backend/calculation errors (division by zero, domain, overflow, rate limit, network, auth) remain plain inline annotations (left rule, title, message, optional hint); loading is a quiet "Calculating…" line; idle shows `0`.

![Desktop light, idle at 1440px](docs/screenshots/desktop-light-1440.png)

| Desktop light, result (1440px) | Desktop dark, result (1440px) |
| --- | --- |
| ![Desktop light result](docs/screenshots/desktop-light-result-1440.png) | ![Desktop dark result](docs/screenshots/desktop-dark-result-1440.png) |

| Mobile light, idle (390px) | Mobile dark, result (390px) | Mobile error (390px) |
| --- | --- | --- |
| ![Mobile light](docs/screenshots/mobile-light-390.png) | ![Mobile dark](docs/screenshots/mobile-dark-390.png) | ![Mobile error](docs/screenshots/mobile-error-light-390.png) |

| Update dialog, light (1440px) | Update dialog, dark (320px) | Initial dialog, light (320px) |
| --- | --- | --- |
| ![Update dialog light](docs/screenshots/desktop-update-light-1440.png) | ![Update dialog dark](docs/screenshots/mobile-update-dark-320.png) | ![Initial dialog light](docs/screenshots/mobile-initial-light-320.png) |

| Invalid input: only `=` blocked (1440px) | Invalid input: only `=` blocked (390px) |
| --- | --- |
| ![Invalid input blocked at 1440](docs/screenshots/desktop-invalid-blocked-1440.png) | ![Invalid input blocked at 390](docs/screenshots/mobile-invalid-blocked-390.png) |

**Tokens and behavior.** Canvas `#9BE7A4` light / `#14321E` dark; primary `#20B33F` (hover `#1EA339`); destructive `#CE5054` (hover `#C14549`); light surface `#F5F5F5`, text `#111111`, divider `#E2E2E2`, controls `#F3F2F1` / hover `#E9E8E7` / active `#DFDEDD`, inner border `#FFFFFF`, outer outline `#D1D0CF`; dark surface `#414141`, text `#FFFFFF`, secondary `#C4C4C4`, divider `rgba(255,255,255,0.1)`, controls `#606060` / `#6A6A6A` / `#545454`, outer outline `#555555`. Outer-container shadow only; controls are flat with no shadow and no press scale. The three size tiers override only size tokens (panel width/height/padding, key size, type, gap, icon size, dialog width); colors, radii, borders, shadows, and transitions are identical. Transitions are 160ms `cubic-bezier(0.4, 0, 0.2, 1)` and switch background/text color only; `prefers-reduced-motion` disables them.

**Accessibility variants.** Three small derived values keep text pairs at WCAG AA where a literal token pair does not: operator/accent text uses `#157A2C` on light controls and `#8FF2A6` on dark controls; small secondary text uses `#6B6B6B` light / `#D0D0D0` dark instead of `#888` (3.25:1 on `#F5F5F5`); error/warning/info text uses `#B3262A`/`#8A5410`/`#2D5C7A` light and `#FF8A8E`/`#F5C26B`/`#A8D8F0` dark. Primary buttons use dark ink `#111111` on `#20B33F` (6.82:1) rather than white (2.77:1); Clear's white on `#CE5054` is 4.29:1 at 24px. Browser probes sampled title, expression, result, digit/operator/Clear/equals keys, dialog title/description/label/input/hint/note/submit/restore/cancel in both themes: all passed (4.5:1 normal, 3:1 large). The design's low-contrast decorative control borders are retained as specified; labels carry the control identity.

**Theme.** Light is the default unless the OS prefers dark; the header toggle switches themes, updates `<html data-theme>`, the canvas (`#9BE7A4` ↔ `#14321E`), its ambient light, and `<meta name="theme-color">`, and persists only `calculator.theme` in `localStorage`. The API key remains `sessionStorage`-only. Missing or blocked storage degrades to the in-memory/system default.

**Mobile and layout.** The primary task is the page: no hero, help, or secondary copy sits before it. Phones keep the 304px / 57px-key panel (8px outer padding at 320px) and are unchanged by the desktop increase. The panel is 400px / 76px keys at 1440×1000 and 1440×900, 344px / 66px keys at 1366×768, 1024×768, 768×900, and 768×768, and 304px at 640×720 and below. The height guards keep the medium panel within 768px-tall viewports and the large panel within 900px-tall viewports; all ten audited viewports have zero horizontal overflow. Every interactive target is at least 44×44px (expression field 44–56px, keypad keys 57/66/76px, header controls 44–48px, modal controls 44–48px); input text is 22–26px (key field 16px). At 390×844 the panel fits fully; at 320×568 the page scrolls to reach the last keypad row; the initial and update dialogs fit 320×568 with internal scrolling and reachable actions. Touch key taps keep browser default focus handling; mouse/pen key clicks keep focus in the expression field.

**Project skills** live in `.agents/skills/`, discovered automatically by DeepSeek Harness and readable by other `.agents`-aware agents:

- **`no-ai-slop`** — vendored from [petergyang/no-ai-slop](https://github.com/petergyang/no-ai-slop) at commit `000650b` (v1.0.6), MIT licensed (`ATTRIBUTION.md`, `LICENSE`). Writing skill: edits drafts or detects AI-slop patterns while preserving voice.
- **`no-ai-slop-design`** — project-authored visual/interaction skill (`SKILL.md` + `eval.md`): AI-slop design tells, subject-first process, states, accessibility, and mobile verification.

Both skills and the design eval were used for this pass. The eval passes: one calculator-specific visual idea (not a generic template), no gradients/glass/pill slop beyond the design's subtle ambient light, accent used for operators/primary actions and the status dot, one type family per design.md, flat grid/rules, plain copy, all states designed (including silent blocked Calculate on invalid input), AA text contrast, 44px+ targets, and real-browser evidence at four widths in both themes. Visual/mobile evidence remains temporary headless-browser probes and screenshots, not committed visual-regression tests.

---

## 2. Technologies used

| Layer | Technology | Notes |
| --- | --- | --- |
| Frontend | React 19, TypeScript 7, Vite 8, Tailwind CSS 4, self-hosted Inter | Strict TypeScript (`noUncheckedIndexedAccess`, `exactOptionalPropertyTypes`, `noImplicitReturns`, `noUnused*`, `verbatimModuleSyntax`, `erasableSyntaxOnly`, `noFallthroughCasesInSwitch`); no `any` or non-null assertions in source. |
| Styling | Tailwind CSS 4 (`@tailwindcss/vite`) + `@fontsource` Inter + tokens from `frontend/design.md` | Flat-tactile token system, light/dark themes, self-hosted font (no external requests), mobile-first layout, reduced-motion-safe transitions, visible focus states; no icon library. |
| Backend | Go 1.24+ (verified with Go 1.27.5), Chi v5 | Standard library otherwise; single direct dependency (`github.com/go-chi/chi/v5`). |
| Expression engine | Hand-written tokenizer, recursive-descent parser, AST evaluator | Go standard library only; no `eval`, no parser library, no third-party math engine. |
| Browser validation | Hand-written tokenizer + iterative pushdown parser | Syntax only; mirrors Go grammar/messages/rune positions; no evaluation. |
| Result cache | `internal/resultcache` | In-memory, fixed 5-minute TTL, exact-expression keys, `sync.RWMutex`, lazy + opportunistic sweeps; injectable clock for tests. |
| Auth & rate limiting | `internal/auth`, `internal/ratelimit` | Constant-time SHA-256 key comparison; per-IP in-memory token bucket with idle cleanup. |
| Storage | None | No database, no Redis, no external cache; state is process memory (lost on restart, not shared across instances). |
| Frontend tests | Vitest 5, React Testing Library, jest-dom, jsdom | `fetch` mocked; no real network; deterministic random-free tests; shuffled-run verified. |
| Backend tests | Go standard `testing` package (`httptest`, `testing.F` fuzz) | No external test libraries; fake clocks and ephemeral loopback listeners. |
| Containers | Docker, Docker Compose v2, nginx 1.27 Alpine | Multi-stage, multi-platform builds (`$BUILDPLATFORM` build stages, target-platform runtimes); `golang:1.24-alpine`, `node:24-alpine`, `nginx:1.27-alpine`, `alpine:3.21`; backend runs as non-root uid 10001; nginx listens on `$PORT`. |
| Deployment (live) | Google Cloud Run (`europe-west1`), Artifact Registry, Secret Manager, IAM | Two Cloud Run services (`calculator-frontend`, `calculator-backend`), Docker images in Artifact Registry repo `calculator`, API key in Secret Manager (`calculator-api-key`, user-managed replication `europe-west1`), dedicated runtime service accounts, scale-to-zero with max 3 instances, exact-origin CORS. |
| Tooling | Make, npm, OpenSSL, gcloud, Docker | `make install`, `make dev-backend`, `make dev-frontend`, `make test`, `make test-backend-race`, `make test-backend-shuffle`, `make typecheck`, `make build`; `openssl rand -hex 24` for key generation; `gcloud`/Docker for deployment and Docker Compose. |

**Dependencies are intentionally minimal:** frontend runtime dependencies are `react`, `react-dom`, and one `@fontsource/inter` package that supplies static CSS and woff2 files (no runtime JS, no icon/UI kit); Go depends only on `chi`. Dev tooling is limited to Vite/Vitest, `@vitest/coverage-v8` (V8 coverage provider, dev-only), React Testing Library (and its required `@testing-library/dom` peer), jest-dom, jsdom, Tailwind, TypeScript, and React types. `@types/node` was removed after confirming the frontend config/source needs no Node globals (Vite/Vitest list it only as an optional peer). No ESLint stack or test-only production seams were added; the coverage provider is not part of the production bundle.

---

## 3. Architecture and folder structure

### Folder structure

```text
calculator/
├── backend/
│   ├── cmd/server/                 # composition root: main, config load, server lifecycle, graceful shutdown
│   ├── internal/
│   │   ├── auth/                   # X-API-Key authentication middleware (constant-time digest compare)
│   │   ├── calculator/             # pure expression engine: tokenizer, parser, AST, evaluator, typed errors
│   │   ├── config/                 # environment parsing/validation (testable without process env)
│   │   ├── httpapi/                # Chi router, middleware, handlers, request ordering, cache wiring
│   │   ├── httpjson/               # shared JSON writer + error envelope
│   │   ├── ratelimit/              # token-bucket limiter, ClientIP extraction, HTTP middleware
│   │   └── resultcache/            # concurrency-safe 5-minute TTL cache for successful results
│   ├── Dockerfile                  # multi-stage, multi-platform static Go build → non-root Alpine runtime
│   ├── .dockerignore               # excludes .env, bin/, test artifacts, .git
│   ├── .env.example                # backend env template (CALCULATOR_API_KEY left empty)
│   ├── go.mod
│   └── go.sum
├── frontend/
│   ├── public/                     # favicon.svg (green calculator tile)
│   ├── src/
│   │   ├── components/             # Calculator, ApiKeyModal, ErrorPanel, ExpressionInput, Keypad/KeyButton, ResultDisplay, Icons
│   │   ├── hooks/                  # useApiKey (session key + dialog), useCalculation (validation + request lifecycle), useTheme (light/dark)
│   │   ├── lib/                    # expressionValidator, apiKeyStorage, errors
│   │   ├── services/               # calculatorApi: calculate + ping transport, X-API-Key, Retry-After, typed ApiError
│   │   ├── test/                   # Vitest setup (RTL cleanup, mock/env/storage isolation)
│   │   ├── App.tsx                 # calculator panel: title, theme toggle, key control, modal mounting
│   │   ├── main.tsx                # React root + StrictMode + self-hosted Inter imports
│   │   └── index.css               # Tailwind entry + design.md tokens, light/dark themes, panel/keypad/modal styles
│   ├── Dockerfile                  # multi-stage, multi-platform Vite build → PORT-aware nginx runtime
│   ├── nginx.conf                  # PORT-aware template: SPA fallback, /health, security headers, asset caching
│   ├── .dockerignore               # excludes .env, node_modules/, dist/, VCS
│   ├── .env.example                # VITE_API_BASE_URL only (no API key)
│   ├── design.md                   # flat-tactile design system applied to this app
│   ├── package.json / package-lock.json
│   └── vite.config.ts / tsconfig*.json
├── .agents/skills/                 # project skills: vendored no-ai-slop (MIT) + no-ai-slop-design (+ eval)
├── docs/screenshots/               # live design evidence: light/dark at 1440/768/390/320, dialogs, error
├── docs/coverage/                  # committed coverage reports: backend Go HTML/text, frontend V8 HTML/text/JSON/LCOV, summary
├── docker-compose.yml              # backend + frontend services, health checks, runtime env wiring
├── .env.example                    # root Compose env template (empty CALCULATOR_API_KEY)
├── Makefile                        # install, dev, test, race, shuffle, coverage, typecheck, build
├── .gitignore                      # ignores .env*, node_modules, dist, binaries, generated coverage dirs (committed reports are unignored)
├── .editorconfig
├── .nvmrc                          # Node 24
├── README.md                       # concise summary + how-to-run (start here)
├── DETAILED_README.md              # this file: full architecture, API, auth, deployment, tests, decisions, limitations
└── PROMPTS.md                      # chronological export of the prompts entered for this project
```

### Architecture overview

```text
Browser
  ├─ HTML/JS/CSS ──► frontend container (nginx: static Vite bundle, port 80 → published 3000)
  │                         │
  │                         └─ X-API-Key + JSON over CORS (VITE_API_BASE_URL baked at build time)
  ▼
backend container (Go API, port 8080 → published 8080)
  Chi router
    └─ global middleware: RequestID → request logging → CORS → panic recovery
         ├─ GET /health ──────────────────────────────► health handler (public, no rate limit; /healthz legacy alias)
         └─ /api/v1 group
              └─ API-key auth → per-client-IP token bucket (in-memory, idle cleanup)
                   ├─ GET  /ping      ─────────────────► ping handler (verifies user-entered keys)
                   └─ POST /calculate ─────────────────► request validation → compile/syntax check
                                                         → cache lookup (hit: return cached:true)
                                                         → evaluate → cache store (success only)
                                                         → respond cached:false
```

The nginx frontend container only serves static files (plus `/health`); it does **not** proxy API calls or hold credentials. The browser calls the Go API directly at the URL baked into the bundle via `VITE_API_BASE_URL`, so that URL must be browser-reachable and its origin listed in `CORS_ALLOWED_ORIGINS`.

**Live Cloud Run topology** (project `blissful-epoch-495813-j7`, region `europe-west1`):

```text
Browser (HTTPS)
  ├─ Cloud Run frontend: calculator-frontend (nginx static SPA, PORT=8080, min 0 / max 3)
  │      service account: calculator-frontend-sa (repo reader only; no secrets, no env)
  │      built with VITE_API_BASE_URL = https://calculator-backend-175230600837.europe-west1.run.app
  └─ Cloud Run backend: calculator-backend (Go API, PORT=8080, min 0 / max 3)
         service account: calculator-backend-sa
           ├─ Artifact Registry reader on repo "calculator"
           └─ Secret Manager secretAccessor on secret "calculator-api-key"
         env: CALCULATOR_API_KEY (secretKeyRef), CORS_ALLOWED_ORIGINS (exact frontend URLs),
              RATE_LIMIT_REQUESTS=60, RATE_LIMIT_INTERVAL=1m
         public HTTPS ingress; app-level X-API-Key auth on /api/v1/*; /health public

Artifact Registry: europe-west1-docker.pkg.dev/blissful-epoch-495813-j7/calculator
  backend:v4 (amd64)   frontend:v9 (amd64)
```

### Backend layers

Layers are deliberately separate so each concern can be tested and replaced independently:

- **`internal/calculator`** — the pure expression engine; imports only the Go standard library; knows nothing about HTTP, JSON envelopes, auth, caching, or rate limiting.
  - `token.go`: runes → tokens (numbers, operators, parentheses, `%`, `sqrt` identifier) with 1-based rune positions and lexical errors (invalid character, malformed number, literal overflow).
  - `ast.go`: plain AST nodes (number, unary, binary, postfix percent, `sqrt` call).
  - `parser.go`: recursive-descent parser enforcing precedence/associativity/syntax; performs no arithmetic.
  - `eval.go`: AST evaluator over `float64`; checks division by zero, sqrt domain, non-real powers, NaN, and overflow.
  - `errors.go`: typed `*calculator.Error` with stable `Code`, message, optional 1-based position.
  - `calculator.go`: `Compile(expression) (*Compiled, error)` tokenizes/parses only (syntax validation); `(*Compiled).Evaluate()` evaluates (with integer precision guards) and normalizes `-0`; `Evaluate(expression)` remains a compile-then-evaluate wrapper.
  - `precision.go`: exact-integer precision guard. Integer literals below `1e21` are compared as exact `big.Int` values; `+`, `-`, `*`, `/`, and postfix `%` with integer operands below `1e21` use TwoSum/FMA exact-error checks and return `CodeInexactResult` when an integer result is not representable. `exactIntegerLimit = 1e21` is the exclusive boundary for exact-integer display/guards.
  - `normalize.go`: `NormalizeResult` keeps exact integers below `1e21` unchanged (so 16-digit integers such as `9007199254740992`, `9007199254740994`, and `1234567890123456` are not rounded) and rounds non-integer results and integers at/above `1e21` to 15 significant digits (`strconv.FormatFloat`/`ParseFloat`) to strip binary `float64` noise; the HTTP API applies it before caching/responding while `Evaluate` keeps returning the raw `float64`.
- **`internal/httpapi`** — Chi router/middleware and handlers (`health`, `ping`, `calculate`). `calculate.go` handles content-type checks, the 16 KiB body limit, JSON decoding/validation, `Compile`, cache lookup, evaluation, success-only caching, and error mapping. It is the only place calculation results become HTTP responses.
- **`internal/resultcache`** — standalone TTL cache (`DefaultTTL = 5m`; `New(ttl, WithClock(...))`; `Get`/`Set`; `sync.RWMutex`; lazy deletion on expired reads and opportunistic full sweeps on writes and misses/expired lookups at most once per `min(TTL, 1m)`). No HTTP/JSON/engine imports; no background goroutine, no `Close`, no hard cap.
- **`internal/auth`** — API-key middleware: constant-time SHA-256 digest comparison, identical `401` for missing/invalid, fail-closed when unconfigured, no key logging, no key in request context.
- **`internal/ratelimit`** — generic per-key token-bucket limiter (`sync.Mutex`), lazy refill, idle-bucket cleanup, HTTP middleware (`X-RateLimit-*`, `429` + `Retry-After`), and `ClientIP` (direct `RemoteAddr` host; never trusts `X-Forwarded-For`).
- **`internal/httpjson`** — shared JSON writer and error-envelope helper so every error has the same shape.
- **`internal/config`** — environment parsing/validation (`PORT`, `CALCULATOR_API_KEY`, `RATE_LIMIT_REQUESTS`, `RATE_LIMIT_INTERVAL`, `CORS_ALLOWED_ORIGINS`); rejects invalid values and reports all configuration errors together without leaking the key.
- **`cmd/server`** — composition root and lifecycle: loads config, registers OS signals, binds the listener (failing fast on config/port errors), builds the router with limiter + fresh 5-minute cache + read/write/idle timeouts, serves until `SIGINT`/`SIGTERM`, drains in-flight requests within 10s, and forces close on timeout.

Panics are recovered into the standard JSON `500` envelope; stack traces are logged server-side. Structured `log/slog` request logs include method, path, status, bytes, duration, request ID, and remote address — never headers, query strings, bodies, API keys, or expressions.

### Calculation pipeline

1. **Receive/authenticate/rate limit** (middleware): authenticate `X-API-Key`, then consume one token from the client IP's bucket. Invalid/missing keys return `401` and consume no quota; an exhausted bucket returns `429` before the body is read.
2. **Validate the request** — require JSON content type (or omitted), read the body under the 16 KiB cap, decode a single JSON object with a string `expression` field; reject malformed/unknown/trailing input with `400 invalid_request`. A declared unsupported media type returns `415`.
3. **Compile (syntax validation)** — tokenize and parse into an AST without evaluating. Lexical/syntax errors and literal overflow return `400`; they are **never cached**, so a syntactically invalid expression can never return a cached value.
4. **Cache lookup** — look up the exact expression in the 5-minute in-memory cache. A valid hit returns the stored result with `"cached": true` without evaluating; an expired entry is a miss.
5. **Evaluate** — walk the AST with `float64`. Division by zero → `division_by_zero`; negative sqrt/non-real power → `domain_error`; `±Inf` → `numeric_overflow`; `NaN` is never returned. Integer `+`, `-`, `*`, `/`, and `%` results below `1e21` that are not exactly representable → `inexact_result` (for example `2^53+1`), and integer literals with the same problem are rejected at compile/tokenize time. Evaluation errors (`400`) and unexpected errors (`500`) are never cached.
6. **Store only on success** — normalize the result (`calculator.NormalizeResult`: exact integers below `1e21` preserved; non-integers and values at/above `1e21` rounded to 15 significant digits), then write it with a fresh 5-minute TTL (overwriting an expired entry). Hits do not refresh TTLs.
7. **Respond** — `{"expression": ..., "result": ..., "cached": true|false}` (same three keys for hits and misses), or the standard error envelope. No HTTP/JSON types exist inside the engine or cache package.

### Frontend structure

- **`src/services/calculatorApi.ts`** — the only network layer: `calculateExpression(expression, { apiKey, signal })` and `verifyApiKey(apiKey, { signal })`, both sending `X-API-Key` explicitly. Base URL read lazily from `VITE_API_BASE_URL` (trimmed; default `http://localhost:8080`). Verification succeeds only on HTTP 200 with `{"message":"pong"}`. Errors become typed `ApiError`s (`retryAfterSeconds` parsed from `Retry-After`, including safe-integer bounds); aborts propagate as `AbortError`; no arithmetic and no key in error messages.
- **`src/lib/expressionValidator.ts`** — syntax-only Go-parity tokenizer + iterative pushdown parser (no recursion/AST/evaluation), stack-safe for deep inputs, Go-compatible whitespace/identifiers/numbers/1-based rune positions, and literal overflow detection. It returns a boolean/issue used to block `=`; its Go-style messages and UTF-16 selection helper remain unit-tested, but the UI never displays or selects them for local validation.
- **`src/lib/apiKeyStorage.ts`** — `sessionStorage`-only key storage (`calculator.api-key`, trimmed; never `localStorage`/cookies; storage failures degrade to in-memory); only written after server verification. Theme preference is separate (`calculator.theme` in `localStorage`, see `useTheme`).
- **`src/lib/errors.ts`** — maps API/transport failures and API-key dialog failures to display-ready `{ tone, title, message, hint?, code?, status?, inputInvalid }`; prototype-safe constraint lookup; `inputInvalid` only for expression-caused backend failures (`division_by_zero`, `domain_error`, `numeric_overflow`, `inexact_result`, `payload_too_large`). Local validation mappings and `invalid_expression` copy were removed: the UI never shows an “Invalid expression” box or local syntax messages.
- **`src/hooks/useApiKey.ts`** — session key + dialog state: reads `sessionStorage` on load (no stored key → dialog opens with no network; stored key → no dialog/mount ping), opens update mode prefilled, clears the stored key and reopens with an "API key rejected" error on calculation `401`, and stores only after successful verification.
- **`src/hooks/useTheme.ts`** — light/dark theme: reads `calculator.theme` then `prefers-color-scheme` (default light), applies `<html data-theme>`, persists the toggle in `localStorage`, and still toggles in memory if storage throws.
- **`src/hooks/useCalculation.ts`** — idle → loading → success | error; exposes `validateExpression` (called after every edit), `isLocallyInvalid` (true for empty/whitespace/invalid input; disables Calculate; no error state is entered), `calculate`, and `reset`; aborts/stales in-flight requests on edits/submits/unmount, routes `401` to the key dialog (no inline duplicate, no auto-retry), and clears stale state on key changes. Local validation is silent: it never sets/display an error, never sets `aria-invalid`, never moves the caret, and never sends a request; empty/invalid Enter/Calculate calls do nothing. Backend semantic/transport errors still populate the visible error state and keep retry enabled. A backend `invalid_expression` response is suppressed as a silent block (local validation mirrors the grammar, so it should be unreachable).
- **`src/components/`** — accessible `ApiKeyModal` (initial setup non-dismissible; update mode cancellable via **Cancel**, close icon, Escape, or backdrop without changing the stored key; password + reveal, focus trap, inert background, scroll lock, focus restore, `aria-busy` verifying state, **Submit & verify**, update-mode prefill + **Restore current key**; design-token panel that fits 320×568 with internal scroll), `ErrorPanel` (inline left-rule annotation: title, message, optional hint; no cards/chips), `Calculator` (display region, 1px divider and 4-column keypad; silent live validation, key-change revalidation; no local validation alerts/selection), `ExpressionInput` (44–56px right-aligned 22–26px editable display, auto-grow bounds from CSS variables, Enter/`=` submit, IME-safe; no `aria-invalid` for local invalid input), `Keypad`/`KeyButton` (23 circular keys, 57px on phones / 66px medium / 76px large: digits, `.`, `+ − × ÷`, `^`, `%`, `sqrt(`, parentheses, Backspace, red Clear, wide green `=`; Calculate disabled with the neutral title `Enter a complete expression`), `ResultDisplay` (idle `0`, quiet loading line, 46/52/60px result with proportional 36/28/22 → 48/38/30px auto-scale, inline annotation for backend errors only), `Icons` (theme, key, close, eye, backspace, alert, loader).
- **`src/App.tsx`** — one `main` calculator panel: centered **Calculator** title, theme toggle, key icon with a configured/required dot (its state is exposed as an accessible description), `Calculator`, and modal mounting keyed by request id. No hero, examples, help, footer, or source link; the page behind the dialog is inert.
- **`src/index.css` / `src/main.tsx`** — self-hosted Inter imports, light/dark design tokens, responsive size tiers (304/344/400px panels; 57/66/76px keys; 18/20/22px titles; 22/24/26px expressions; 46/52/60px results), panel/keypad/modal/error styles, focus rings, selection, reduced-motion handling; the only background effect is the design's subtle ambient radial light on the green canvas. No blur or glass.
- **`frontend/design.md`** — the applied design system: tokens, type scale, layout, elevation, borders, motion, control variants, and do/don't rules.

**No client-side math; silent syntax validation on every edit.** The browser tokenizes/validates the grammar **immediately after every typing/keypad/backspace/Clear change**, but the result is only a block flag: empty, whitespace-only, incomplete, syntactically invalid, or overflow-literal input disables Calculate/`=` and shows **nothing** — no warning box, no error text, no `aria-invalid`, no `data-invalid`, no caret jump. The `=` key carries the neutral disabled title `Enter a complete expression`. Enter on any blocked expression is a no-op: no request, no error, no selection. Valid edits clear stale results/errors and re-enable `=`; `Clear`/Backspace to empty clears the result to `0` and keeps `=` blocked. Backend semantic errors (e.g. `1/0`, `sqrt(-4)`, `10^309`) leave the syntactically valid expression in place, show their inline annotation, and keep Calculate enabled for retry; a backend `invalid_expression` response is suppressed as a silent block. The browser performs no arithmetic and has no evaluator/AST/`eval`/`new Function` or precomputed results; semantic failures deliberately reach the Go API, which validates independently and is the source of truth. Frontend validation is a usability aid, not a security boundary.

---

## 4. Prerequisites

| Requirement | Version / notes |
| --- | --- |
| **Go** | **1.24 or newer** (`go.mod` declares `go 1.24.0`; verified with Go **1.27.5**). |
| **Node.js** | **24.15+** (24 LTS; verified with **24.22.3**) or **22.22.2+** (22 LTS). `.nvmrc` selects Node 24; `package.json` `engines` is `^22.22.2 \|\| ^24.15.0 \|\| >=26.0.0`. |
| **npm** | Ships with Node.js. |
| **OpenSSL** | Used to generate a random API key (`openssl rand -hex 24`); any strong random source works. |
| **make** | Optional convenience wrapper; plain commands are documented throughout. |
| **Docker + Docker Compose v2** | Optional for the container workflow and for building Cloud Run images. Verified with Docker CLI **27.2.0** / Docker Desktop engine **20.10.17** and Docker Compose **v2.10.2**. Requires network access to pull base images (`golang:1.24-alpine`, `node:24-alpine`, `nginx:1.27-alpine`, `alpine:3.21`) and dependencies during the first build. Build Cloud Run images with `--platform linux/amd64` (the Dockerfiles are multi-platform; `--platform` selects the target architecture). |
| **Google Cloud SDK (`gcloud`)** | Optional; required only to reproduce/redeploy the Cloud Run deployment. Needs a GCP project with billing enabled plus permissions to enable APIs, create Artifact Registry repositories, service accounts, Secret Manager secrets, IAM bindings, and Cloud Run services (roles used here: project Owner). Verified with Google Cloud SDK **572.0.0**. |
| **Ports** | Local dev: backend `8080`, Vite `5173`. Docker defaults: backend `8080`, frontend `3000`. Free them or override (see [Run with Docker Compose](#run-with-docker-compose)). |
| **Browser** | A current browser with `fetch`, `AbortController`, `sessionStorage`, and `inert` support (modern Chrome/Edge/Firefox/Safari). |
| **OS** | macOS, Linux, or Windows with WSL; verification was performed on macOS. No database or Redis is required. |

```bash
go version        # go1.24+ (verified go1.27.5)
node --version    # v24.15+ or v22.22.2+ (verified v24.22.3)
npm --version
openssl version   # optional, for key generation
docker version && docker compose version   # optional, for containers
```

---

## 5. Installation

### Local development (recommended for development)

```bash
# 1. Install dependencies and create local .env files from the committed examples
make install

# 2. Generate an API key and put it in backend/.env (it ships empty in .env.example)
openssl rand -hex 24
# edit backend/.env: CALCULATOR_API_KEY=<paste the generated 48-character hex value>
```

`make install` copies `backend/.env.example` → `backend/.env` and `frontend/.env.example` → `frontend/.env` when missing, runs `go mod download`, and runs `npm install`. Both `.env` files are git-ignored; only `.env.example` files are committed.

Manual equivalent (without `make`):

```bash
cp backend/.env.example backend/.env      # then set CALCULATOR_API_KEY
cp frontend/.env.example frontend/.env    # VITE_API_BASE_URL only; no key
cd backend && go mod download
cd ../frontend && npm install
```

> **Secrets:** `CALCULATOR_API_KEY` is generated locally and never committed. `backend/.env.example` intentionally ships it empty. There is no default key and no hardcoded key in the Go source, Dockerfiles, Compose file, or frontend bundle. Never commit `.env`; share the key out-of-band.

### Docker Compose installation

```bash
cp .env.example .env
openssl rand -hex 24     # paste as CALCULATOR_API_KEY in the root .env
```

The root `.env` configures Compose (see [Run with Docker Compose](#run-with-docker-compose) and [Required environment variables](#8-required-environment-variables)); it is git-ignored and excluded from Docker build contexts. No separate `make install` is needed for Docker.

### Build (optional, non-Docker)

```bash
make build             # backend/bin/server + frontend/dist
# Or individually:
cd backend && go build -o bin/server ./cmd/server
cd frontend && npm run build
```

- **Backend binary:** `backend/bin/server` (git-ignored). It reads environment variables only (it does not load `.env` itself); use `make dev-backend` or export the values before running.
- **Frontend bundle:** `frontend/dist` (git-ignored). Vite inlines `VITE_*` values at build time, so set `VITE_API_BASE_URL` before `npm run build` when targeting a different API origin. The API key is **not** a build-time variable and is never bundled — users enter it at runtime.
- To preview a built bundle locally: `cd frontend && npm run preview` (serves at `http://localhost:4173`); add `http://localhost:4173` to `CORS_ALLOWED_ORIGINS` first.

---

## 6. How to run the backend

```bash
make dev-backend
```

`make dev-backend` sources `backend/.env` and runs `go run ./cmd/server`. It listens on `PORT` (default `8080`). You should see a structured `server listening` log line; check it with:

```bash
curl -sS http://localhost:8080/health
# {"status":"ok"}

export API_KEY='<your-generated-key>'
curl -sS -H "X-API-Key: $API_KEY" http://localhost:8080/api/v1/ping
# {"message":"pong"}
```

Without `make`:

```bash
cd backend
cp .env.example .env      # if missing; set CALCULATOR_API_KEY
set -a && . ./.env && set +a
go run ./cmd/server
```

Or export manually: `CALCULATOR_API_KEY="$(openssl rand -hex 24)" go run ./cmd/server` (then enter that same key in the UI dialog).

Key behaviors:

- `CALCULATOR_API_KEY` is **required** and has no default; missing/blank causes a clear exit-1 startup error. Other invalid configuration (port, rate values, CORS) is also rejected at startup.
- The binary handles `SIGINT`/`SIGTERM` with graceful shutdown: stops accepting new connections, drains in-flight requests for up to 10s, then force-closes.
- Server timeouts: `ReadHeaderTimeout=5s`, `ReadTimeout=10s`, `WriteTimeout=15s`, `IdleTimeout=60s`.
- Health is public at `/health`; `/api/v1/ping` requires `X-API-Key` and is the endpoint the frontend uses to verify a key.
- If the API is behind a reverse proxy or on an untrusted network, terminate TLS and add edge rate limiting there; the server itself speaks plain HTTP. See [Security notes](#security-notes).

---

## 7. How to run the frontend

```bash
make dev-frontend
```

This runs Vite at `http://localhost:5173` (strict port). In a second terminal, with the backend running:

1. Open <http://localhost:5173>.
2. On first use, the **API key dialog** opens automatically. Paste the key from `backend/.env` (`CALCULATOR_API_KEY`) and click **Submit & verify**. The app verifies it with `GET /api/v1/ping`; only a `200 {"message":"pong"}` closes the dialog and stores the key in `sessionStorage`. The header key icon then shows a green dot; its accessible name is **Update API key**.
3. Type an expression (for example `(5 + 3) * 2`) or use the keypad; the browser checks syntax locally and sends valid expressions to `POST /api/v1/calculate` with `X-API-Key`. The result appears in the large right-aligned display (`0` when idle). The left header icon toggles light/dark; the theme preference is stored in `localStorage`, never the key.
4. The key icon opens a prefilled update dialog with **Restore current key**; a failed replacement never overwrites the stored key, and calculation `401` clears the session key and reopens the dialog with an "API key rejected" message. **Cancel**, the close icon, Escape, or clicking outside closes the update dialog without changing the current key or sending a request; cancelling during verification aborts it. The initial setup dialog remains non-dismissible until a key is verified.
5. **Silent live validation:** syntax is checked after every edit, but no error is shown. For example, typing `2 +` only greys out/disables **Calculate**/`=` (title `Enter a complete expression`); there is no warning box, message, red field, or caret jump. Typing `2 + * 3` or `9`.repeat(309) stays equally silent and blocked; pressing Enter does nothing and sends no request. Completing `3` re-enables `=` and calculates normally. Clear/backspacing to empty returns to the idle `0` display and keeps `=` blocked. Actual backend/calculation errors (for example `1 / 0`, a rate limit, or a network failure) still appear as inline annotations.

Without `make`:

```bash
cd frontend
cp .env.example .env      # only VITE_API_BASE_URL is needed
npm install
npm run dev
```

The frontend expects the API at `VITE_API_BASE_URL` (default `http://localhost:8080`, set in `frontend/.env`). The page origin must be listed in the backend's `CORS_ALLOWED_ORIGINS` (defaults include `http://localhost:5173` and `http://127.0.0.1:5173`). Restart the backend after changing CORS and Vite after changing `VITE_API_BASE_URL`.

> **Browser-visible API key — important for production:** the key is entered by the user, sent from the browser, and kept in `sessionStorage`. Anyone with access to the browser, its devtools, or script running on the page can read it. It is a **demo/shared credential**, not secure for production. A production deployment should not give a shared API credential to browser users: put the calculator/credential behind a **server-side proxy or backend-for-frontend** that holds the credential server-side and authenticates users properly (sessions, OAuth/OIDC, per-user tokens), or use another secure credential-management approach. See [API key authentication](#9-api-key-authentication), [Known limitations](#16-known-limitations), and [Security notes](#security-notes).

For a static deployment, build with `VITE_API_BASE_URL` set to the public API origin (`npm run build`), serve `dist/` from any static host (the Docker frontend uses nginx), and add that host's origin to `CORS_ALLOWED_ORIGINS`. The API key is never a build-time variable. A static host needs no other assets: Inter is bundled, and the only external requests are to `VITE_API_BASE_URL`.

---

## Run with Docker Compose

The repository includes a complete two-service Compose stack:

| File | Purpose |
| --- | --- |
| `backend/Dockerfile` | Multi-stage, multi-platform build: build stage runs on `$BUILDPLATFORM` and cross-compiles (`TARGETOS`/`TARGETARCH`); `golang:1.24-alpine` produces a static binary; `alpine:3.21` target runtime runs `/app/server` as non-root uid `10001` with a `/health` health check. No `.env`/secret is copied. |
| `frontend/Dockerfile` | Multi-stage, multi-platform build: native `$BUILDPLATFORM` `node:24-alpine` runs `npm ci` + `npm run build` with the `VITE_API_BASE_URL` build arg; target-platform `nginx:1.27-alpine` serves the static bundle on `$PORT` (default 80; Cloud Run sets 8080). No Node toolchain or secret in the final image. |
| `frontend/nginx.conf` | Rendered from `/etc/nginx/templates/default.conf.template` using `$PORT`: SPA fallback (`try_files … /index.html`), `/health` (and `/healthz` local alias), security headers (`X-Content-Type-Options`, `X-Frame-Options`, `Referrer-Policy`), gzip with `Vary: Accept-Encoding`, long-lived caching for hashed assets, no-cache for `index.html`. |
| `docker-compose.yml` | `backend` + `frontend` services, `/health` health checks, `depends_on: service_healthy`, runtime env injection, published ports, build arg for the API URL. |
| `.env.example` (root) | Compose environment template: **empty** `CALCULATOR_API_KEY`, ports, `VITE_API_BASE_URL`, `CORS_ALLOWED_ORIGINS`, rate limits. |
| `backend/.dockerignore`, `frontend/.dockerignore` | Keep local secrets (`.env*` except examples), `.git`, `node_modules`, `dist`, binaries, coverage/logs out of Docker build contexts; runtime images contain only the compiled binary/static bundle (test sources are used only in build stages). |

### Quick start

```bash
# From the repository root
cp .env.example .env
openssl rand -hex 24        # paste the result as CALCULATOR_API_KEY in .env

docker compose up --build
```

Wait until both services report healthy (`docker compose ps`). Then open:

- **Frontend:** <http://localhost:3000> — enter the same `CALCULATOR_API_KEY` in the API key dialog.
- **Backend API:** <http://localhost:8080> — `curl http://localhost:8080/health` → `{"status":"ok"}`.

Useful commands:

```bash
docker compose ps                  # service/health/port status
docker compose logs -f backend     # structured API request logs (no keys/expressions)
docker compose logs -f frontend    # nginx access/error logs
docker compose down                # stop and remove containers + network (in-memory cache/rate state is lost)
docker compose up -d --build       # rebuild and run detached
```

### Configuration and port overrides

The Dockerfiles are multi-platform: build for Cloud Run with `--platform linux/amd64` even on Apple Silicon. nginx renders its listen port from `$PORT` (Compose default `80`; Cloud Run injects `8080`), and the Go server reads `PORT` (Compose/Cloud Run use `8080`). Defaults (also documented in [Required environment variables](#8-required-environment-variables)):

| Compose variable | Default | Effect |
| --- | --- | --- |
| `CALCULATOR_API_KEY` | **required, no default** | Passed to the backend container at runtime only. Compose refuses to start without it; the backend also exits with a clear error if blank. |
| `BACKEND_PORT` | `8080` | Host port published to container port `8080`. The Go server listens on `PORT` (`8080` in Compose/Cloud Run). |
| `FRONTEND_PORT` | `3000` | Host port published to nginx port `80` (the image's default `$PORT`; Cloud Run injects `PORT=8080` instead). |
| `VITE_API_BASE_URL` | `http://localhost:8080` | **Build-time** public API URL inlined into the frontend bundle. Must be reachable from the user's browser and match the published backend port. |
| `CORS_ALLOWED_ORIGINS` | `http://localhost:3000,http://127.0.0.1:3000` | Exact browser origin(s) allowed by the backend. Must match how users open the frontend. |
| `RATE_LIMIT_REQUESTS` / `RATE_LIMIT_INTERVAL` | `60` / `1m` | Passed through to the backend token bucket. |

**If you change either host port, update all three related values** (API URL, CORS origin, and port) together. For example, if ports `8080`/`3000` are occupied:

```dotenv
# .env
CALCULATOR_API_KEY=<your-generated-key>
BACKEND_PORT=18080
FRONTEND_PORT=13000
VITE_API_BASE_URL=http://localhost:18080
CORS_ALLOWED_ORIGINS=http://localhost:13000
```

```bash
docker compose up --build
# Frontend: http://localhost:13000   API: http://localhost:18080
```

Changing `VITE_API_BASE_URL` requires rebuilding the frontend image (`docker compose build frontend` or `up --build`); changing `CORS_ALLOWED_ORIGINS` requires recreating the backend (`docker compose up -d --force-recreate backend`). You can also pass a different env file with `docker compose --env-file path/to/env up --build`; shell environment variables take precedence over `.env`.

**No secrets in images.** The API key is not present in either Dockerfile, not copied from `.env` (`.dockerignore` excludes it), and not in the image configuration, filesystem, frontend bundle, or logs. The backend receives `CALCULATOR_API_KEY` only as a runtime environment variable; the frontend receives only the public `VITE_API_BASE_URL` at build time, and users enter the key at runtime. The backend runs as non-root (`uid=10001`); nginx serves only the static SPA and does not proxy or hold credentials.

**Production note:** this Compose stack is a self-contained demo/evaluation deployment over plain HTTP. Before exposing it to real users, put it behind TLS and a **server-side proxy/backend-for-frontend** that manages credentials and user auth, protect failed API-key attempts at the edge (see limitations), pin base images by digest, and scan images. The browser-held shared key is not a production secret.

### Docker/Compose verification record

The container setup was built and executed in this repository's environment (Docker CLI 27.2.0 / Docker Desktop engine 20.10.17, Docker Compose v2.10.2, on macOS):

- `docker compose config` validated with default values (`published: 8080`/`3000`, `VITE_API_BASE_URL: http://localhost:8080`, `CORS_ALLOWED_ORIGINS: http://localhost:3000,http://127.0.0.1:3000`). With `CALCULATOR_API_KEY` unset, Compose refuses to start with a required-variable error (Compose v2.10.2 additionally prints a secondary `invalid interpolation format` diagnostic for `:?`; newer Compose versions show the required-variable message alone); the backend image run without the key also exits `1` with `CALCULATOR_API_KEY is required`.
- Because host port `8080` was occupied by an unrelated service in this environment, the end-to-end run used the documented override (`BACKEND_PORT=18080`, `FRONTEND_PORT=13000`, `VITE_API_BASE_URL=http://localhost:18080`, `CORS_ALLOWED_ORIGINS=http://localhost:13000`) from `docker compose up -d --build`. Both containers reached `healthy`; root `.env` auto-loading was verified via `docker compose config` with a temporary ignored `.env` (removed afterwards).
- API checks against the running containers: `/health` `200 {"status":"ok"}`; `ping` with `X-API-Key` `200 {"message":"pong"}`; calculate miss `{"expression":"(5 + 3) * 2","result":16,"cached":false}` then hit `"cached":true`; no key `401`; CORS actual response and preflight (`204`, `Access-Control-Allow-Origin: http://localhost:13000`, allowed headers/methods) correct.
- Real-browser check (headless Chrome against the nginx-served frontend, **10/10 checks**): fresh session prompts for the key and makes no mount request; key verification succeeds against the containerized API; nested-parentheses expression `((2 + 3) * 4)` evaluates to `20` via the API with `X-API-Key`; second submit succeeds; local `2 + @` validation blocks the request with the Go-compatible error; all preflights are `204`; favicon and assets return `200`; no external requests, console errors, or exceptions; key absent from visible DOM.
- Image/log isolation checks: no API key in either image's config or filesystem; no `.env` in images; frontend bundle contains `http://localhost:18080` (build arg applied) and no key; backend runs as uid `10001`; container logs contain no key, `X-API-Key`, expressions, or errors.
- One issue was found and fixed during this verification: static files copied with restrictive host permissions (e.g. `favicon.svg` mode `600`) returned `403` from the nginx worker; the frontend Dockerfile now runs `chmod -R a+rX /usr/share/nginx/html`, and favicon/assets return `200`.
- Final image changes were re-verified locally: Compose (`18080`/`13000`) reached `healthy` with backend `/health` `200` (`/healthz` legacy alias also `200` locally), frontend `/health` `200`, favicon `200`, and API `ping` `200`; a frontend container run with injected `PORT=8080` rendered `listen 8080` and served index/health/favicon on `8080`; `--platform linux/amd64` images report `amd64/linux` and passed local smoke checks (backend health/ping; frontend `PORT=8080`), while native arm64 builds still work for local Compose.
- A **fresh clone of the cloud-deployment tree** was verified from scratch (before the live-validation frontend update): `make install`, `make test` (Go + 523 Vitest at that time + typecheck), `make build`, and empty-key refusal passed locally; `docker compose up -d --build` built both images from committed files only, both services reached `healthy`, backend `/health` (`200 {"status":"ok"}`, local `/healthz` alias also `200`) and frontend `/health`/index/favicon (`200`) were verified, API ping/CORS succeeded, and the real-browser suite passed **10/10** (`((2 + 3) * 4)` → `20`, local validation, preflights, favicon, no key in DOM, no console errors). Image/log secret-isolation checks were also verified in the earlier Docker/fresh-clone run and in the Cloud Run deployment. The subsequent live-validation update was verified with the full local suite (`make test`: Go + **532** Vitest at that time + typecheck), `make build`, shuffled frontend seeds (1, 16, 43, 60), and the 19/19 live Cloud Run browser run above; Dockerfile/Compose inputs were unchanged. The design/mobile refresh was verified with the same full suite and build, local headless-browser checks at 1440/768/390/320, and the 14/14 live Cloud Run run below; only frontend source/assets changed, and the image was rebuilt/deployed as `frontend:v3`. The exact-integer precision update was verified with the full local suite (Go **204** tests + 2 fuzz at that time, **534** frontend tests, typecheck, build, shuffled seeds 1/16/43/60), live API probes around `2^53`, and 7/7 deployed-browser checks; backend and frontend images were rebuilt/deployed as `backend:v4` and `frontend:v4` (Dockerfiles/Compose unchanged). The decimal/root/exponent tolerance contract tests were verified with the full local suite (Go **209** tests + 2 fuzz, **534** frontend tests) and live API probes (30/30 exact, 22/22 tolerance, 11/11 consistency, 11/11 pinned strings); no runtime or deployment change. The API-key update-dialog cancellation fix was verified with the full frontend suite (**537** tests, App 114), typecheck/build, shuffled seeds 1/16/43/60, and **16/16** live browser checks; only frontend files changed, and the image was rebuilt/deployed as `frontend:v5` (backend unchanged). Coverage reporting was verified from a fresh public clone: `make install`, `npm ci` (the Docker install path), `make coverage` (backend **98.6%** statements; frontend **96.47%** statements / **92.14%** branches / **100%** functions / **97.22%** lines at that time), `make test`, typecheck, and build passed; no keys in tree/history or reports. Coverage tooling is dev-only. The calculator-only redesign was verified with the full local suite (Go **209** tests + 2 fuzz, frontend **536** tests, typecheck, build), coverage refresh (frontend **96.52%** statements / **92.06%** branches / **100%** functions / **97.25%** lines across 18 files), and **37/37** live browser checks at 1440/768/390/320 in light and dark; only frontend files changed, and the image was rebuilt/deployed as `frontend:v6` (backend unchanged). The silent-validation change was verified with the full local suite (Go **209** tests + 2 fuzz, frontend **525** tests, typecheck, build, shuffled seeds 1/16/43/60), coverage refresh (frontend **96.58%** statements / **92.00%** branches / **100%** functions / **97.18%** lines across 18 files), and **20/20** live browser checks (typing, Enter, empty, whitespace, overflow literals, backend semantic error, invalid_expression suppression, modal flow); only frontend files changed and the image was rebuilt/deployed as `frontend:v7` (backend unchanged). The responsive-tier change was verified with the full local suite (Go **209** tests + 2 fuzz, frontend **525** tests, typecheck, build, shuffled seeds 1/16/43/60), coverage refresh (frontend **96.60%** statements / **91.36%** branches / **100%** functions / **97.20%** lines across 18 files at that time), local + **25/25** live browser checks across ten viewports (1440×1000, 1440×900, 1366×768, 1024×900, 1024×768, 768×900, 768×768, 640×720, 390×844, 320×568), and refreshed live screenshots; only frontend CSS/auto-grow changed and the image was rebuilt/deployed as `frontend:v8` (backend unchanged). The dark-canvas change was verified with the full local suite (Go **209** tests + 2 fuzz, frontend **525** tests, typecheck, build, shuffled seeds 1/16/43/60), coverage refresh (frontend **96.61%** statements / **91.40%** branches / **100%** functions / **97.22%** lines across 18 files), local + **11/11** live browser checks (light canvas/meta unchanged, dark html/body/shell `#14321E` + meta + radial + `#414141` panel, 1440/768/390/320 no overflow/targets, 320 dark dialog, persistence across reload, light restore, one calculate request, no console errors), and refreshed live dark screenshots; only frontend CSS/theme-color changed and the image was rebuilt/deployed as `frontend:v9` (backend unchanged).
- The Compose stack was stopped and removed after verification (`docker compose down`); the default-port configuration is validated by `docker compose config`, while the live runs used the overrides above.

---

## Deployed on Google Cloud Run

The application is **deployed and live** on Google Cloud Run as two independent services in project **`blissful-epoch-495813-j7`**, region **`europe-west1`**.

| Resource | Value |
| --- | --- |
| **Frontend (live)** | **<https://calculator-frontend-175230600837.europe-west1.run.app>** |
| Frontend Cloud Run alias | `https://calculator-frontend-gisfaa23na-ew.a.run.app` (also served and allowed by CORS) |
| **Backend API (live)** | **<https://calculator-backend-175230600837.europe-west1.run.app>** |
| Backend Cloud Run alias | `https://calculator-backend-gisfaa23na-ew.a.run.app` |
| Backend health | <https://calculator-backend-175230600837.europe-west1.run.app/health> → `200 {"status":"ok"}` |
| Frontend health | <https://calculator-frontend-175230600837.europe-west1.run.app/health> → `200 ok` |
| GCP project / region | `blissful-epoch-495813-j7` (number `175230600837`) / `europe-west1` |
| Billing | Enabled on the project; workloads use only Cloud Run, Artifact Registry, and Secret Manager (no database/Redis/Kubernetes/load balancer). Other standard project-default APIs are enabled with no resources created; see below. |
| Artifact Registry | `europe-west1-docker.pkg.dev/blissful-epoch-495813-j7/calculator` (Docker repo `calculator`) |
| Images | `calculator/backend:v4` (amd64, deployed revision `calculator-backend-00007-xbf`), `calculator/frontend:v9` (amd64, revision `calculator-frontend-00009-vr6`) |
| Secret | Secret Manager secret `calculator-api-key` (user-managed replication `europe-west1`, version `1`, enabled) |
| Service accounts | `calculator-backend-sa@blissful-epoch-495813-j7.iam.gserviceaccount.com`, `calculator-frontend-sa@blissful-epoch-495813-j7.iam.gserviceaccount.com` |
| Public access | `allUsers` → `roles/run.invoker` on both services; `/api/v1/*` is still protected by application-level `X-API-Key`; `/health` and the static frontend are public |

> **API key:** the key is **not** in this README or in the repository, frontend bundle, images, or deployment config plaintext. It exists only in Secret Manager (and is provided separately out-of-band). Retrieve it with:
> `gcloud secrets versions access latest --secret=calculator-api-key --project=blissful-epoch-495813-j7`
> Users enter it in the deployed frontend's API key dialog. It is a browser-visible shared demo credential; see the security warning below and [Security notes](#security-notes). Rotate it by adding a new secret version and rolling a new backend revision (see [Changing/rotating the key](#changingrotating-the-key)).

### Deployment architecture

```text
                     HTTPS (Cloud Run-managed TLS)
Browser ─────────────────────────────────────────────────────────────┐
  │                                                                  │
  ├──► calculator-frontend (Cloud Run, europe-west1)                 │
  │      nginx serving static Vite bundle on PORT=8080               │
  │      VITE_API_BASE_URL = https://calculator-backend-...run.app   │
  │      service account: calculator-frontend-sa                     │
  │        └─ artifactregistry.reader on repo "calculator"           │
  │      min 0 / max 3 instances · 1 CPU · 256Mi · concurrency 80    │
  │      no secrets, no env, no API proxy                            │
  │                                                                  │
  └──► calculator-backend (Cloud Run, europe-west1)                  │
         Go API on PORT=8080 · public HTTPS ingress                 │
         service account: calculator-backend-sa                     │
           ├─ artifactregistry.reader on repo "calculator"          │
           └─ secretmanager.secretAccessor on "calculator-api-key"  │
         env: CALCULATOR_API_KEY ← secretKeyRef calculator-api-key:latest
              CORS_ALLOWED_ORIGINS = both frontend Cloud Run URLs   │
              RATE_LIMIT_REQUESTS=60, RATE_LIMIT_INTERVAL=1m        │
         min 0 / max 3 instances · 1 CPU · 256Mi · concurrency 80   │
         /api/v1/* requires X-API-Key + per-instance token bucket   │
         /health is public; in-memory result cache + rate limiter   │
```

- **No extra infrastructure:** no Cloud SQL, no Redis/Memorystore, no GKE/Kubernetes, no load balancer, no Cloud Build pipeline, no VPC connector, no custom domain. Images were built locally with Docker (`--platform linux/amd64`) and pushed to Artifact Registry; `gcloud run deploy` created the services. The backend keeps the existing in-memory cache and rate limiter — both are **instance-local** and may reset on restart/cold start (see [Known limitations](#16-known-limitations)).
- **APIs enabled:** deployment-specific APIs enabled for this work: `run.googleapis.com`, `artifactregistry.googleapis.com`, `secretmanager.googleapis.com`, `iam.googleapis.com` (plus pre-existing `serviceusage.googleapis.com`). The project also has standard project-default APIs enabled (e.g. `logging`, `monitoring`, `cloudtrace`, `telemetry`, `storage`/`storage-api`, `pubsub`, `datastore`, `bigquery*`, `containerregistry`, `sql-component`, `iamcredentials`, `servicemanagement`, `cloudapis`) with **no resources created** in them (Pub/Sub topics 0, GCS buckets 0, BigQuery datasets 0, Cloud Run jobs 0). Cloud Build, Compute Engine, GKE, Redis, Cloud SQL Admin, and Firestore are **not** enabled; no database, Redis, Kubernetes, or load-balancer resources exist.
- **Runtime service accounts & least privilege:** neither service uses the default compute service account. `calculator-backend-sa` has only `roles/artifactregistry.reader` on repo `calculator` and `roles/secretmanager.secretAccessor` on secret `calculator-api-key`; `calculator-frontend-sa` has only `roles/artifactregistry.reader` on repo `calculator` and no secret access.
- **Secret injection:** `CALCULATOR_API_KEY` is a `secretKeyRef` (`calculator-api-key:latest`) in the backend service env; no plaintext key appears in the service spec, image, Dockerfile, build args, deployment commands/scripts, or repository. Only the backend service account can read the secret.
- **CORS:** `CORS_ALLOWED_ORIGINS` is set to the two exact frontend Cloud Run URLs (canonical and legacy alias), **no wildcard**. Allowed methods `GET, POST, OPTIONS`; allowed headers `Content-Type, X-API-Key`; preflight `OPTIONS` is answered before auth/rate limiting (`204`, no API key required). Disallowed origins receive no `Access-Control-Allow-Origin` header.
- **Ports:** Cloud Run injects `PORT=8080` for both services. The Go backend reads `PORT` from the environment (it listens on `:8080`); the frontend nginx template renders `listen $PORT` and serves the SPA on `8080`. Local Docker Compose keeps its default port `80` in the image and maps host `3000` → `80`.
- **Health path:** the canonical health endpoint is **`/health`**. Cloud Run's front end intercepts the exact `/healthz` path before the container (external `/healthz` returns a Google 404 while `/health` reaches the app), so Cloud Run checks use `/health`; `/healthz` remains a local/legacy alias and is tested locally. This was found and fixed during deployment (see verification record).
- **Scaling/cost controls:** both services: `--min-instances=0` (scale to zero), `--max-instances=3`, `--cpu=1`, `--memory=256Mi`, `--concurrency=80`, `--timeout=30s`. No always-on instances, database, or load balancer; Artifact Registry holds two small images and Secret Manager one secret version, keeping baseline cost minimal (Cloud Run request/CPU charges apply when used). No budget alert was created; the Cloud Billing Budget API is not enabled, so budgets were not listed — treat cost alerting as **not configured**.

### How this deployment was built

Reproducible outline (no key literal anywhere; substitute your own project/URLs; key generated into Secret Manager, never a script/source file):

```bash
export PROJECT=blissful-epoch-495813-j7 REGION=europe-west1
gcloud config set project "$PROJECT"
gcloud services enable run.googleapis.com artifactregistry.googleapis.com \
  secretmanager.googleapis.com iam.googleapis.com --project "$PROJECT"

# Artifact Registry repository + dedicated runtime service accounts
gcloud artifacts repositories create calculator --repository-format=docker \
  --location "$REGION" --project "$PROJECT"
gcloud iam service-accounts create calculator-backend-sa --project "$PROJECT"
gcloud iam service-accounts create calculator-frontend-sa --project "$PROJECT"

# Secret: generate into a private temp file (never echoed/committed), upload, then delete
umask 077
openssl rand -hex 24 > /tmp/calculator-api-key
gcloud secrets create calculator-api-key --data-file=/tmp/calculator-api-key \
  --replication-policy=user-managed --locations "$REGION" --project "$PROJECT"
rm -f /tmp/calculator-api-key
gcloud secrets add-iam-policy-binding calculator-api-key --project "$PROJECT" \
  --member="serviceAccount:calculator-backend-sa@${PROJECT}.iam.gserviceaccount.com" \
  --role="roles/secretmanager.secretAccessor"
for sa in calculator-backend-sa calculator-frontend-sa; do
  gcloud artifacts repositories add-iam-policy-binding calculator --location "$REGION" --project "$PROJECT" \
    --member="serviceAccount:${sa}@${PROJECT}.iam.gserviceaccount.com" --role="roles/artifactregistry.reader"
done

# Build and push amd64 images (Cloud Run runs linux/amd64)
gcloud auth configure-docker "${REGION}-docker.pkg.dev"
REG="${REGION}-docker.pkg.dev/${PROJECT}/calculator"
docker build --platform linux/amd64 -t "${REG}/backend:v4" ./backend
docker push "${REG}/backend:v4"
docker build --platform linux/amd64 --build-arg VITE_API_BASE_URL="https://<backend-url>" \
  -t "${REG}/frontend:v9" ./frontend
docker push "${REG}/frontend:v9"

# Backend: secret injected at runtime, exact-origin CORS, scale-to-zero, capped instances
gcloud run deploy calculator-backend --project "$PROJECT" --region "$REGION" \
  --image "${REG}/backend:v4" --service-account "calculator-backend-sa@${PROJECT}.iam.gserviceaccount.com" \
  --allow-unauthenticated --port 8080 --memory 256Mi --cpu 1 --concurrency 80 \
  --min-instances 0 --max-instances 3 --timeout 30s \
  --set-secrets "CALCULATOR_API_KEY=calculator-api-key:latest" \
  --set-env-vars "RATE_LIMIT_REQUESTS=60,RATE_LIMIT_INTERVAL=1m"

# Frontend: backend URL baked at build time; nginx listens on Cloud Run's PORT
gcloud run deploy calculator-frontend --project "$PROJECT" --region "$REGION" \
  --image "${REG}/frontend:v9" --service-account "calculator-frontend-sa@${PROJECT}.iam.gserviceaccount.com" \
  --allow-unauthenticated --port 8080 --memory 256Mi --cpu 1 --concurrency 80 \
  --min-instances 0 --max-instances 3 --timeout 30s

# Set CORS to the exact deployed frontend URLs (use an env-vars file for comma-separated origins)
# gcloud run services update calculator-backend --region "$REGION" --env-vars-file cors-env.yaml
```

(During this deployment the backend URL was `https://calculator-backend-175230600837.europe-west1.run.app`; the frontend was built against it, then CORS was set to both frontend Cloud Run URLs. `gcloud run services update --update-env-vars` rejects commas inside values on this SDK version, so the final CORS update used an env-vars YAML file; the secret binding was preserved.)

### Deployment verification record

All checks below were executed against the live Cloud Run URLs (Docker CLI 27.2.0, `gcloud` 572.0.0, region `europe-west1`):

- **Build/deploy:** initial backend deployment failed with `exec format error` because local images were arm64; Dockerfiles were made multi-platform and rebuilt with `--platform linux/amd64` (images report `amd64/linux`). Backend revision `calculator-backend-00007-xbf` and frontend revision `calculator-frontend-00009-vr6` are serving 100% of traffic; the failed arm64 revision, retired prior revisions (backend `00002`–`00006`, frontend `00001`–`00008`), stale `backend:v1` / `backend:v2` / `backend:v3` / `frontend:v1` / `frontend:v2` / `frontend:v3` / `frontend:v4` / `frontend:v5` / `frontend:v6` / `frontend:v7` / `frontend:v8` tags, and untagged arm64 image digest were deleted. Only the two current revisions and tags `backend:v4` / `frontend:v9` remain. Both services report healthy (Cloud Run startup TCP probe succeeded on port 8080).
- **Health:** `GET https://calculator-backend-175230600837.europe-west1.run.app/health` → `200 {"status":"ok"}`; `GET https://calculator-frontend-175230600837.europe-west1.run.app/health` → `200 ok`. (`/healthz` on the public Cloud Run hostname returns Google's 404 because the edge intercepts it; `/healthz/` reaches the app as a 404 route; the app's `/health` works — see endpoint docs.)
- **Valid calculation with secret-backed API key:** `POST /api/v1/calculate` with `X-API-Key` → `{"expression":"(5 + 3) * 2","result":16,"cached":false}`, then identical request → `{"expression":"(5 + 3) * 2","result":16,"cached":true}`; `7 * 6` → `42`; `1 / 0` → `400 {"error":{"code":"division_by_zero","message":"Division by zero at position 3"}}`; `ping` → `200 {"message":"pong"}`. This proves Secret Manager injection and application-level auth are working.
- **No/invalid API key rejected:** missing key and wrong key on `/api/v1/ping` and `/api/v1/calculate` → `401 {"error":{"code":"unauthorized","message":"Missing or invalid API key"}}`, with no `X-RateLimit-*` headers; health remains public.
- **CORS from deployed frontend:** preflight `OPTIONS /api/v1/calculate` **without an API key**, `Origin: https://calculator-frontend-175230600837.europe-west1.run.app` (and the legacy frontend alias) → `204` with `Access-Control-Allow-Origin` equal to that origin, `Access-Control-Allow-Methods: GET, POST, OPTIONS`, `Access-Control-Allow-Headers: Content-Type, X-API-Key`, `Access-Control-Max-Age: 600`, `Vary: Origin`. Actual keyed GET/POST responses carry `Access-Control-Allow-Origin` and `Access-Control-Expose-Headers: Retry-After, X-RateLimit-Limit, X-RateLimit-Remaining, X-Request-Id`. A disallowed origin (`https://evil.example`) receives no CORS headers; no wildcard is configured.
- **Live-validation frontend update (`frontend:v2`, revision `calculator-frontend-00002-npr`, 19/19 real-browser checks):** fresh deployed page + key verification; typing `2 +` shows `Unexpected end of expression at position 4` immediately with no Enter, marks the input invalid, keeps focus/caret steady, and disables Calculate/`=` (title `Fix the expression to calculate`) with zero calculate requests; typing the final `3` clears the error live and enables Calculate (then Enter → real result `5`); keypad `2`, `+` shows the incomplete-expression error immediately, `3` clears it, and keypad Calculate → `5`; typing `2 + * 3` shows the error immediately without a live selection, Enter makes no API call and selects the offending `*` at `[4,5]`, keypad Backspace deletes the selection → `2 +  3` (error cleared, Calculate enabled), Enter → `5`; whitespace-only input shows the empty prompt live and disables Calculate; clearing to empty returns to idle; 390px mobile live error has no horizontal overflow; key absent from DOM, no external requests, no console errors/exceptions. Backend/CORS/health unchanged and re-verified. (Screenshots from that pass were replaced by the current design set under `docs/screenshots/`.)
- **Full browser flow (real Chrome against the deployed frontend, 10/10 checks, initial `frontend:v1` deployment):** fresh session auto-opens the API-key dialog with **no mount API request**; key verification succeeds against the Cloud Run backend and stores the session key; nested-parentheses expression `((2 + 3) * 4)` evaluates to **20** through the deployed API and second submit also returns 20; two calculate POSTs carry `X-API-Key`; CORS preflights return `204`; local invalid expression `2 + @` is blocked with zero API calls and the Go-compatible error; deployed nginx serves `favicon.svg`/assets `200`; no external requests, console errors, or uncaught exceptions; key absent from visible DOM.
- **Decimal normalization update (`backend:v3`, revision `calculator-backend-00006-vg4`):** `(3*3%)+(4*5%)` → `{"expression":"(3*3%)+(4*5%)","result":0.29,"cached":false}` then identical request → `"result":0.29,"cached":true`; `0.1+0.2` → `0.3`; `3*0.1` → `0.3`; `0.1*0.1` → `0.01`; `1/3` → `0.333333333333333`; `sqrt(2)` → `1.4142135623731`; `0.0000000000001` → `1e-13`; health `200`, ping `200`, no-key `401`, preflight `204` unchanged. Real-browser run **8/8**: deployed UI shows **0.29** for `(3*3%)+(4*5%)` (not `0.29000000000000004`), **0.3** for `0.1+0.2`, `0.333333333333333` for `1/3`, `1e-13` for `0.0000000000001`; live validation still shows immediate errors/disables Calculate; `2 + 3` → `5`; key absent from DOM, no external requests/console errors.
- **Calculator-only flat-tactile redesign (`frontend:v6`, revision `calculator-frontend-00006-jml`; live **37/37**):** applies `frontend/design.md` — green canvas `#9BE7A4` with subtle ambient light; 304px, 40px-radius elevated panel (`#F5F5F5` light / `#414141` dark, 32/20/28px padding); self-hosted Inter; centered 18px/600 title; 22px right-aligned expression; 46px/500 result with 36/28/22px auto-scale; 1px divider; 4-column, 12px-gap keypad of 57px circular flat keys with the dual border, accent-green operators, red Clear, wide green `=`; 160ms flat hover/active transitions with no press scale. Removed the hero, examples, help, footer/GitHub/session prose, visible status copy, result echo/API badge, HTTP/code chips, error cards, logo, and IBM Plex/paper-ink styling; kept live validation, caret/keypad behavior, API key dialog initial/update/cancel/restore, focus trap/restore, 401 recovery, loading/error/retry states. Browser checks at 1440/768/390/320 in light and dark: zero horizontal overflow; panel 304px; 23 keypad keys at 57px; no target under 44px; expression 44px/22px; key field 16px; all sampled text pairs pass AA in both themes; light/dark persistence (`calculator.theme` only in localStorage; key stays in sessionStorage); live validation (`2 +` error, Calculate disabled; `2 + 3` → 5); backend error annotation without chips (`1 / 0`); keypad `7 × 6 = 42`; 15-digit result 22px and 9-digit result 36px; initial dialog non-dismissible; update dialog fits 320×568 with internal scroll and Cancel/Escape; no old chrome, no key in DOM/localStorage, no external requests, no console errors. Screenshots: `docs/screenshots/desktop-light-1440.png`, `desktop-light-result-1440.png`, `desktop-dark-result-1440.png`, `tablet-light-768.png`, `tablet-dark-768.png`, `mobile-light-390.png`, `mobile-dark-390.png`, `mobile-light-320.png`, `mobile-dark-320.png`, `mobile-error-light-390.png`, `desktop-update-light-1440.png`, `mobile-update-dark-320.png`, `mobile-initial-light-320.png`.
- **Exact-integer precision update (`backend:v4`, revision `calculator-backend-00007-xbf`; `frontend:v4`, revision `calculator-frontend-00004-4b7`):** `9007199254740992+1` → **400** `{"error":{"code":"inexact_result","message":"Exact integer result is not representable in float64 at position 17"}}`; `9007199254740993` → **400** `Integer literal is not exactly representable in float64 at position 1`; `9007199254740992+3` → 400 at position 17; `2^53+1` → 400 at position 5; `10000000000000000+1` → 400 at position 18. Exact cases: `9007199254740992` → 9007199254740992; `9007199254740991+1` → 9007199254740992; `9007199254740992+2` → 9007199254740994 (miss, then cache hit with the same exact value); `9007199254740992+4` → 9007199254740996; `9007199254740992*2` → 18014398509481984; `9007199254740992*3` → 27021597764222976; `9007199254740994/2` → 4503599627370497; `1234567890123456` → 1234567890123456; `10000000000000000+2` → 10000000000000002. Existing approximations unchanged: `0.1+0.2` → 0.3, `1/3` → 0.333333333333333, `2^100` → 1.26765060022823e+30, `10^308` → 1e+308, `10000000000000000*10000000000000000` → 1e+32. Real-browser **7/7**: UI shows **Inexact result**, backend message/position, `2^53` hint, `HTTP 400`/`inexact_result` chips, invalid field, Calculate enabled for retry, no wrong result; literal `9007199254740993` errors; `+2` renders **9007199254740994** and `+4` renders **9007199254740996**; no overflow/external requests/console errors; key absent.
- **Decimal/division/root/exponent precision contract (live, no deployment change):** exact decimal/perfect-root/integer-power results **30/30**; high-precision tolerance probes **22/22** with worst relative error **3.5e-15** (`sqrt(2)`, measured against Python `Decimal` references) inside the `1e-14` contract; pinned normalized strings **11/11**; consistency pairs **11/11** (`sqrt` vs `x^0.5`, `sqrt(0.5)` vs `2^-0.5`/`0.5^0.5`, `2^1.5` vs `2*sqrt(2)`, `3^2.5` vs `9*sqrt(3)`, `sqrt(2)^2` vs `2`, `1/3*3` vs `1`, `0.1+0.2` vs `0.3`). The long probe sweep exceeded 60 requests/minute, exercised `429` + `Retry-After` (retries succeeded), and health returned `200`. Service unchanged: `backend:v4` / `calculator-backend-00007-xbf`, `frontend:v4` / `calculator-frontend-00004-4b7`; tests and docs only.
- **Update-dialog cancellation (`frontend:v5`, revision `calculator-frontend-00005-9jd`; live **16/16**):** initial setup dialog remains non-dismissible (no Cancel/Close controls; Escape and backdrop click ignored); update dialog shows **Cancel**, a 44px close icon, Submit, and Restore, with a footer noting that Cancel keeps the current key. Cancel, close icon, Escape, and backdrop each close the dialog after field edits without changing the stored key, expression, or sending a `ping`; clicking inside the dialog does not dismiss it; focus returns to the **Update API key** trigger, the scroll lock/inert background are released, and the original key still calculates (`2 + 2` → `4`). At 390×844 the update dialog fits with Cancel/Close visible and no page overflow; Cancel closes and retains trigger focus. No key in DOM, no external requests, no console errors/exceptions. Unit tests additionally cover cancelling during an in-flight verification (ping aborted, late `pong` ignored, stored key unchanged).
- **Silent validation (`frontend:v7`, revision `calculator-frontend-00007-9xq`; live **20/20**):** initial empty expression disables `=`, shows no alert/error/aria-invalid; typing `2 +` (and `2 + * 3`) leaves only `=` disabled with the neutral title `Enter a complete expression`, result `0`, no warning box/`.error`/`aria-invalid`/`data-invalid`; no request is sent; Enter is a silent no-op with the caret unmoved and Calculate still disabled. Fixing to `2 + 3` shows no error and enables `=`; Enter returns 5 via the API. Clear, empty Enter, whitespace, and a 309-digit overflow literal stay silent and make zero API calls. A backend semantic error (`1 / 0`) still renders the inline “Division by zero” annotation with Calculate enabled for retry; editing to an invalid expression clears that alert and blocks `=` silently; a backend `invalid_expression` response is suppressed as a silent block (unit-tested). Update dialog open/Cancel still works; no key in DOM/localStorage, no external requests, no console errors/exceptions. Screenshots: `docs/screenshots/desktop-invalid-blocked-1440.png`, `mobile-invalid-blocked-390.png`.
- **Responsive calculator sizing (`frontend:v8`, revision `calculator-frontend-00008-nm8`; live **25/25**):** phone tier unchanged (304px panel, 57px keys, 18/22/46px type, 12px gap) at 390×844 and 320×568; medium tier (344px, 66px keys, 20/24/52px type, 12px gap) at 1366×768, 1024×768, 768×900, and 768×768; large tier (400px, 76px keys, 22/26/60px type, 14px gap, 48px icon controls, 380px dialog) at 1440×1000 and 1440×900; 1024×900 uses large, 640×720 stays phone. Every tier: zero horizontal overflow; all targets ≥44px; panels fit their viewport heights (medium ≤768, large ≤900); result auto-scale 9 chars → 48/42/36px and 15 chars → 30px on large; dark tokens and 400px panel; silent invalid input still only blocks `=`. At 320×568 the dark update dialog and light initial dialog fit with internal scrolling and ≥44px targets. No console errors/exceptions. Screenshots refreshed live: `desktop-light-1440.png`, `desktop-light-result-1440.png`, `desktop-dark-result-1440.png`, `tablet-light-768.png`, `tablet-dark-768.png`, `mobile-light-390.png`, `mobile-dark-390.png`, `mobile-error-light-390.png`, `mobile-light-320.png`, `mobile-dark-320.png`, `desktop-update-light-1440.png`, `mobile-update-dark-320.png`, `mobile-initial-light-320.png`, `desktop-invalid-blocked-1440.png`, `mobile-invalid-blocked-390.png`.
- **Dark background (`frontend:v9`, revision `calculator-frontend-00009-vr6`; live **11/11**):** light mode unchanged — mint canvas `#9BE7A4` on html/body/shell, meta `#9BE7A4`, panel `#F5F5F5`; toggling dark sets html/body/shell `#14321E` (rgb(20, 50, 30)), meta `#14321E`, a green ambient radial, and the `#414141` panel with the result preserved; no overflow and targets ≥44px at 1440/768/390/320; 320×568 update dialog fits over the dark canvas with overlay; dark preference survives reload (canvas/meta `#14321E`, no dialog); switching back to light restores `#9BE7A4` and the light panel; one calculate request; no console errors/exceptions. Live CSS contains `--canvas:#14321e`; JS carries both theme-color values; dark screenshots refreshed: `desktop-dark-result-1440.png`, `tablet-dark-768.png`, `mobile-dark-390.png`, `mobile-dark-320.png`, `mobile-update-dark-320.png`.
- **Frontend key absence / build wiring:** deployed JS bundle contains the backend Cloud Run URL (`calculator-backend-175230600837`) exactly once and **0 occurrences** of the API key; the frontend service has no env vars (`null`) and no secret binding; `index.html`/assets return `200` with `Cache-Control: no-cache` for HTML, security headers, and gzip `Vary: Accept-Encoding`; `/health` `200`.
- **Secret/IAM isolation:** backend service spec has `CALCULATOR_API_KEY` as `valueFrom.secretKeyRef` (`calculator-api-key`, key `latest`) — no plaintext; secret IAM grants `secretmanager.secretAccessor` only to `calculator-backend-sa`; both services are public via `allUsers` `run.invoker` (frontend public; backend protected by app API key); repo reader grants only the two runtime SAs; secret has user-managed replication in `europe-west1`; image configs/files and container logs contain no API key; no key or expressions appear in any retained logs. Serving revisions have **zero error-severity entries**; retained Cloud Logging history (24h) still includes 4 ERROR entries at 2026-12-24T17:51:29Z — 3 from the failed/deleted arm64 revision `calculator-backend-00001-p6b` (exec format error + startup probe failure) and 1 control-plane error — historical only and not from the serving revision.
- **Cleanup:** failed/retired revisions, stale arm64 tag, and untagged arm64 image were deleted; temporary local Docker images and verification credential/key copies are cleaned up after verification. The two Cloud Run services, Artifact Registry images (`backend:v4`, `frontend:v9`), Secret Manager secret, and runtime SAs remain deployed. No Cloud SQL/Redis/GKE/LB/Cloud Build resources exist or were created.

**Deployment caveats:** Cloud Run's managed HTTPS is used at the edge, but this remains a **demo deployment with a browser-visible shared API key**; the backend is public behind that key and failed-key attempts are not rate limited (no Cloud Armor/WAF). Cache and rate limiting are instance-local (up to 3 instances). See [Known limitations](#16-known-limitations) and [Security notes](#security-notes).

---

## 8. Required environment variables

There are three env files for three purposes. Only `.env.example` templates are committed; all real `.env` files are git-ignored. **Never commit secrets.**

### Backend (`backend/.env` for local development)

| Variable | Default | Required | Description |
| --- | --- | --- | --- |
| `CALCULATOR_API_KEY` | — | **Yes** | Shared secret checked against `X-API-Key`. No default, no hardcoded fallback; missing/blank prevents startup. Generate with `openssl rand -hex 24`. |
| `PORT` | `8080` | No | HTTP listen port (integer 1–65535). In Docker, the container always listens on `8080`; `BACKEND_PORT` selects the host port. |
| `RATE_LIMIT_REQUESTS` | `60` | No | Token-bucket capacity per client IP (burst limit) and tokens refilled per interval (integer ≥ 1). |
| `RATE_LIMIT_INTERVAL` | `1m` | No | Refill interval as a Go duration (`1m`, `60s`, `500ms`; must be positive). Default: 60 requests per minute (1 token/sec). |
| `CORS_ALLOWED_ORIGINS` | `http://localhost:5173,http://127.0.0.1:5173` | No | Comma-separated exact browser origins allowed by CORS; `*` allows any origin (local experimentation only). |

The backend reads **only** these names. Legacy variables (`API_KEY`, `RATE_LIMIT_RPS`, `RATE_LIMIT_BURST`) are ignored; remove them from older env files. The binary reads the process environment only; `make dev-backend` sources `backend/.env`, while direct `go run` requires exported variables or an explicit `set -a && . ./.env && set +a`.

### Frontend (`frontend/.env` for local development)

| Variable | Default | Required | Description |
| --- | --- | --- | --- |
| `VITE_API_BASE_URL` | `http://localhost:8080` | No | Public base URL of the Go API; trailing slashes trimmed. Vite inlines it at build/dev time. |

**No API key belongs in `frontend/.env`.** `VITE_CALCULATOR_API_KEY` and `VITE_API_KEY` are intentionally **not read**; remove them from older env files. The key is entered at runtime in the dialog, verified with `/api/v1/ping`, kept in `sessionStorage`, and sent only as `X-API-Key`. Vite exposes every `VITE_*` value to the browser bundle, so a credential must never be placed there.

### Docker Compose (root `.env`)

```dotenv
# .env (git-ignored) — copy from .env.example
CALCULATOR_API_KEY=            # REQUIRED: paste output of `openssl rand -hex 24`
BACKEND_PORT=8080              # host port published to container :8080
FRONTEND_PORT=3000             # host port published to container :80
VITE_API_BASE_URL=http://localhost:8080
CORS_ALLOWED_ORIGINS=http://localhost:3000,http://127.0.0.1:3000
RATE_LIMIT_REQUESTS=60
RATE_LIMIT_INTERVAL=1m
```

- Compose passes `CALCULATOR_API_KEY` to the backend **at runtime only** and refuses to start when it is unset. It is never an image build arg, never copied into an image (`.dockerignore` excludes `.env*` except examples), and never part of the frontend build.
- `VITE_API_BASE_URL` is the only value passed at frontend build time (a public API URL, not a secret).
- If you change `BACKEND_PORT`/`FRONTEND_PORT`, also change `VITE_API_BASE_URL` and `CORS_ALLOWED_ORIGINS` to match, and rebuild the frontend. See [Run with Docker Compose](#run-with-docker-compose).
- Compose loads root `.env` automatically; use `--env-file another.env` for a different file; shell environment variables override `.env`.
- `backend/.env` and `frontend/.env` are for non-Docker local development only; they are not used by Compose.

### Google Cloud Run deployment

The live Cloud Run services do **not** read local `.env` files. Their configuration is:

| Setting | Backend (`calculator-backend`) | Frontend (`calculator-frontend`) |
| --- | --- | --- |
| `CALCULATOR_API_KEY` | **Secret Manager** `calculator-api-key:latest`, injected as `secretKeyRef` (`secretmanager.secretAccessor` on `calculator-backend-sa`) | Not present (no env/secret); users enter it in the dialog |
| `CORS_ALLOWED_ORIGINS` | Both exact frontend Cloud Run URLs: `https://calculator-frontend-175230600837.europe-west1.run.app,https://calculator-frontend-gisfaa23na-ew.a.run.app` | n/a |
| `RATE_LIMIT_REQUESTS` / `RATE_LIMIT_INTERVAL` | `60` / `1m` | n/a |
| `PORT` | `8080`, injected by Cloud Run; the Go server reads it | `8080`, injected by Cloud Run; nginx template renders `listen $PORT` |
| `VITE_API_BASE_URL` | n/a | **Build-time** arg = `https://calculator-backend-175230600837.europe-west1.run.app` (inlined in the bundle, not an env var at runtime) |
| Other | No database/Redis/cache env; in-memory cache and rate limiter | No API proxy, no secrets, no env |

Retrieve the key (never commit it or put it in the README/frontend env):

```bash
gcloud secrets versions access latest --secret=calculator-api-key \
  --project=blissful-epoch-495813-j7
```

To change the key: add a new secret version, roll a new backend revision so `secretKeyRef` picks up `latest` (for example `gcloud run services update calculator-backend --region=europe-west1 --update-secrets=CALCULATOR_API_KEY=calculator-api-key:latest`), then enter the new key via **Update API key** in the UI. Old keys are rejected after the new revision is serving; existing instances may briefly serve the prior revision during rollout.

### Changing/rotating the key

1. Generate a new key (`openssl rand -hex 24`).
2. Update `CALCULATOR_API_KEY` in `backend/.env` (local) or root `.env` (Compose), then restart the backend (`make dev-backend`; `docker compose up -d --force-recreate backend`).
3. In the browser use **Update API key** and verify the new key; the old key is immediately rejected (`401`). A calculation `401` clears the stale session key and reopens the dialog.

---

## 9. API key authentication

### Mechanism

- The expected key is read at startup from `CALCULATOR_API_KEY` only. There is **no default, no hardcoded key, and no public endpoint that exposes it**; missing/blank configuration refuses startup.
- Clients send the key in the **`X-API-Key`** request header on both protected endpoints (`GET /api/v1/ping`, `POST /api/v1/calculate`). `GET /health` is public and key-independent.
- Comparison is constant-time over SHA-256 digests (`subtle.ConstantTimeCompare`). Missing and invalid keys return the **identical** `401` envelope, so callers cannot distinguish "no key" from "wrong key". An empty configured key fails closed (all requests rejected).
- If multiple `X-API-Key` headers are sent, only the first value is used; a later valid duplicate cannot rescue a wrong/empty first one. Keys are matched exactly (the configured key is trimmed at startup; request values are not normalized). Header-name lookup is case-insensitive as usual HTTP.
- Authentication runs **before** rate limiting and body parsing: unauthenticated requests return `401`, carry no `X-RateLimit-*` headers, and consume no quota. Every protected request must carry a valid key, including cache hits, and `/api/v1/ping` shares the per-IP bucket with `/api/v1/calculate`.
- Keys are never placed in URLs/query strings, response bodies or response headers, CORS preflight headers, cookies, error messages, or logs (clients send the key in the request's `X-API-Key` header). Request logs record only method, path, status, bytes, duration, request ID, and remote address.

### Frontend flow

1. On load, a key is read from `sessionStorage` (`calculator.api-key`). A stored key means **no dialog and no mount-time network request**; no stored key opens the initial dialog automatically.
2. The dialog uses a password input (with show/hide), rejects empty/whitespace locally with no request, and sends the key to `GET /api/v1/ping` in `X-API-Key`.
3. Only HTTP `200` with the exact body `{"message":"pong"}` verifies the key: it is stored in `sessionStorage` and the dialog closes. `401`, `429`, `500`, network failures, and malformed `2xx` bodies keep the dialog open with specific guidance and never store the key.
4. **Update API key** opens a prefilled dialog; a failed replacement keeps the old stored key; **Restore current key** refills/clears errors without closing or requesting; submitting verifies the key before closing. **Cancel**, the close icon, Escape, or a backdrop click closes the update dialog without changing the stored key, expression, or sending a request; an in-flight verification is aborted and a late `pong` is ignored. The initial setup dialog has no cancel path and stays non-dismissible.
5. A calculation `401` clears the stored key, opens the dialog with an "API key rejected" error, preserves the typed expression, and does **not** auto-retry. Re-verifying allows resubmission.
6. The initial setup dialog is intentionally non-dismissible (no Cancel/close, Escape/backdrop ignored) and traps focus with an inert background; only successful verification closes it, so the app is never used without a verified key. The update dialog traps focus the same way but can be cancelled (Cancel, close icon, Escape, backdrop) without changing the stored key; focus returns to the Update API key trigger and the scroll lock/inert background are released. Its footer states "Changes are saved only after the API verifies the key. Cancel keeps the current key."; the initial footer states "This dialog closes only after the API verifies the key."
7. The key is sent explicitly on every protected request. It is never read from environment variables, never compiled into the bundle, never included in error messages, and never rendered as visible text outside the key field; the dialog masks it by default (the reveal toggle shows it only at the user's request), and it is held in that field while the dialog is open and in `sessionStorage` after verification (both readable via browser/devtools, as warned).
8. Theme preference (`calculator.theme`) is stored in `localStorage` and is the only localStorage entry; the key never goes to localStorage or cookies. The page applies stored/system theme before React mounts via a tiny inline script, and `useTheme` keeps it in sync.

### Browser exposure and production deployment

> **The frontend API key is exposed to browser users.** A shared API key entered in the UI and kept in `sessionStorage` can be read from devtools, browser storage, network traffic, or any script running on the page. It is visible to every user of the app and disappears only when the browser session ends. This design is suitable for a **demo/technical evaluation**, not for production security.

A production deployment should **not** distribute a shared API credential to browser users. Instead:

- Put the calculator API behind a **server-side proxy / backend-for-frontend (BFF)** that holds the upstream API credential server-side and authenticates/authorizes users with proper sessions, OAuth/OIDC, or per-user tokens; the browser talks to the proxy over TLS, and the proxy injects the upstream credential.
- Alternatively use another secure credential-management approach (per-user API keys issued and revocable by an identity service, workload identity, or a secrets manager accessed server-side).
- Enforce authentication and rate limiting at the server/edge (including throttling failed credential attempts), use HTTPS/TLS, and never ship a shared secret in a frontend bundle or `VITE_*` variable.

The current code keeps the key out of the bundle, env, logs, URLs, and server logs, and verifies it before storing — but that does not make a browser-held shared key secret. See [Known limitations](#16-known-limitations) and [Security notes](#security-notes).

### Secret storage in the live Cloud Run deployment

- The deployed key exists **only in Secret Manager**: secret `calculator-api-key`, user-managed replication in `europe-west1`, version `1`. It is not in this README, repository, Dockerfiles, Compose, frontend env/build args, images, bundle, or logs.
- The backend service injects it as `CALCULATOR_API_KEY` via `secretKeyRef` (`calculator-api-key:latest`). Only `calculator-backend-sa@blissful-epoch-495813-j7.iam.gserviceaccount.com` has `roles/secretmanager.secretAccessor` on the secret; the frontend service account has no secret access, and the frontend has no env vars.
- Retrieve it only when needed, out-of-band: `gcloud secrets versions access latest --secret=calculator-api-key --project=blissful-epoch-495813-j7`. Enter it in the deployed frontend's API key dialog. Users of the public frontend can read it from their browser/devtools — it is a **browser-exposed demo credential**, not a production secret; see [Browser exposure and production deployment](#browser-exposure-and-production-deployment).
- The deployed backend is publicly reachable over HTTPS and rejects `/api/v1/*` without the key (`401`), but any holder of the shared key can call it (within the per-instance rate limit). Failed-key attempts are not rate limited; add an edge/WAF/credential-management layer for production.

### Key rotation

- **Local/Compose:** update `CALCULATOR_API_KEY` in `backend/.env` or root `.env`, restart/recreate the backend, then use **Update API key** in the app.
- **Cloud Run:** add a new secret version and roll a new backend revision that reads `latest`, e.g. `gcloud secrets versions add calculator-api-key --data-file=- --project=blissful-epoch-495813-j7` (pipe a newly generated key) followed by `gcloud run services update calculator-backend --region=europe-west1 --update-secrets=CALCULATOR_API_KEY=calculator-api-key:latest`; then enter the new key in the UI. Old keys are rejected once the new revision serves traffic; clients holding them receive `401` and are prompted to re-enter the key. Do not put keys in scripts, source, or the README.

---

## 10. Rate limiting

### Implementation

Rate limiting is an in-memory **token bucket per direct client IP** (`internal/ratelimit`), applied to every `/api/v1/*` route after authentication:

- **Identity:** direct connection address (`r.RemoteAddr` host; IPv4 and IPv6 supported; port ignored). `X-Forwarded-For`/`X-Real-IP`/`Forwarded` are deliberately **not trusted** (client-controlled; trusting them would allow quota bypass). Behind a reverse proxy all clients appear to share the proxy's IP — apply per-client limiting at the proxy/edge or preserve the real peer address in the deployment topology.
- **Bucket:** capacity `RATE_LIMIT_REQUESTS` (default `60`), starting full (burst up to the limit). Refills lazily at `RATE_LIMIT_REQUESTS` tokens per `RATE_LIMIT_INTERVAL` (default `1m` → 60 requests/minute, 1 token/second). Each request consumes one token.
- **Headers:** every rate-limited response carries `X-RateLimit-Limit` (capacity) and `X-RateLimit-Remaining` (whole tokens left; `0` on denial). CORS exposes these headers plus `Retry-After` to allowed browser origins. (HTTP header names are case-insensitive; Go writes canonicalized names such as `X-Ratelimit-Limit` on the wire.)
- **Denial:** empty bucket → `429 Too Many Requests`, `Retry-After` (whole seconds, rounded up, minimum 1), and the standard envelope `{"error":{"code":"rate_limit_exceeded","message":"Rate limit exceeded. Try again later."}}`. The next handler is not called.
- **Ordering:** authentication → rate limiting → content-type/body/JSON validation → compile → cache → evaluate. Invalid/missing API keys return `401` with no `X-RateLimit-*` headers and consume no quota. Authenticated malformed/`415` requests still consume one token; an exhausted bucket returns `429` before the body is parsed, even for a cached expression. Cache hits consume quota like misses.
- **Concurrency and cleanup:** the limiter uses `sync.Mutex`; refill and cleanup use one clock read per `Allow` call. Buckets idle for at least one full interval are indistinguishable from fresh buckets and are pruned opportunistically during `Allow`, at most once per `min(interval, 1m)`; memory stays bounded by recently active clients within the sweep window. A backward clock jump adds no tokens and does not rewind timestamps. Tests cover concurrent requests/cleanup, IPv4/IPv6, same-IP/different-port sharing, per-IP isolation, exact burst boundaries, fractional refills, `Retry-After` rounding/overflow, and backward clocks.
- **Exemptions:** `/health` and allowed-origin CORS preflight (`OPTIONS` with `Access-Control-Request-Method`) are answered before auth/rate limiting and are not counted. Methods outside Chi's recognized set (e.g. `BREW`) are rejected with `405` before group middleware.
- **Scope/limits:** per process; resets on restart and is **not shared across instances**. `/api/v1/ping` and `/api/v1/calculate` share one bucket per IP. Failed API-key attempts are **not** rate limited because auth runs first — protect credential guessing at the edge (see [Known limitations](#16-known-limitations)). **On Cloud Run** the service can run up to 3 instances, each with its own in-memory bucket: an IP can effectively burst up to ~3× the per-instance limit if requests land on different instances, and buckets reset on cold starts/restarts; no Redis or shared limiter is used (by design).
- **Non-goals:** no distributed limiter/Redis, no `X-Forwarded-For` trust, no per-user/route weighting, no hard global bucket cap. For internet-facing deployments add an edge/gateway limiter.

### Configuration

| Variable | Default | Meaning |
| --- | --- | --- |
| `RATE_LIMIT_REQUESTS` | `60` | Bucket capacity (burst) and tokens refilled per interval; integer ≥ 1. |
| `RATE_LIMIT_INTERVAL` | `1m` | Refill interval as a Go duration (`1m`, `60s`, `500ms`); must be positive. |

Examples:

```dotenv
# 60 requests/minute, burst 60 (default)
RATE_LIMIT_REQUESTS=60
RATE_LIMIT_INTERVAL=1m

# 2 requests per 5 seconds, burst 2 (useful for manual/automated 429 tests)
RATE_LIMIT_REQUESTS=2
RATE_LIMIT_INTERVAL=5s
```

Compose passes `RATE_LIMIT_REQUESTS`/`RATE_LIMIT_INTERVAL` from root `.env` to the backend; the live Cloud Run backend has `RATE_LIMIT_REQUESTS=60` and `RATE_LIMIT_INTERVAL=1m` set at the service level. Invalid values fail startup with a clear configuration error. `GET /health` remains available while a client is limited. For manual testing, lower the limit and restart (`make dev-backend` or recreate the Compose backend) or update the Cloud Run service env and roll a revision. The `X-RateLimit-Remaining`/`Retry-After` headers show current state; see [Example curl requests and responses](#12-example-curl-requests-and-responses) for a verified `429`.

---

## 11. API endpoint documentation

Base URLs: **live Cloud Run backend** <https://calculator-backend-175230600837.europe-west1.run.app>; local dev/Docker default `http://localhost:8080` (`http://localhost:18080` in the overridden Compose verification). The same contract applies to both. All responses that carry a body are JSON (`Content-Type: application/json`, `X-Content-Type-Options: nosniff`); allowed-origin CORS preflights are `204` with an empty body. Header names are case-insensitive.

| Method | Path | Auth | Rate limited | Success response |
| --- | --- | --- | --- | --- |
| `GET` | `/health` | Public | No | `200 {"status":"ok"}` |
| `GET` | `/api/v1/ping` | `X-API-Key` | Yes | `200 {"message":"pong"}` |
| `POST` | `/api/v1/calculate` | `X-API-Key` | Yes | `200 {"expression":"...","result":16,"cached":false}` |

`GET /api/v1/ping` is a protected connectivity probe and the endpoint the frontend uses to verify a user-entered key: `200 {"message":"pong"}` means accepted, `401` missing/invalid, `429` rate limited. `POST /api/v1/calculate` evaluates an expression and serves a cached result for the same exact expression when available. There is no dedicated/public verification route and no public endpoint exposes the expected key.

### `GET /health`

Canonical public liveness probe; independent of auth, rate limiting, cache, and config beyond startup. Returns `200 {"status":"ok"}`. Used by Docker/Compose/Cloud Run checks (the backend Dockerfile, Compose, and deployment checks use `/health`).

**Legacy `/healthz` alias:** the router still serves `/health` and `/healthz` locally for backward compatibility, but **Cloud Run's front end intercepts the exact `/healthz` path before it reaches the container** — external `GET https://<backend>/healthz` returns Google's 404, while `/health` returns the app's `200 {"status":"ok"}` (and `/healthz/` reaches the app as a normal 404 route). Use `/health` on Cloud Run; `/healthz` remains available for local dev/Compose and existing local tests.

### `GET /api/v1/ping`

Requires `X-API-Key`; consumes one rate-limit token. Returns `200 {"message":"pong"}`. Missing/invalid key → `401`; exhausted bucket → `429`. The frontend treats only exact `{"message":"pong"}` as verification success.

### `POST /api/v1/calculate`

Request body (single JSON object, UTF-8, ≤ 16 KiB):

```json
{ "expression": "(5 + 3) * 2" }
```

Success response (`200 OK`):

```json
{ "expression": "(5 + 3) * 2", "result": 16, "cached": false }
```

Repeating the same expression within 5 minutes returns the same three keys with `"cached": true` and the stored result (no re-evaluation); the first request after expiry evaluates again and returns `"cached": false`. Errors use the error envelope and never include `cached`.

**Request rules:**

- Body must be a **single JSON object** with a string `expression` field. Unknown fields, trailing JSON values, and non-string values → `400 invalid_request`. Field matching follows Go's `encoding/json`: `expression` is matched case-insensitively and the last occurrence of a repeated key wins; prefer exact lowercase.
- Missing or `null` `expression` → `400 invalid_request`. Empty/whitespace-only expression → `400 invalid_expression`.
- `Content-Type: application/json` expected; explicitly different media type (e.g. `text/plain`) → `415 unsupported_media_type`; omitted `Content-Type` is tolerated and parsed as JSON; parameters such as `charset=utf-8` are allowed.
- Body limit **16 KiB**; larger bodies (including malformed oversized bodies, chunked/unknown-length bodies, or a declared `Content-Length`) → `413 payload_too_large`, checked before JSON decoding.
- Response echoes the decoded `expression` as submitted (whitespace preserved; JSON escapes decoded) and returns `result` as a `float64` JSON number normalized by `calculator.NormalizeResult`: non-integer values are rounded to 15 significant digits so binary noise such as `0.1 + 0.2` → `0.30000000000000004` becomes `0.3`; exact integers below `1e21` keep their digits (`9007199254740992`, `9007199254740994`, `1234567890123456`); integers at/above `1e21` use the 15-digit scientific approximation. `-0` is normalized to `0` on both cached and fresh results. `cached` is always present on success (`true` only on a cache hit).
- Expression errors (syntax, division by zero, domain, overflow) → `400` with a stable `error.code` and message including a 1-based character position where applicable. Calculation errors are always `400`; `500` means an unexpected server bug.
- Methods: `POST` only for `/api/v1/calculate`; wrong standard methods (`GET`, `PUT`, `DELETE`, `HEAD`, `OPTIONS`, …) return `405 method_not_allowed` with `Allow` (and go through auth/rate limiting first). Methods outside Chi's recognized set (e.g. custom `BREW`) are rejected by Chi with `405` before group middleware (no auth/rate limit; `Allow` when the path is known).

### Expression language

The grammar (highest precedence first):

```text
primary    := NUMBER | "(" expression ")" | "sqrt" "(" expression ")"
postfix    := primary ("%")*
power      := postfix ("^" unary)?
unary      := "-" unary | power
term       := unary (("*" | "/") unary)*
expression := term (("+" | "-") term)*
```

| Precedence | Operators | Associativity / notes |
| --- | --- | --- |
| 1 (highest) | `( ... )`, `sqrt( ... )` | Grouping / function call |
| 2 | `%` | Postfix; chains left to right (`50%%` = `0.005`) |
| 3 | `^` | **Right-associative**: `2 ^ 3 ^ 2` = `2 ^ (3 ^ 2)` = `512` |
| 4 | unary `-` | Binds **looser** than `^`: `-2 ^ 2` = `-(2 ^ 2)` = `-4`; chaining allowed (`--5` = `5`) |
| 5 | `*`, `/` | Left-associative: `8 / 4 / 2` = `(8 / 4) / 2` = `1` |
| 6 (lowest) | `+`, `-` | Left-associative: `10 - 3 - 2` = `(10 - 3) - 2` = `5` |

Supported operations: addition, subtraction, multiplication, division, exponentiation (right-associative; negative exponents allowed), `sqrt(a)` (parentheses required; negative → `domain_error`), and postfix `a%` (divides operand by 100).

| Expression | Result | Demonstrates |
| --- | --- | --- |
| `(5 + 3) * (10 - 2) / 4` | `16` | Parentheses and precedence |
| `2 + 3 * (4 - 1) ^ 2` | `29` | Nested precedence |
| `2 ^ 3 ^ 2` | `512` | Right-associative exponentiation |
| `2 * 3 ^ 2` | `18` | Exponentiation before multiplication |
| `-2 ^ 2` | `-4` | Unary minus binds after `^` |
| `(-2) ^ 2` | `4` | Parenthesized negative base |
| `2 ^ -3` | `0.125` | Negative exponent |
| `sqrt(16 + 9)` | `5` | Square root of an expression |
| `200 * 10%` | `20` | Percentage as a factor |
| `50%` | `0.5` | Postfix percent divides by 100 |
| `50%%` | `0.005` | Chained postfix percent |
| `5 + 50%` | `5.5` | Percent is `/100`, not "percent of left operand" |
| `10 - 3 - 2` | `5` | Left-associative subtraction |
| `8 / 4 / 2` | `1` | Left-associative division |
| `--5` | `5` | Chained unary minus |
| `.5 + .5` | `1` | Leading decimal point |
| `5.` | `5` | Trailing decimal point |
| `0.1 + 0.2` | `0.3` | Non-integer rounded to 15 significant digits (removes float64 noise) |
| `9007199254740992` | `9007199254740992` | Exact `2^53`; integer digits preserved |
| `9007199254740991 + 1` | `9007199254740992` | Largest consecutive safe integer + 1 = exact `2^53` |
| `9007199254740992 + 1` | `400 inexact_result` | `2^53+1` is not representable; explicit error, not a rounded integer |
| `9007199254740992 + 2` | `9007199254740994` | Representable exact integer above `2^53`; returned exactly |
| `9007199254740992 + 3` | `400 inexact_result` | `2^53+3` is not representable |
| `9007199254740993` | `400 inexact_result` | Integer literal not exactly representable |
| `1234567890123456` | `1234567890123456` | 16-digit exact integer preserved (not rounded to 15 digits) |
| `10000000000000000 * 10000000000000000` | `1e+32` | At/above `1e21`: existing scientific float64 approximation |

Semantics and limits:

- **Numbers** are plain decimal literals (`42`, `3.14`, `.5`, `5.`). Scientific notation (`1e3`), thousands separators, and hex are rejected. A literal above the finite `float64` range (including the halfway tie at the top) returns `numeric_overflow`; extremely small subnormal literals underflow to `0` per IEEE 754. Integer-valued literals below `1e21` must be exact: `9007199254740992` and `9007199254740993.0`-style forms are checked against the parsed float's exact integer value, and non-representable literals like `9007199254740993` return `inexact_result`. Literals at/above `1e21` (for example the `MaxFloat64` literal and 308 nines) keep the existing large-float rounding behavior, so `MaxFloat64 + 1` still rounds to finite `MaxFloat64` while `MaxFloat64 * 2` overflows.
- **Exact integer contract.** Every integer with `|n| <= 2^53` (`9007199254740991`) is exact, and `9007199254740992` (`2^53`) is exact too. Some larger integers are also representable and returned exactly (`2^53+2`, `2^53*2`); any integer `+`, `-`, `*`, `/`, or `%` result below `1e21` that is not exactly representable returns `400 inexact_result` rather than a silently rounded integer. Non-integer division/percent, `^`, and `sqrt` remain float64 approximations (`1/3`, `sqrt(2)`, `2^100`). At or above `1e21` the calculator keeps the existing scientific float64 approximation behavior (`2^100`, `10^308`, `10000000000000000 * 10000000000000000`).
- **Whitespace** (spaces, tabs, newlines, Unicode whitespace) is ignored between tokens; the response echoes it unchanged.
- **Unary minus only.** Unary plus is unsupported (`+5`, `2++3` invalid; `2+-3` and `2--3` valid). Chained unary minus allowed.
- **No implicit multiplication** (`2(3)`, `2sqrt(9)` invalid; write `2 * (3)`).
- **`%` is percentage, not modulo.** `5 % 2` is invalid; `5 + 50%` = `5.5`, `200 * 10%` = `20`.
- **`sqrt` is the only function**, case-sensitive, parentheses required (`sqrt 9`, `SQRT(9)`, `sin(1)` invalid).
- **Exponentiation edge cases:** `0 ^ 0` = `1`; `0` to a negative power → `division_by_zero`; negative bases require an integer-valued `float64` exponent (`(-2)^3` = `-8`); non-integer exponents on negative bases (`(-2)^0.5`, `(-8)^(1/3)`) → `domain_error`.
**Precision and tolerance contract for decimals, division, roots, and exponents.** The suites `internal/calculator/decimal_precision_test.go` and `TestCalculateDecimalPrecisionContract` in `internal/httpapi/calculate_test.go` split results into exact decimal assertions and tolerance-based assertions:

- **Exact decimal results** are asserted as exact normalized strings: decimal addition/subtraction/multiplication (`0.1+0.2` → `0.3`, `0.1+0.7` → `0.8`, `0.3+0.6` → `0.9`, `1.1+2.2` → `3.3`, `1.005+2.005` → `3.01`, `0.1-0.3` → `-0.2`, `0.1*0.2` → `0.02`, `1.1*1.1` → `1.21`); terminating division (`1/8` → `0.125`, `7/2` → `3.5`, `1/100` → `0.01`, `3/8` → `0.375`); and perfect-square/integer-valued roots and powers (`sqrt(0.25)` → `0.5`, `sqrt(16)` → `4`, `4^0.5` → `2`, `9^0.5` → `3`, `2^3` → `8`, `2^-3` → `0.125`, `1.5^2` → `2.25`, `sqrt(2)^2` → `2`, `sqrt(2)*sqrt(2)` → `2`). Each engine test also compares the result against the exact rational value.
- **Non-terminating, irrational, and non-integer exponent results** are normalized to 15 significant digits and must be within a **defined relative tolerance of `1e-14`** of a high-precision `big.Rat`/`big.Float` reference (`1e-14` absolute when the reference is zero). Rounding to 15 significant digits alone bounds relative error at about `5e-15`; the extra headroom covers one-ulp operation/reference differences. Examples: `1/3` → `0.333333333333333`, `2/3` → `0.666666666666667`, `1/7` → `0.142857142857143`, `22/7` → `3.14285714285714`, `sqrt(2)` → `1.4142135623731`, `sqrt(3)` → `1.73205080756888`, `2^0.5` → `1.4142135623731`, `2^-0.5` → `0.707106781186547`, `sqrt(0.5)` → `0.707106781186548`, `2^0.1` → `1.07177346253629`, `10^0.1` → `1.25892541179417`, `2^(1/3)` → `1.25992104989487`, `2^1.5` → `2.82842712474619`, `3^2.5` → `15.5884572681199`, `2^100` → `1.26765060022823e+30`, `10^308` → `1e+308`.
- **Consistency tests** check equivalent forms within the same `1e-14` tolerance rather than requiring identical strings: `sqrt(2)` vs `2^0.5`, `sqrt(10)` vs `10^0.5`, `sqrt(0.5)` vs `2^-0.5`/`0.5^0.5`, `2^1.5` vs `2*sqrt(2)`, `3^2.5` vs `9*sqrt(3)`, `2^(1/2)` vs `sqrt(2)`, `sqrt(2)^2` vs `2`, `1/3*3` vs `1`, and `0.1+0.2` vs `0.3`. `2^-0.5` and `sqrt(0.5)` differ by one unit in the 15th digit (`…547` vs `…548`) because `math.Pow` and `math.Sqrt` differ by one float64 ulp; both are within tolerance and each result is deterministic.
- **Practical bound:** a live sweep measured a worst relative error of `3.5e-15` across the tolerance cases (`sqrt(2)`), inside the `1e-14` contract. Tests do not compare approximate results to a loose `1e-9` tolerance; the legacy `1e-9` assertions remain only in broad pre-existing arithmetic tables, while the contract tests use exact strings or `1e-14`.

- **No `NaN`/infinity is returned.** Division by zero → `division_by_zero`; negative sqrt/non-real power → `domain_error`; overflow (`10 ^ 309`, `10 ^ 308 * 10`, `Max*2`) → `numeric_overflow`; non-representable integer results/literals below `1e21` → `inexact_result`. Results use `float64`; non-integers and values at/above `1e21` are rounded to 15 significant digits at the API layer to hide binary noise, while exact integers below `1e21` keep every digit. There is no arbitrary-precision arithmetic or other rounding control.
- **Not supported (by design):** other functions/constants, factorials, modulo, implicit multiplication, unary plus, scientific notation, arbitrary-precision arithmetic.
- **Browser-side syntax check:** the frontend mirrors tokenizer/parser rules (whitespace, identifiers, decimals, precedence, positions, messages) to block malformed input before a request; it never evaluates. Well-formed expressions that fail mathematically still reach the Go engine, which validates independently.

### Caching

Successful calculation results are cached **in process memory** for **5 minutes** (fixed `resultcache.DefaultTTL`; no environment variable, Redis, database, or external cache library). Each server process has its own cache, lost on restart and not shared across instances.

- **Key:** the exact decoded expression string — no whitespace, case, or formatting normalization. `"2 + 2"`, `"2+2"`, and `" 2 + 2 "` are independent entries; a hit echoes the current request expression. No single-flight: concurrent cold requests for the same expression may all evaluate and report `cached:false`; completed results are shared with later requests.
- **What is stored:** only successful results (a finite `float64`, normalized by `NormalizeResult`, returned after evaluating a syntactically valid expression). Invalid JSON/requests, syntax/lexical errors (including literal overflow and inexact integer literals), division by zero, domain errors, evaluation overflow, and `inexact_result` are **never cached**; repeating them repeats the error and never returns a cached success. The cache stores only the expression key and result number — no API keys, headers, client IPs, or logs.
- **TTL and expiration:** an entry is valid while `now < storedAt + 5m` and expired at exactly `now >= storedAt + 5m`; expired entries are treated as misses. Hits **do not** refresh the TTL. A new successful evaluation after expiry stores a fresh 5-minute entry. A hit returns `"cached": true`; a miss evaluates and returns `"cached": false`.
- **Ordering:** authenticate → rate limit → content-type/body/JSON validation → syntax compile/validate → cache lookup → (hit return) → evaluate → store success → respond. Even a cached expression still requires a valid key, consumes rate-limit quota (`429` when exhausted), and fails `400` if syntactically invalid. Caching only skips evaluation for valid, already-cached expressions.
- **Cleanup and memory:** lazy and unsupervised — no background goroutine and no `Close`. Reading an expired entry deletes it and returns a miss. A full sweep deletes all expired entries on writes (`Set`) and on cache misses/expired lookups, at most once per `min(TTL, 1m)` (once a minute at default TTL); valid hits never sweep and unexpired entries are never evicted. An idle cache or all-hit workload may retain expired entries until the next write, miss, or expired lookup; there is **no hard entry cap or LRU eviction**. Memory is bounded by aggregate write volume over `TTL + sweep lag`; per-IP limits bound each client's write rate, but the cache is shared across clients and many IPs or a raised limit can retain more entries. Restart clears everything.
- **Concurrency:** `sync.RWMutex`; valid hits take only the read lock and return without mutating; writes, misses, expired deletions, and sweeps take the write lock. A miss releases the read lock before taking the write lock; each operation reads the injectable clock once. Expiry/cleanup is tested deterministically with a fake clock, not real waits.
- **Cloud Run:** the cache is **instance-local** (up to 3 instances), not shared across instances or persisted. A request routed to a different/new instance may report `cached:false` and re-evaluate; cold starts and restarts clear entries. This is intentional — the existing in-memory cache is retained with no Redis/database; a multi-instance deployment cannot expect globally consistent hits.

### Error format

Every error uses one envelope:

```json
{ "error": { "code": "invalid_expression", "message": "Unexpected token '*' at position 5" } }
```

| Status | `error.code` | Meaning |
| --- | --- | --- |
| `400` | `invalid_request` | Malformed JSON, missing/`null`/non-string `expression`, unknown fields, or trailing JSON. |
| `400` | `invalid_expression` | Lexical or syntax error: empty expression, invalid character, bad number, mismatched/missing parentheses, invalid operator sequence, incomplete expression, unknown function. |
| `400` | `division_by_zero` | Division by zero, or zero raised to a negative power. |
| `400` | `domain_error` | `sqrt` of a negative number, negative base without integer exponent, or other non-real result. |
| `400` | `numeric_overflow` | Numeric literal too large for `float64`, or a result overflowing to `±Inf`. |
| `400` | `inexact_result` | Integer literal or integer `+`/`-`/`*`/`/`/`%` result below `1e21` that is not exactly representable in `float64` (e.g. `9007199254740992+1`, `9007199254740993`). Exact integers are returned; non-representable ones error instead of rounding. |
| `401` | `unauthorized` | Missing or invalid `X-API-Key`; no rate-limit headers, no quota consumed. |
| `404` | `not_found` | No route matches the path. |
| `405` | `method_not_allowed` | Path exists, method does not; known paths include `Allow` (e.g. `GET` for ping, `POST` for calculate). |
| `413` | `payload_too_large` | Request body exceeds 16 KiB. |
| `415` | `unsupported_media_type` | Explicit `Content-Type` other than `application/json`. |
| `429` | `rate_limit_exceeded` | Client IP bucket empty; see `Retry-After` and `X-RateLimit-*`. |
| `500` | `internal_error` | Unexpected server error; details logged, never returned. |

Error messages include a 1-based character position when tied to a token/operator (e.g. `Division by zero at position 3`); whitespace-only input reports `Expression is empty`. `inexact_result` points at the integer literal or at the first operator whose exact integer result is not representable. No `eval` or code execution occurs in parsing. Unknown paths/wrong standard methods under `/api/v1` run auth and rate limiting first (so an unauthenticated unknown `/api/v1` path → `401`, and an exhausted client → `429` before `404`/`405`/`400`). Extension methods (`BREW`) bypass group middleware via Chi and return `405` (see endpoint rules).

### CORS

The API allows browser requests from origins listed in `CORS_ALLOWED_ORIGINS` (exact match; `*` wildcard supported for local experimentation only — **not used in the live deployment**). The live Cloud Run backend allows exactly the two frontend Cloud Run origins: `https://calculator-frontend-175230600837.europe-west1.run.app` and `https://calculator-frontend-gisfaa23na-ew.a.run.app`. Preflight (`OPTIONS` with allowed `Origin` and `Access-Control-Request-Method`) is answered before auth/rate limiting **without requiring an API key** with `204` and:

- `Access-Control-Allow-Origin`: request origin
- `Access-Control-Allow-Methods`: `GET, POST, OPTIONS`
- `Access-Control-Allow-Headers`: `Content-Type, X-API-Key`
- `Access-Control-Max-Age`: `600`
- `Vary: Origin`

Allowed actual responses (including errors `400`, `401`, `413`, `415`, `429`, `500`) also carry `Access-Control-Allow-Origin`, `Vary: Origin`, and `Access-Control-Expose-Headers: Retry-After, X-RateLimit-Limit, X-RateLimit-Remaining, X-Request-Id` (so the browser can read `Retry-After` on `429`). Disallowed origins receive no CORS headers. Compose defaults to the frontend origin `http://localhost:3000`; local dev defaults to `http://localhost:5173`.

---

## 12. Example curl requests and responses

> Replace `<your-generated-key>` with the key from the API key dialog/Secret Manager for the deployment, or your local key for local dev. Never commit real keys or paste them into shared logs. Responses below were captured against a freshly started local backend; `Date`, `X-Request-Id`, and exact rate-limit remaining values vary per request/run. The capture run used `RATE_LIMIT_REQUESTS=10` and `RATE_LIMIT_INTERVAL=1m` so the examples fit in one bucket — with the default 60/minute, `X-RateLimit-Limit` is `60` and remaining starts at `59`. Response header names are case-insensitive (`X-Ratelimit-*` is Go's canonical wire spelling of `X-RateLimit-*`). The **live Cloud Run backend** has the identical contract at `https://calculator-backend-175230600837.europe-west1.run.app` (use `https://calculator-frontend-175230600837.europe-west1.run.app` as the `Origin` for preflight tests); `/health` is the health path on Cloud Run (`/healthz` is edge-intercepted there).

```bash
export API_BASE='http://localhost:8080'        # local dev; or https://calculator-backend-175230600837.europe-west1.run.app (Cloud Run)
export API_KEY='<your-generated-key>'
```

### Health check (public, no key)

```bash
curl -i "$API_BASE/health"
```

```http
HTTP/1.1 200 OK
Content-Type: application/json
X-Content-Type-Options: nosniff
X-Request-Id: <generated>
...
{"status":"ok"}
```

### Ping with a valid API key

```bash
curl -i -H "X-API-Key: $API_KEY" "$API_BASE/api/v1/ping"
```

```http
HTTP/1.1 200 OK
Content-Type: application/json
X-Content-Type-Options: nosniff
X-Ratelimit-Limit: 10
X-Ratelimit-Remaining: 9
...
{"message":"pong"}
```

### Missing or invalid API key → 401

```bash
curl -i "$API_BASE/api/v1/ping"
curl -i -H 'X-API-Key: wrong-key' "$API_BASE/api/v1/ping"
```

Both return the identical response with **no** `X-RateLimit-*` headers and no quota consumed:

```http
HTTP/1.1 401 Unauthorized
Content-Type: application/json
X-Content-Type-Options: nosniff
...
{"error":{"code":"unauthorized","message":"Missing or invalid API key"}}
```

### Calculate: first request (cache miss), then identical request (cache hit)

```bash
curl -i -X POST "$API_BASE/api/v1/calculate" \
  -H 'Content-Type: application/json' \
  -H "X-API-Key: $API_KEY" \
  -d '{"expression":"(5 + 3) * 2"}'
```

```http
HTTP/1.1 200 OK
Content-Type: application/json
X-Content-Type-Options: nosniff
X-Ratelimit-Limit: 10
X-Ratelimit-Remaining: 8
...
{"expression":"(5 + 3) * 2","result":16,"cached":false}
```

Repeating the same command within 5 minutes:

```http
HTTP/1.1 200 OK
Content-Type: application/json
...
{"expression":"(5 + 3) * 2","result":16,"cached":true}
```

### Expression error: division by zero → 400

```bash
curl -i -X POST "$API_BASE/api/v1/calculate" \
  -H 'Content-Type: application/json' \
  -H "X-API-Key: $API_KEY" \
  -d '{"expression":"1 / 0"}'
```

```http
HTTP/1.1 400 Bad Request
Content-Type: application/json
...
{"error":{"code":"division_by_zero","message":"Division by zero at position 3"}}
```

### Syntax error → 400

```bash
curl -i -X POST "$API_BASE/api/v1/calculate" \
  -H 'Content-Type: application/json' \
  -H "X-API-Key: $API_KEY" \
  -d '{"expression":"2 + * 3"}'
```

```http
HTTP/1.1 400 Bad Request
Content-Type: application/json
...
{"error":{"code":"invalid_expression","message":"Unexpected token '*' at position 5"}}
```

### Malformed JSON → 400

```bash
curl -i -X POST "$API_BASE/api/v1/calculate" \
  -H 'Content-Type: application/json' \
  -H "X-API-Key: $API_KEY" \
  -d '{"expression":'
```

```http
HTTP/1.1 400 Bad Request
Content-Type: application/json
...
{"error":{"code":"invalid_request","message":"Request body must be a single JSON object with a string \"expression\" field"}}
```

### Wrong content type → 415

```bash
curl -i -X POST "$API_BASE/api/v1/calculate" \
  -H 'Content-Type: text/plain' \
  -H "X-API-Key: $API_KEY" \
  -d '{"expression":"2 + 2"}'
```

```http
HTTP/1.1 415 Unsupported Media Type
Content-Type: application/json
...
{"error":{"code":"unsupported_media_type","message":"Content-Type must be application/json"}}
```

### Rate limit exceeded → 429

With a low-limit backend (`RATE_LIMIT_REQUESTS=1`, `RATE_LIMIT_INTERVAL=10s`), the first calculation returns `200`, the next request immediately returns:

```http
HTTP/1.1 429 Too Many Requests
Content-Type: application/json
Retry-After: 10
X-Content-Type-Options: nosniff
X-Ratelimit-Limit: 1
X-Ratelimit-Remaining: 0
...
{"error":{"code":"rate_limit_exceeded","message":"Rate limit exceeded. Try again later."}}
```

(With the default 60/minute, `Retry-After` depends on elapsed refill time.)

### CORS preflight → 204

```bash
curl -i -X OPTIONS "$API_BASE/api/v1/calculate" \
  -H 'Origin: http://localhost:5173' \
  -H 'Access-Control-Request-Method: POST' \
  -H 'Access-Control-Request-Headers: content-type,x-api-key'
```

```http
HTTP/1.1 204 No Content
Access-Control-Allow-Headers: Content-Type, X-API-Key
Access-Control-Allow-Methods: GET, POST, OPTIONS
Access-Control-Allow-Origin: http://localhost:5173
Access-Control-Max-Age: 600
Vary: Origin
...
```

For Compose defaults, use `Origin: http://localhost:3000`; for the live Cloud Run deployment, use `Origin: https://calculator-frontend-175230600837.europe-west1.run.app` (or its Cloud Run alias) — both are configured. Actual allowed responses (including `200`, `400`, `401`, `429`) carry `Access-Control-Allow-Origin` plus `Access-Control-Expose-Headers`. Preflight requires no API key; disallowed origins receive no CORS headers.

---

## 13. How to run backend and frontend tests

Run everything (Go tests + Vitest + frontend typecheck):

```bash
make test
```

Individual commands:

Run each command from the repository root:

```bash
# Backend
(cd backend && go test ./...)                      # all Go tests
(cd backend && go test -race ./...)                # race detector
(cd backend && go test -shuffle=on ./...)          # randomized order
(cd backend && go test -cover ./...)               # statement coverage per package
(cd backend && go test ./internal/calculator/...)  # engine only
(cd backend && go test -fuzz=FuzzEvaluate ./internal/calculator)        # optional extended engine fuzz
(cd backend && go test -fuzz=FuzzCalculateHandler ./internal/httpapi)   # optional extended handler fuzz

# Frontend
(cd frontend && npm test)                          # Vitest (525 tests, mocked fetch)
(cd frontend && npm run test:coverage)             # Vitest + V8 coverage -> docs/coverage/frontend/
make coverage                                      # both coverage reports -> docs/coverage/ (see section 14)
(cd frontend && npm test -- --sequence.shuffle --sequence.seed=16)      # shuffled order
(cd frontend && npm run typecheck)                 # tsc -b
```

Make targets:

```bash
make test-backend          # go test ./...
make test-backend-race     # go test -race ./...
make test-backend-shuffle  # go test -shuffle=on ./...
make test-frontend         # npm test
make typecheck             # tsc -b
make test                  # Go tests + Vitest + tsc -b
```

Notes:

- **No external services are needed** for tests: backend tests use `httptest`, fake clocks, and ephemeral loopback listeners; frontend tests mock `fetch` and never contact a real backend. Docker is not required to run the test suites.
- Backend tests use Go's standard `testing` package and `testing.F`; test files live beside the packages (`*_test.go`) plus `cmd/server/server_test.go`. Fuzz seed corpora run under normal `go test`; extended fuzzing is optional.
- Frontend tests live in `App.test.tsx` and `src/{services,lib}/*.test.ts`; they use Vitest + React Testing Library + jest-dom + jsdom with strict `mockBackend`/`fetchMock` helpers that reject unexpected requests. Silent-validation tests cover typing/keypad/Backspace/Clear, empty and whitespace blocking, overflow literals, caret stability, Enter no-ops, API-key updates, backend `invalid_expression` suppression, and visible backend semantic errors; shuffled runs (seeds 1, 16, 43, 60) pass after the change.
- For deterministic runs after changes, run `make test-backend-race`, a few `go test -shuffle=on` seeds, and several frontend shuffle seeds (e.g. `--sequence.seed=16`, `43`, `1`).
- Fresh-clone checks were performed at deployment time (`make install`, `make test` — Go + 523 Vitest at that time + typecheck, `make test-backend-race`, `make test-backend-shuffle`, `make build`, empty-key startup refusal, and Compose build/run). After the live-validation update, the full local suite (Go + **532** Vitest at that time + typecheck), build, and shuffled frontend seeds (1, 16, 43, 60) passed; the current suite is Go **209** test functions + 2 fuzz and **525** frontend tests; see [Run with Docker Compose](#run-with-docker-compose) and [Deployed on Google Cloud Run](#deployed-on-google-cloud-run) for the verification records.
- Docker/Cloud Run builds and live probes were run after the test suites; they do not change the test suites or counts above. Live Cloud Run verification used temporary scripts and the deployed services, not a committed E2E suite. The design, theme, layout, and responsive checks were likewise temporary headless-browser probes; live screenshots are checked in under `docs/screenshots/`.
- `go test -fuzz` may write corpus artifacts under `testdata/fuzz`; none are committed.

---

## 14. Test coverage information

### Summary

| Area | Tests | Coverage / evidence |
| --- | --- | --- |
| **Backend (Go)** | **25 test files; 209 test functions + 2 fuzz targets** | **98.6% of statements overall**. `auth`, `config`, `httpjson`, `ratelimit`, `resultcache`, **`httpapi` = 100%**; `calculator` 98.8%; `cmd/server` 84.6% (process/lifecycle paths covered by tests + live smoke). |
| **Frontend (Vitest/RTL)** | **525 tests** in 5 files: App 112, API service 104, error mapping 42, expression validator 256, API key storage 11 | **96.61% statements** (686/710), **91.40% branches** (489/535), **100% functions** (137/137), **97.22% lines** (665/684) across 18 measured source files (Vitest V8 coverage; `src/main.tsx` bootstrap, tests, setup, and type declarations excluded). Reports: [`docs/coverage/frontend/`](docs/coverage/frontend/index.html). |
| **Stability** | `-race`, `-shuffle`, repeated runs, fuzz | `go test -race`, shuffled seeds, repeated stress, fuzz targets (`FuzzEvaluate`, `FuzzCalculateHandler`), 110/110 frontend shuffled runs (seeds 1–100 + 16/43 ×5), fresh-clone verification. |
| **Live verification** | Temporary review/deployment probes (not committed CI) | 80/80 real-browser E2E (local backend), 5/5 live rate-limit UI (**429** hint/chips/key retention/retry), Docker Compose stack 10/10 browser + API/image/log checks; **live Cloud Run**: health, auth (401/200), calculate miss→hit, CORS preflight without key + actual/disallowed origins, 10/10 initial browser checks + **19/19 live-validation browser checks** + **14/14 earlier design/mobile browser checks** (superseded by the current redesign) + **7/7 precision browser checks** (2^53 error/exact results) + decimal contract probes (30/30 exact, 22/22 tolerance ≤1e-14, 11/11 consistency, 11/11 pinned strings; 429/Retry-After exercised) + **16/16 update-dialog cancellation browser checks** (Cancel/close/Escape/backdrop, focus return, key preserved, 390px) + **37/37 calculator-only redesign checks** (tokens/layout/targets/contrast at 1440/768/390/320 in light+dark, validation, error annotation, keypad, auto-scale, theme persistence, modal fit/cancel, no old chrome) + **20/20 silent-validation checks** (invalid typing only disables `=`, no warning/aria/caret jump, Enter/empty/whitespace/overflow no-ops, backend semantic error annotation, modal flow) + **25/25 responsive-tier checks** (304/344/400px panels, 57/66/76px keys, type/auto-scale, fit at 1440×1000/900, 1366×768, 1024×900/768, 768×900/768, 640×720, 390×844, 320×568, dark tokens, 320px dialogs) + **11/11 dark-background checks** (mint ↔ `#14321E` canvas and theme-color, green ambient, `#414141` panel, four widths, 320 dialog, persistence/reload, light restore), bundle/key and image/log/IAM inspection; reviewer independent: 100/100 shuffled seeds, 23/23 live API probes, 15/15 browser checks, mixed-concurrency/ordering/500 probes, fuzz runs. |

Committed reports: [`docs/coverage/README.md`](docs/coverage/README.md) is the summary/scope note; browse [`docs/coverage/backend/index.html`](docs/coverage/backend/index.html) and [`docs/coverage/frontend/index.html`](docs/coverage/frontend/index.html). Frontend totals live in [`docs/coverage/frontend/coverage-summary.json`](docs/coverage/frontend/coverage-summary.json) / [`lcov.info`](docs/coverage/frontend/lcov.info); text tables are in each report's `coverage.txt`. Reports are snapshots generated 2026-12-25; regenerate after test/source changes. GitHub displays HTML as source, so clone the repo and open the HTML files in a browser for the interactive views.

Coverage commands:

```bash
make coverage                    # both reports -> docs/coverage/ (backend HTML/text; frontend HTML/text/JSON/LCOV)
make coverage-backend            # Go: uncached -coverprofile, -func, -html
make coverage-frontend           # Vitest + @vitest/coverage-v8
# direct:
cd backend && go test -count=1 -coverprofile=cover.out ./... && go tool cover -func=cover.out
cd frontend && npm run test:coverage
# or per package: cd backend && go test -cover ./...
```

**Frontend coverage scope and gaps:** V8 reports statements/branches/functions/lines for `src/**/*.{ts,tsx}`; excluded are `src/main.tsx` (React bootstrap), `src/test/**`, `**/*.test.*`, and `src/vite-env.d.ts`; CSS/fonts/assets are not measured. `App.tsx` is 100%, components 96.45% stmts / 90.41% branches, hooks 98.19% / 87.27%, lib 94.75% / 90%, services 100% / 98.7%; all 137 functions are covered. Lowest-covered files: `expressionValidator.ts` (92.98% stmts / 85.71% branches), `useApiKey.ts` (93.33% / 70%), `ApiKeyModal.tsx` (94.73% / 91.42%), `ExpressionInput.tsx` (96% / 82.14%), `Calculator.tsx` (97.18% / 86.95%), `ErrorPanel.tsx` (100% stmts / 66.66% branches). Remaining gaps are defensive UI branches (modal focus/cleanup/refocus fallbacks, initial/replacement modal-state edges, validator defensive branches, touch/pointer/overflow handling, jsdom fallbacks for the responsive expression-height bounds, warning/info error tones, theme storage failure, storage-failure handling). Responsive tiers are CSS media queries, verified in a real browser rather than unit coverage. Local syntax/empty validation is silent and its former error-copy helpers are gone from `errors.ts`. No coverage threshold or CI gate is configured; the reports are informational, and the behavioural/live verification records remain the primary evidence. Per-file details are in [`docs/coverage/frontend/coverage.txt`](docs/coverage/frontend/coverage.txt) and the HTML report.

**Uncovered Go code (intentional, not padded):** defensive tokenizer branches unreachable for scanner-validated text, AST marker methods (never called), `cmd/server` `main`/real OS-signal/`serve` external-close/10s-timeout edges covered by lifecycle seams + live smoke, and the non-engine `500` helper is tested directly (`httpapi` 100%). No production seams or abstractions were added just to raise coverage. Frontend coverage is measured with the dev-only `@vitest/coverage-v8` provider (see the frontend scope note above); tests are also audited branch-by-branch and exercised in a real browser where jsdom cannot cover layout/focus/pointer behavior.

### What is covered

**Backend — expression engine** (Go stdlib `testing` + `FuzzEvaluate`):

- Tokenizer: numbers/decimals, operators, parentheses, `%`, `sqrt`, Go whitespace, positions; invalid characters/numbers, invalid UTF-8/NUL/non-ASCII digits, huge/16,000-digit literals, exact `float64` boundaries (literal rounding to `MaxFloat64` accepted; halfway tie/above → `numeric_overflow`), and exact-integer literal checks below `1e21` (`9007199254740993` → `inexact_result`; exact `100000000000000016384` accepted via `big.Int` comparison even though its shortest round-trip decimal differs).
- Parser: AST shapes proving precedence/associativity (`1 + 2 * 3`, `2 ^ 3 ^ 2`, `-2 ^ 2`, `10 - 3 - 2`, `8 / 4 / 2`, `50%`, `sqrt(9)`), syntax errors, incomplete expressions, mismatched parentheses, positions; no evaluation in parser tests.
- Evaluator/`Evaluate`: all supported operations, nested parentheses, precedence, associativity, unary minus, decimals, whitespace, `sqrt`, percentages (chains, `%` vs `^`, `(1/0)%` error propagation), negative bases, combined expressions, negative zero; division by zero, negative sqrt, non-real powers, `0 ^ -1`, huge literals, overflow, empty/incomplete/invalid input, unsupported syntax; exact `MaxFloat64` boundaries (`Max+1` finite; `Max*2`, `Max*1.5`, `Max/0.5`, `Max+Max`, `Max^2` overflow at operator position; `Max*1`, `Max/2`, `sqrt(Max)` finite); near-body-limit deep nesting (8,000 parens, 16,000 unary minuses, 1,000 nested `sqrt`, 8,000 terms, 400 `%`); defensive foreign AST handling.
- `Compile` / `(*Compiled).Evaluate`: syntax/lexical errors fail at compile time; semantic errors deferred to `Evaluate`; nil/zero compiled values fail closed; compiled expressions reusable and concurrent-safe; `Compile`+`Evaluate` and `Evaluate` wrapper match prior behavior on results, errors, positions, and `-0` normalization (309-expression baseline differential: 0 mismatches).
- `FuzzEvaluate`: seed corpus runs under `go test`; arbitrary input must never panic, every error must be `*calculator.Error`, every success finite. Optional extended fuzz run verified (~1.5M execs in 5s).

**Backend — HTTP layer, auth, rate limiting, cache, concurrency**:

- Config: defaults, custom values, invalid ports/rate values, legacy env ignored, CORS parsing; no secret in errors.
- Auth: missing/empty/wrong/prefix/suffix/case-wrong keys, header-name casing, duplicate `X-API-Key` first-wins, padded/embedded spaces, 4096-byte exact keys, off-by-one/8192-byte wrong keys, empty configured key fail-closed, identical `401` with no quota, key never logged/exposed (responses, headers, CORS preflight, panic/500 paths, logs, query-only keys), no public verification endpoint, health public.
- Decimal/division/root/exponent precision contract (`internal/calculator/decimal_precision_test.go`, `TestCalculateDecimalPrecisionContract`): exact normalized decimal strings for terminating decimal arithmetic (`0.1+0.2`, `0.1*0.2`, `1/8`, `sqrt(0.25)`, `2^3`, `sqrt(2)^2`, etc.) verified against exact rationals; repeating division (`1/3`, `2/3`, `1/7`, `10/3`, `1/6`, `22/7`, `1/9`, `1/11`, `7/9`) pinned to 15-digit strings and checked within `1e-14` relative of exact rationals; irrational roots and non-integer exponents (`sqrt(2)`, `sqrt(3)`, `sqrt(5)`, `sqrt(10)`, `2^0.5`, `2^1.5`, `2^-0.5`, `3^2.5`, `2^0.1`, `10^0.1`, `2^(1/3)`, `2^100`, `10^308`) checked against `big.Float`/`big.Int` references within `1e-14`; consistency pairs (`sqrt(x)` vs `x^0.5`, `sqrt(0.5)` vs `2^-0.5`, `2^1.5` vs `2*sqrt(2)`, `sqrt(2)^2` vs `2`, `1/3*3` vs `1`, `0.1+0.2` vs `0.3`); API exact JSON fragments and high-precision tolerance checks for the same categories.
- Exact integer precision (`internal/calculator/precision_test.go`): consecutive integers from `2^53` (even deltas exact through `2^53+10`, odd deltas `inexact_result`); exact literals incl. `2^53`, `2^53+2`, `2^53*3`, `2^53*4`, 16-digit integers and `1e20`; inexact literals (`9007199254740993`, `9007199254740993.0`, `10000000000000001`, `100000000000000020000`) at exact positions; inexact sums/products/quotients/percent (`9007199254740992+1`, `2^53+3`, `9007199254740991*3`, `10000000000000000+1`, `-2^53-1`, `100000000000000016384/3`, `100000000000000016384%`); exact-division/percent branches; `2^100`, `10^308`, `1e16*1e16`, `MaxFloat64+1` approximation compatibility; exact-integer normalization. API tests assert exact JSON integer fragments, `inexact_result` envelopes/messages/positions, no caching of these errors, and unchanged large-float results.
- Rate limiter: capacity/refill with injected clock (including backward jumps), per-key isolation, same-IP/different-port sharing, IPv4/IPv6, idle cleanup/concurrent cleanup, `Retry-After` rounding/overflow/proportions, middleware headers/`429`, exact 60/min default, HTTP concurrency across clients, ordering vs auth/routing.
- Handlers/router: health (`/health` canonical and `/healthz` local alias, public, no rate limit, 405/`Allow`), ping/auth/CORS/`404`/`405`+`Allow`/protected-method/extension-method behavior; shared error-envelope matrix (`400/401/404/405/413/415/429/500`, content-type, nosniff, CORS, no leaks); calculate validation (malformed/missing/null/empty/wrong-type, unknown/trailing/duplicate fields, content-type variants, whitespace body, invalid UTF-8/lone surrogates/valid pairs, 16 KiB boundary/oversized/chunked/declared/body-read errors, deep nesting, echo/JSON matching, `-0`, expression error mapping, `405`/`BREW`, `cached` flag, cache hit/miss/expiry/exact keys/long keys/malformed-cached tolerance, validation-before-cache, auth/rate-before-cache, malformed-vs-throttled ordering, unexpected-error 500 helper direct test).
- Cache (`internal/resultcache`, 100%): `DefaultTTL=5m`; invalid TTL panic; nil options/clock; miss/hit; ±1ns/exact-5m boundary; hits do not refresh TTL; overwrite refreshes; exact/whitespace keys; lazy expiry removal; sweep on Set/Get-miss/expired preserving unexpired; sweep interval cap/frequency; zero-time clock; memory bound under writes; concurrent reads/writes/sweeps/clock and one clock read/op under `-race`.
- Concurrency & fuzzing: `TestMixedConcurrentHTTPRequests` (52 concurrent + follow-up across 4 IPs incl. IPv6; IP A exactly 20 allowed/10×429; warm/cold cache; valid/invalid/malformed; CORS; one log per request, fixed fields, no leaks, no 5xx); `FuzzCalculateHandler` (39 seeds, two identical requests through full router: only 200/400/413/415, exact success/error envelopes, miss→hit, errors repeat and never cache, no key/header/log leaks; 5s extended fuzz clean); server lifecycle (config errors, port conflict, signal shutdown, drain, forced timeout, serve errors, per-server cache isolation, timeouts).
- Middleware: panic recovery JSON `500` (partial-write, CORS, request ID), request IDs, implicit-200 logging, duplicate `WriteHeader`, `ResponseController` flush, CORS list parsing, structured log field allowlist (never keys/headers/query/body).

**Frontend** (Vitest + RTL, mocked API):

- Expression input & keypad: free typing (decimals/parentheses/whitespace sent unchanged), all 23 keys (digits, `.`, `+ - * / ^ %`, `sqrt(`, `(`, `)`, Backspace, Clear, Calculate), caret insertion, selection-aware delete, clear, keyboard Enter/`=`, modified/IME handling, touch/mouse/coarse-pointer focus behavior. The calculator-only layout test asserts one `h1`, no hero/examples/help/footer/GitHub/extra links, 23 keypad keys, idle `0`, and key status.
- Parentheses/operators/buttons: keypad-built nested parentheses `((2+3)*4)` → API; every operation button exercised; the keypad and direct typing cover parentheses, division, sqrt, powers, and mixed precedence.
- API responses & states: loading/disabled/aria-busy/no duplicate submit, successful results rendered exactly as received (API-only proof: mocked `987.5` shown without local math; `0`, negatives, precision, `1e308`, raw `-0` normalized for display; design.md auto-scale at 36/28/22px for >8/>11/>14 characters), result replacement, editing clears stale state, abort/stale/unmount/key-change races, error clearing.
- Theme: default light; OS dark preference; stored preference override; header toggle updates `<html data-theme>`, label/title, and persists only `calculator.theme` in localStorage; key never in localStorage; storage-write failure still toggles in memory.
- Auth/key lifecycle: auto-open with no key/no mount request; stored key → no dialog/no mount ping; password + reveal; empty/whitespace rejected locally; verification only on `200 {"message":"pong"}` (HTML/`{}`/wrong message/arrays/null/malformed/500/429/network fail keep dialog open, preserve old key); initial mode non-dismissible (Escape/backdrop ignored, no Cancel/close), focus trap/inert/scroll lock/focus return; update prefill, wrong replacement keeps old key, **Restore current key** semantics, unchanged verify closes; update cancellation via Cancel/close icon/Escape/backdrop with edits discarded, stored key + expression preserved, no ping, focus returned to trigger; in-flight update verification aborted on cancel with a late `pong` ignored; calculation `401` (including no-envelope status-only) clears key/reopens/preserves expression/no auto-retry; in-flight `401` during Update; late `pong` ignored; StrictMode single verify; new session re-prompts; `sessionStorage` only/no localStorage/cookies; storage failure matrix.
- Silent validation & live blocking: validator 256 parity cases (valid grammar, precedence, nested parens, unary minus, decimals, exponentiation, sqrt, percent, whitespace, Unicode, invalid chars/numbers/operators/parens/functions/exponentiation/empty, literal overflow vs semantic pass-through, deep inputs, UTF-16 selection); **after every edit** (typing, keypad, Backspace, Clear) empty/whitespace/invalid/overflow input only disables Calculate/`=` with the neutral title `Enter a complete expression`; no alert, `.error` box, `aria-invalid`, `data-invalid`, or caret movement is shown; Enter on invalid/empty/whitespace/overflow is a silent no-op with zero API calls; valid edits clear stale results/errors and re-enable `=`; an API-key update preserves the blocked state and re-enables it when fixed; backend `invalid_expression` is suppressed as a silent block; backend semantic errors (`1/0`, `sqrt(-4)`, `10^309`) still show inline annotations with retry enabled and no HTTP/code chips.
- Backend error mapping (`errors.ts`, 42 tests) includes `inexact_result` (`400`) with title **Inexact result**, backend message/position, `aria-invalid`, and a hint naming `2^53`/`9007199254740992`; local syntax/empty mappings were removed. The display renders a plain annotation (title/message/hint) and tests assert no HTTP/code chips or error cards; `App` error-case table covers backend failures (not `invalid_expression`, which is suppressed silently).
- Rate-limit & transport errors: 429 seconds/HTTP-date/missing/malformed/huge `Retry-After` (+ safe-integer fallback, generic wait hint), retry recovery; 401/404/405/413/415/500/network/malformed-2xx; cached-contract tolerance (`cached:true|false`, extra fields, malformed `cached` ignored; only expression/result surfaced); malformed envelopes, primitives/arrays/null, empty/non-JSON bodies, abort shapes from fetch/body, non-abort body-read failures, `statusText` fallback; prototype-safe error mappings and code/status fallbacks.
- Test isolation: `src/test/setup.ts` `afterEach` restores mocks/globals/env, clears storage, and removes `data-theme`; shuffled frontend runs pass.

### Review evidence summary

- **Reviewer (independent):** Go `test`/`-race`/`-shuffle`/repeated stress/fuzz; 100/100 frontend shuffled seeds + 16/43 repeats; fresh clone clean `npm ci --offline` without `@types/node`; 23/23 live API probes; 15/15 real-browser E2E; own mixed-concurrency/ordering/500 probes; README/Makefile/deps/TS audit. **Sign-off: clean; no blockers/should-fix.**
- **Lead:** full suites, race, shuffle, fuzz (~1.52M engine execs; handler ~68k execs in 5s), 80/80 local-browser E2E, 5/5 live rate-limit UI, Docker Compose build/run + 10/10 browser + API/image/log checks; fresh-clone verification.
- **Cloud Run deployment:** multi-platform `linux/amd64` builds; backend revision `calculator-backend-00007-xbf` and frontend revision `calculator-frontend-00009-vr6` serving 100%; health `/health` 200; valid/missing/wrong-key checks (200/401/401); calculate miss→hit; CORS preflight without key (204) for both exact frontend origins, actual CORS headers, disallowed-origin rejection (no CORS headers); 10/10 initial browser checks + **19/19 live-validation browser checks** + **7/7 precision browser checks** + **16/16 update-dialog cancellation browser checks** + **37/37 calculator-only redesign browser checks** + **20/20 silent-validation browser checks** + **25/25 responsive-tier browser checks** + **11/11 dark-background browser checks** on the deployed frontend; deployed bundle contains backend URL and no key; image/secret/log/IAM isolation; failed/retired revisions, stale tags, and untagged arm64 image removed. Details in [Deployed on Google Cloud Run](#deployed-on-google-cloud-run).
- **Post-deployment live-validation update (lead-verified, commit `297a25e`, deployed as `frontend:v2` / revision `calculator-frontend-00002-npr`):** frontend test suite grew 523 → **532** (App 104 → 110, errors 48 → 51); typecheck/build pass; shuffled seeds 1/16/43/60 pass; deployed browser run **19/19** covers immediate errors on typing/keypad, disabled Calculate with zero requests, live recovery, Enter selection/no API call, Backspace repair, whitespace/empty behavior, mobile 390px layout, and DOM/network/console hygiene; backend health/ping/CORS/auth re-verified unchanged. This incremental UX change was lead-verified and was not independently re-audited; the pre-update deployment remains reviewer-signed-off.
- Post-deployment backend fix: **decimal result normalization** (`calculator.NormalizeResult`, 15 significant digits at the API layer) — `(3*3%)+(4*5%)` now returns `0.29` instead of `0.29000000000000004`; `0.1+0.2` → `0.3`; `1/3` → `0.333333333333333`; small values (`1e-13`) and large values keep 15 significant digits. The engine (`Evaluate`) stays exact `float64`; results are normalized before caching/response so hits and misses match. See [Deployed on Google Cloud Run](#deployed-on-google-cloud-run) and [Backend layers](#backend-layers).
- **Post-deployment decimal normalization (lead-verified, commit `34e5230`, deployed as `backend:v3` / revision `calculator-backend-00006-vg4`):** introduced `calculator.NormalizeResult` rounding successful results to 15 significant digits before caching/response (later refined to preserve exact integers and reject non-representable integer results); Go suite grew 194 → **197** test functions at that time (+2 fuzz, 98.8% coverage; calculator 99.2%, httpapi 100%), `-race`/`-shuffle` pass; live API probes (`0.29` miss→hit, `0.3`, `0.01`, `1/3`, `sqrt(2)`, `1e-13`) and deployed browser **8/8** pass; health/ping/CORS/auth unchanged; temp key/gcloud/Docker copies and retired `backend-00005`/`backend:v2` cleaned. This incremental backend fix was lead-verified and not independently re-audited.
- **Post-deployment exact-integer precision guard (lead-verified, commit `4afa15f`, deployed as `backend:v4` / revision `calculator-backend-00007-xbf` and `frontend:v4` / revision `calculator-frontend-00004-4b7`):** added `precision.go` (big.Int literal checks; TwoSum/FMA guards for integer `+`, `-`, `*`, `/`, `%` below `1e21`; `CodeInexactResult`), exact-integer preservation in `NormalizeResult`, frontend `inexact_result` mapping/title/hint, and tests. Go suite grew 197 → **204** test functions (+2 fuzz; **98.6%** coverage overall, `calculator` 98.8%, `httpapi` 100%); frontend 532 → **534** (App 111, errors 52); typecheck/build and shuffled seeds pass; live API probes match the exact table above; deployed browser **7/7**; `9007199254740992+2` is exact and cached, `9007199254740992+1` errors instead of returning a wrong integer; health/ping/CORS/auth unchanged; screenshots added under `docs/screenshots/`. This incremental fix was lead-verified and not independently re-audited; earlier reviewer sign-off remains for the pre-update tree.
- **Post-deployment decimal/root/exponent precision contract tests (lead-verified; test-only, no deployment change):** added `internal/calculator/decimal_precision_test.go` (exact decimal arithmetic against rationals; repeating division pinned + `1e-14` relative tolerance; irrational roots and non-integer exponents against `big.Rat`/`big.Float` references; consistency pairs) and `TestCalculateDecimalPrecisionContract` (exact JSON fragments, normalized strings, `1e-14` tolerance). Go suite is now **209** test functions + 2 fuzz across **25** test files, **98.6%** coverage (`calculator` 98.8%, `httpapi` 100%); frontend unchanged at **534**; `-race`/`-shuffle`, full tests, typecheck, and build pass. Live probes: exact **30/30**, tolerance **22/22** (worst relative error **3.5e-15**), consistency **11/11**, pinned strings **11/11**; the probe sweep also exercised `429`+`Retry-After`. Service unchanged: `backend:v4` / `calculator-backend-00007-xbf`, `frontend:v4` / `calculator-frontend-00004-4b7`. This test-only change was lead-verified and not independently re-audited.
- **Post-deployment update-dialog cancellation (lead-verified, commit `b865e40`, deployed as `frontend:v5` / revision `calculator-frontend-00005-9jd`; backend unchanged):** update mode can be cancelled via **Cancel**, header close icon, Escape, or backdrop click; cancelling aborts any in-flight `ping`, ignores a late `pong`, keeps the stored key/expression, releases scroll lock/inert, and returns focus to the trigger. Initial setup remains non-dismissible (no Cancel/close; Escape/backdrop ignored) and only verification closes it. Frontend tests grew **534 → 537** (App 111 → 114; new tests for Cancel, Escape/close-icon/backdrop, and in-flight cancel/abort; Tab order updated); typecheck/build and shuffled seeds 1/16/43/60 pass; backend suite unchanged at 209 + 2 fuzz; live browser run **16/16** at 1440 and 390. This incremental frontend fix was lead-verified and not independently re-audited; earlier reviewer sign-off remains for the pre-update tree.
- **Post-deployment calculator-only redesign (lead-verified, commit `094adc2`, deployed as `frontend:v6` / revision `calculator-frontend-00006-jml`; backend unchanged):** replaced the editorial worksheet UI with the flat-tactile system from `frontend/design.md` (green canvas, elevated 304px/40px panel, Inter, light/dark themes, 22px expression, 46px auto-scaling result, 57px circular dual-bordered keys, 160ms flat transitions). Removed hero, examples, help, footer/GitHub/session prose, visible status text, result echo/API badge, HTTP/code chips, error cards, logo, and IBM Plex/paper-ink styling; retained all calculator, validation, API-key, focus, and error behavior. Added `useTheme` (localStorage theme only; key remains sessionStorage), theme/auto-scale tests, and updated copy/DOM tests; frontend **536 tests** (App 113; 537 → 536 after deleting five example tests), typecheck/build and shuffled seeds pass; backend unchanged at 209 + 2 fuzz. Coverage refreshed: frontend **96.52%** statements / **92.06%** branches / **100%** functions / **97.25%** lines across 18 files; backend 98.6%. Live browser run **37/37** at 1440/768/390/320 in light/dark (tokens, layout, targets, contrast, validation, errors, keypad, auto-scale, theme persistence, modal fit/cancel, no old chrome/console/network issues), screenshots replaced under `docs/screenshots/`; bundle has no key and one backend URL; logs clean. This incremental design change was lead-verified and not independently re-audited; earlier reviewer sign-off remains for the pre-update tree.
- **Post-deployment silent validation (lead-verified, commit `4e4e30e`, deployed as `frontend:v7` / revision `calculator-frontend-00007-9xq`; backend unchanged):** local syntax/empty/whitespace/overflow validation now only disables `=`; removed the “Invalid expression” warning box, inline local error copy, `aria-invalid`/`data-invalid`, and Enter-time selection. `useCalculation` keeps a silent block flag; `errors.ts` drops local validation mappings and `invalid_expression` copy; backend/calculation errors stay visible (backend `invalid_expression` is suppressed silently); Calculate's disabled title is `Enter a complete expression`. Empty/whitespace now block `=`; Enter is a no-op. Frontend tests **536 → 525** (App 113 → 112, errors 52 → 42; silent-blocking tests replace warning/selection tests); typecheck/build and shuffled seeds 1/16/43/60 pass; backend unchanged at 209 + 2 fuzz. Coverage refreshed: frontend **96.58%** statements / **92.00%** branches / **100%** functions / **97.18%** lines across 18 files; backend 98.6%. Live browser run **20/20** (typing, Enter, keypad, empty, whitespace, overflow, backend semantic error, silent backend invalid_expression unit test, modal flow, storage/network/console hygiene), new screenshots `desktop-invalid-blocked-1440.png` and `mobile-invalid-blocked-390.png`; bundle contains no “Invalid expression”/“Fix the expression”/“Enter an expression” copy and no key; logs clean. This incremental frontend change was lead-verified and not independently re-audited; earlier reviewer sign-off remains for the pre-update tree.
- **Post-deployment responsive sizing (lead-verified, commit `8ff4c27`, deployed as `frontend:v8` / revision `calculator-frontend-00008-nm8`; backend unchanged):** added three CSS size tiers — phone 304px/57px keys (unchanged), medium 344px/66px keys (≥640×760), large 400px/76px keys (≥1024×900) — scaling title (18/20/22), expression (22/24/26), result (46/52/60), auto-scale (36/28/22 → 48/38/30), gaps (12/12/14), icon controls (44/44/48), panel padding/min-height, error type, and dialog width (340/356/380); expression auto-grow bounds now come from CSS variables with jsdom fallbacks. Height guards keep medium ≤768px and large ≤900px tall; 1366×768, 1024×768 use medium; 1440×900+, 1024×900 use large; 640×720 and phones stay 304px. Tests unchanged at 525; typecheck/build and shuffled seeds pass; coverage refreshed: frontend **96.60%** statements / **91.36%** branches / **100%** functions / **97.20%** lines across 18 files; backend 98.6%. Local + live browser audit **25/25** across ten viewports (sizes, fit, overflow, targets ≥44px, auto-scale, silent invalid, dark theme, 320px dialogs, console); all 15 live screenshots refreshed. This incremental CSS/auto-grow change was lead-verified and not independently re-audited; earlier reviewer sign-off remains for the pre-update tree.
- **Post-deployment dark background (lead-verified, commit `146b4c0`, deployed as `frontend:v9` / revision `calculator-frontend-00009-vr6`; backend unchanged):** dark mode now swaps the canvas from mint `#9BE7A4` to deep forest `#14321E` with its own green ambient light, keeping the `#414141` panel and all dark tokens; `<meta name="theme-color">` follows the active canvas in the pre-paint inline bootstrap and `useTheme` (light `#9BE7A4`, dark `#14321E`). Added a theme-color assertion to the theme test; tests unchanged at 525; typecheck/build and shuffled seeds pass; coverage refreshed: frontend **96.61%** statements / **91.40%** branches / **100%** functions / **97.22%** lines across 18 files; backend 98.6%. Local + live browser run **11/11** (light unchanged, dark computed canvas/meta/panel/radial, 1440/768/390/320 fit/targets, 320 dark dialog, persistence across reload, light restore, request/console hygiene); five dark screenshots refreshed; live CSS/JS bundle checks confirmed `#14321e`, both theme-color values, and no key. This incremental CSS/theme-color change was lead-verified and not independently re-audited; earlier reviewer sign-off remains for the pre-update tree.
- **Honest scope:** real-browser, rate-limit, Docker, and Cloud Run checks above were run as temporary verification scripts/probes during review/deployment; the committed automated suites are Go tests/fuzz + Vitest/RTL. No CI/CD pipeline or committed E2E suite is included; the live Cloud Run deployment is manual.

---

## 15. Design decisions and assumptions

### Architecture and stack

- **Go stdlib engine + Chi only; React/TS/Vite/Tailwind frontend.** Hand-written tokenizer/parser/evaluator avoids parser/eval libraries, keeps semantics explicit, and makes the grammar testable independently. Chi is the single backend dependency; React/ReactDOM plus the static Fontsource font packages are the only runtime frontend dependencies (no icon or UI kit).
- **Exactness is a contract, not a best effort.** `2^53` is the last point where every integer is representable; above it, consecutive integers can silently collapse (`9007199254740992+1` → `9007199254740992`). Returning a wrong integer is worse than an explicit error, so integer operations that lose precision below the scientific-notation boundary return `400 inexact_result` with a position. Exact representable values above `2^53` still succeed; `^`, `sqrt`, non-integer division, and values at/above `1e21` keep documented float64 approximation behavior. Trade-off: users cannot compute exact integers above `1e21` (`2^100+1` is approximate), and every inexact integer operation below `1e21` is an error rather than a rounded result.
- **Defined tolerance for non-exact decimals.** Exact decimal/terminating-division/perfect-root/integer-power results are asserted as exact strings; repeating division, irrational roots, and non-integer exponents are checked against high-precision `big.Rat`/`big.Float` references at `1e-14` relative error (`1e-14` absolute for zero) and pinned to their 15-significant-digit normalized output. The tolerance is deliberately tighter than the broad 1e-9 table checks and looser than the 5e-15 theoretical 15-digit rounding bound to absorb one-ulp operation differences such as `2^-0.5` vs `sqrt(0.5)`. Consistency is enforced within tolerance instead of requiring identical last digits.
- **Separate packages for separate concerns.** `calculator` (pure engine), `resultcache` (pure TTL cache), `auth`, `ratelimit`, `httpapi` (orchestration), `httpjson`, `config`, `cmd/server` (composition root). The engine knows nothing about HTTP/JSON/cache; the cache knows nothing about the engine/HTTP; auth and rate limiting are middleware.
- **In-memory state only (no DB/Redis).** Rate-limit buckets and the result cache are process-local; simple, fast, and dependency-free for a demo/evaluation. Trade-off: state resets on restart and is not shared across instances.
- **Docker:** multi-stage, multi-platform builds (`$BUILDPLATFORM` build stages, target-platform runtimes); static backend binary on Alpine running as non-root uid `10001`; nginx serves the static frontend on `$PORT`; `/health` health checks and `depends_on: service_healthy`; runtime-injected key, build-time public API URL. No secrets in images; `.dockerignore` excludes `.env*`. Defaults 8080/3000; host-port overrides require updating `VITE_API_BASE_URL` and `CORS_ALLOWED_ORIGINS` together because CORS and the API URL are browser-facing.
- **Cloud Run deployment (live):** two independent public services (`calculator-frontend`, `calculator-backend`) in `europe-west1`; images are built locally for `linux/amd64` and pushed to Artifact Registry (no Cloud Build/CI pipeline); `CALCULATOR_API_KEY` is stored only in Secret Manager and injected into the backend at runtime via `secretKeyRef`; dedicated runtime service accounts with least privilege (`artifactregistry.reader`; backend additionally `secretmanager.secretAccessor`); exact-origin CORS for the two frontend Cloud Run URLs; `min-instances=0`, `max-instances=3`, 1 CPU / 256Mi / concurrency 80 / timeout 30s per service; no database, Redis, Kubernetes, or load balancer. The Go server reads Cloud Run's `PORT`; the frontend nginx template renders `$PORT`. `/health` is canonical because Cloud Run's edge intercepts exact `/healthz`. State (cache/rate limiter) stays instance-local, as required.
- **Flat-tactile calculator design (`frontend/design.md`).** The page is one calculator, not a landing page: green canvas, one elevated 304px/40px panel, Inter with tabular numerals, 22px expression, 46px auto-scaling result, 57px circular dual-bordered keys, 160ms flat color transitions, and light/dark themes. Removed elements were the hero, examples, syntax help, footer/session prose, GitHub link, visible status copy, echoed expression/API badge, HTTP/code chips, error cards, logo, and IBM Plex/paper-ink styling. Errors use a plain left-rule annotation; loading is a quiet line; idle is `0`. Using one surface, one panel, and one accent keeps the calculator itself dominant. Trade-offs: a single fixed-width panel leaves generous empty canvas on desktop; at 320×568 the 682px panel scrolls to the last keypad row; no history/memory keys; no examples/help (the placeholder, key labels, and visible keypad show the available operations). See [Design and no-AI-slop skills](#design-and-no-ai-slop-skills).
- **Dark canvas and theme-color.** Dark mode changes the page background too: light mode keeps design.md's mint `#9BE7A4`; dark mode uses a deep forest green `#14321E` with a green-tinted ambient light, keeping the `#414141` panel clearly separated (and preserving all dark control/text tokens). `<meta name="theme-color">` follows the active theme (`#9BE7A4` ↔ `#14321E`) in both the pre-paint inline bootstrap and `useTheme`, so mobile browser chrome matches the canvas. Trade-off: the dark canvas is a derived token (design.md only specifies the light canvas); it keeps the same green hue family instead of introducing a neutral black backdrop, so the calculator still reads as the same object in both themes.
- **Responsive calculator tiers.** The calculator grows where there is room without abandoning the design's 304px mobile base: 344px/66px keys at ≥640×760 and 400px/76px keys at ≥1024×900, with type, icon controls, gaps, auto-scale, expression bounds, and dialog width scaling together. Height guards keep the medium tier within 768px-tall viewports and the large tier within 900px-tall viewports, so 1366×768 gets the medium tier and 1440×900+ gets the large tier without page scrolling. Mobile (320/390) remains 304px/57px keys. Trade-off: three size tiers (not continuous fluid scaling) mean a few breakpoint jumps; the short-viewport fallback to a smaller tier is intentional so the keypad stays visible.
- **Accessible variants over strict token pairs.** Design.md's literal white-on-green primary button is 2.77:1 and `#888` secondary text on `#F5F5F5` is 3.25:1. Primary buttons use dark ink `#111111` on `#20B33F` (6.82:1); operator text uses `#157A2C` light / `#8FF2A6` dark; small muted/status text uses AA-safe variants. All sampled text pairs pass AA in both themes; the design's decorative control borders are kept as specified. Initial setup remains non-dismissible while the update dialog is cancellable, so no half-configured state exists and users can still back out of a key change. Theme preference is the only localStorage value; the API key stays sessionStorage-only.
- **Frontend talks directly to the API (no nginx proxy).** Keeps the container simple and makes CORS/API-key handling explicit; production should instead use a server-side proxy/BFF for credentials (below). In Cloud Run the frontend is public HTTPS/static and the backend is public HTTPS behind the application API key.

### API and engine semantics

- **`POST /api/v1/calculate` with a single JSON object** and strict validation (unknown fields/trailing values rejected, 16 KiB body cap, content-type checks) keeps the contract small and explicit. Echoing the decoded expression makes responses self-describing; `cached` is additive (`true`/`false`, always present on success; errors never include it) and clients tolerate unknown fields (the frontend ignores `cached`).
- **Consistent error envelope** (`{"error":{"code","message"}}`) with stable codes and 1-based positions; all expression/evaluation failures are `400`; `401` is identical for missing/invalid keys; `429` carries `Retry-After`; `405` carries `Allow`; `500` is generic with details logged only.
- **`float64` arithmetic with an exact-integer guard and 15-significant-digit normalization.** Results are JSON numbers computed with IEEE 754 `float64`. Integer literals and integer `+`, `-`, `*`, `/`, `%` results below `1e21` are exactness-checked with `big.Int`/TwoSum/FMA; non-representable integers return `inexact_result` instead of silently rounding (`2^53+1`, `9007199254740993`), while exact integers are returned digit for digit (`2^53`, `2^53+2`, `2^53*2`, 16-digit integers). Non-integer results and values at/above `1e21` are rounded to 15 significant digits (`0.1+0.2` → `0.3`; `2^100`/`10^308` stay scientific approximations); `-0` normalizes to `0`; non-finite results are never returned (`division_by_zero`/`domain_error`/`numeric_overflow`). The `1e21` boundary matches JavaScript's switch to exponential notation and preserves existing large-float behavior. Grammar choices: postfix `%` divides by 100; `^` right-associative; unary `-` binds looser than `^`; `sqrt` is the only function; no implicit multiplication/unary plus/scientific notation; negative bases require integer exponents; `0^0 = 1`. These are documented and contract-tested.
- **Strict request ordering:** authenticate → rate limit → content-type/body/JSON → compile/syntax validate → cache lookup → evaluate → store success → respond. This prevents invalid syntax from ever returning a cached value, ensures auth/rate limits cannot be bypassed by cache hits, and avoids double parsing on misses (`Compile` + `(*Compiled).Evaluate`). Semantic errors occur after the cache miss and are never cached.
- **Cache:** 5-minute fixed TTL by exact expression; only successful finite results; hits do not refresh TTL; overwrite refreshes; lazy removal + opportunistic sweeps at most once per `min(TTL, 1m)`; no background goroutine, no `Close`, no hard entry cap, no single-flight. Rationale: simple, deterministic tests, no lifecycle leaks, bounded under write traffic; trade-offs documented in known limitations. A hit skips only evaluation; auth, rate limiting, and syntax validation still run.
- **Rate limiting:** token bucket per direct client IP with burst capacity = interval quota, lazy refill, `Retry-After` rounded up, opportunistic idle cleanup. Only direct peer IP is trusted (`X-Forwarded-For` ignored) to avoid trivial quota bypass; behind a proxy, apply limits at the edge. Cached hits count; authenticated malformed requests count; auth failures do not count (and are therefore not throttled — a documented limitation requiring edge protection).
- **Duplicate header semantics:** first `X-API-Key` value wins (Go `Header.Get`); keys matched exactly after startup trimming of the configured value. Config rejects missing/blank key; empty configured key fails closed at middleware too.

### Authentication and security model

- **Shared demo API key in `X-API-Key`; browser-held `sessionStorage`; verified via `/api/v1/ping` before storing; non-dismissible initial dialog; cancellable update dialog; update/restore flow; calculation-`401` recovery.** The key is never read from env/bundle, never logged, never in URLs, and never exposed by a public endpoint. The non-dismissible initial dialog guarantees the app is not usable until a key is verified (and avoids an unauthenticated half-state); cancelling an update never changes or clears the stored key.
- **Assumption:** the frontend key is **visible to browser users** and this project is a demo/technical evaluation, not a production auth design. Production should use a server-side proxy/BFF or other secure credential management (see [API key authentication](#9-api-key-authentication) and [Security notes](#security-notes)). There are no user accounts, OAuth/OIDC, or server-side credential proxy; the live deployment uses Secret Manager for the API key and Cloud Run-managed HTTPS at the edge, but the shared key is still delivered to browser users.
- **Transport:** Cloud Run provides managed HTTPS/TLS at the edge for the deployed URLs; local Go/Docker/Compose remains plain HTTP. No custom domain, Cloud Armor/WAF, or reverse proxy is configured; no CSP beyond nginx's basic security headers. The Go server binds all interfaces on `PORT` in every environment.
- **Silent local validation; visible API errors.** Syntax is re-checked after every typing/keypad/Backspace/Clear change, but the result is only a block flag: empty, whitespace-only, incomplete, invalid, or overflow-literal input disables `=` and shows no warning box, error text, `aria-invalid`, or caret jump; Enter is a no-op. This matches the requested calculator behavior: while an expression is incomplete, the only visible feedback is the disabled `=` key (with the neutral title `Enter a complete expression`). Backend/calculation errors (division by zero, domain, overflow, rate limit, network, auth) remain visible inline and keep retry enabled; backend `invalid_expression` is suppressed silently because the local validator mirrors the Go grammar. `errors.ts` maps API/transport/dialog failures only. Trade-off: a user who does not notice the greyed-out `=` gets no explanatory text; the accessible name/state of the disabled button plus the visible keypad/placeholder carry that guidance. The Go API remains the independent source of truth; parity is verified with 256 validator tests, backend tables, and differential runs.

### Testing and tooling

- **Deterministic tests over sleeps:** injected fake clocks for limiter/cache TTL/cleanup; `httptest` for handlers; ephemeral loopback listeners with channel-synchronized signals/watchdogs for server lifecycle; `fetch` mocks for frontend; `Date.now` stubs for HTTP-date `Retry-After`; no real 5-minute waits or artificial sleeps.
- **Fuzz + race + shuffle:** engine and calculate-handler fuzz targets, `-race`, shuffled seeds, mixed concurrent HTTP workload, 110 frontend shuffled runs, and global test isolation.
- **No coverage-only abstractions:** direct in-package tests for the unexpected-`500` helper; defensive/OS-process paths intentionally uncovered; no production seams added solely for coverage; frontend coverage uses the dev-only `@vitest/coverage-v8` provider (no production dependency or bundle change), with no threshold/CI gate; no ESLint stack; `@types/node` removed after clean-install verification; `make test` includes typecheck.
- **Review/deployment verification vs committed tests:** browser/Docker/rate-limit/Cloud Run probes were performed with temporary scripts and are documented as evidence; committed automation is Go tests/fuzz + Vitest/RTL. No CI/CD pipeline is configured; the Cloud Run deployment was performed manually with `gcloud`/Docker.
- **Makefile/env examples:** `make install`, `make dev-backend`, `make dev-frontend`, `make test`, `make test-backend-race`, `make test-backend-shuffle`, `make typecheck`, `make build`; env examples ship with empty key; root `.env.example` documents Compose defaults and coupling. Cloud Run config is documented in [Deployed on Google Cloud Run](#deployed-on-google-cloud-run) and [Required environment variables](#8-required-environment-variables); the API key is never in env examples, source, or scripts.

### Assumptions

- The demo tolerates up to 3 Cloud Run instances (and one instance locally/Compose) with **instance-local** cache and rate-limit state; no shared state, load balancer, or distributed coordination is expected. Cold starts/restarts reset cache/limiter state; clients may see different cache-hit behavior per instance.
- Expressions are stateless and deterministic; results depend only on the expression string and `float64` semantics; caching exact strings is valid.
- Users run modern browsers with `fetch`, `AbortController`, `sessionStorage`, `inert`; JavaScript is required (no SSR).
- Docker users have network access for base images/module downloads on first build and can expose ports 8080/3000 (or override all three coupled values). Browsers reach the API at the configured `VITE_API_BASE_URL` (localhost for Compose; the public Cloud Run backend URL for the deployment). Cloud Run images are built on the operator's machine with Docker for `linux/amd64` and pushed to Artifact Registry; `gcloud` is authenticated with project Owner/billing for deployment.
- Operators can generate a strong random key (`openssl rand -hex 24`), keep it in Secret Manager (Cloud Run) or local `.env` (development), and share it out-of-band. For production, the architecture assumes a server-side credential proxy/BFF and identity layer added in front (Cloud Run already terminates TLS at the edge).
- English-only UI, no persistence/history, no multi-tenant concerns, no offline mode.

---

## 16. Known limitations

**Authentication / security (most important):**

- **The frontend API key is exposed to browser users** (entered at runtime, readable in `sessionStorage`/devtools/network/page scripts). It is a shared demo credential, not production-grade auth. Production must use a **server-side proxy/BFF or another secure credential-management approach** with proper user auth (sessions/OAuth/OIDC/per-user tokens); no such proxy is included here. The live Cloud Run frontend is public, and anyone who obtains the shared key can call the public backend within the rate limit.
- No per-user accounts/roles, no per-user keys, no audit trail, no MFA, no rate limiting of failed API-key attempts (auth runs before the limiter, so wrong-key attempts return `401` without quota; protect credential guessing at the edge). No key-revocation API: rotation requires updating the key in `backend/.env`/root `.env` and restarting (local/Compose) or adding a Secret Manager version and rolling a new Cloud Run revision. No Cloud Armor/WAF, custom domain, or server-side credential proxy is configured. Local never/Compose speaks plain HTTP; Cloud Run provides managed HTTPS/TLS at the edge. No CSP beyond nginx security headers; no budget/alerting/monitoring configuration (Cloud Billing Budget API is not enabled, so budgets could not be listed; treat cost alerting as not configured).
- Browser `sessionStorage` is per-tab/session and can be copied by duplicating a tab or `window.open` with an opener; it is unavailable in some private/sandboxed contexts (the app then keeps the key in memory for the page only).

**Rate limiting:**

- Per-process, in-memory token bucket keyed by direct client IP only; no `X-Forwarded-For` trust, no distributed coordination, resets on restart/cold start, not shared across instances. On Cloud Run, up to 3 instances can each hold a bucket, so an IP may effectively get up to ~3× the per-instance limit if requests spread across instances; no Redis/global limiter is used. Behind NAT or a reverse proxy, clients share the proxy's bucket; apply per-client limiting at the edge or adjust topology.
- Opportunistic cleanup can retain idle buckets within the sweep window (bounded by active clients × window); no hard global cap. Burst size equals the interval quota. No per-route or per-user weighting; unauthenticated/failed-key traffic is not rate limited (see above). Edge/gateway protection is required for internet exposure.

**Caching:**

- Fixed 5-minute TTL (no env/config), no hard entry cap or LRU eviction, no single-flight (concurrent cold identical requests may all evaluate and report `cached:false`), no cross-process sharing/invalidation/versioning, no cache metrics; cleared on restart/cold start. On Cloud Run the cache is per instance (up to 3), so hit/miss behavior can vary by instance; no Redis/shared cache by design.
- Cleanup is lazy/opportunistic: no background goroutine; idle/all-hit workloads can retain expired entries until the next write, miss, or expired lookup. Memory is bounded by aggregate write volume over `TTL + sweep lag`; many IPs or a raised rate limit can retain more (~`rate × TTL` per IP), and per-IP limits do not cap aggregate memory.
- Keys are exact strings (whitespace/case variants are separate entries); only successful results are stored; `cached` is exposed by the API but not displayed in the UI. A pre-seeded semantic-error entry would be served on a hit only by internal cache manipulation (handler never stores errors), which is out of scope.

**Expression engine:**

- `float64` only: no arbitrary precision, scientific notation, factorials, modulo, implicit multiplication, unary plus, extra functions/constants, or history/shareable links/offline mode. Non-integer results and values at/above `1e21` are rounded to 15 significant digits (so common decimal noise is hidden: `0.1 + 0.2` = `0.3`; `1 / 3` = `0.333333333333333`; `2^100` = `1.26765060022823e+30`). Exact integers below `1e21` keep their digits; integer operations that would lose precision below `1e21` return `inexact_result` rather than rounding. Consequences: `2^53+1`, `2^53+3`, `9007199254740993`, and `10000000000000000+1` error; exact `2^53+2`, `2^53*2`, and `2^53*4` succeed; values at/above `1e21` remain approximations (so `2^100+1` returns `2^100`'s scientific value), and `^`, `sqrt`, and non-integer division remain float64 approximations. For non-exact results the test contract is `1e-14` relative error (`1e-14` absolute at zero) against high-precision references; because results are normalized to 15 significant digits and operations use float64, equivalent expressions can differ by one unit in the final digit (`2^-0.5` = `0.707106781186547` vs `sqrt(0.5)` = `0.707106781186548`) even though both pass the tolerance.
- Requests are capped at 16 KiB; deep nesting is handled iteratively within that cap but extreme expression sizes are rejected. `%` is postfix divide-by-100 (not modulo); `sqrt` is the only function; negative bases require integer exponents; `0 ^ 0 = 1`; `-0` normalizes to `0`.

**Frontend / UX:**

- No browser-level fetch timeout or React error boundary: a stalled network request remains in the loading state until the user edits/navigates (the Go server bounds server-side work with read/write/idle timeouts), and a render exception would blank the app. These are future hardening options.
- **Silent validation tradeoff:** empty, whitespace-only, partial, invalid, and overflow-literal input only disable `=`; there is no warning box, error text, `aria-invalid`, or caret jump, and Enter is a no-op. This is intentional; a user must notice the disabled key (title `Enter a complete expression`) to know why nothing happens, and no specific syntax guidance is shown locally. Validation remains syntax-only; semantic errors (division by zero, domain, overflow, rate limit, network, auth) are known only after submitting and still show inline annotations. A backend `invalid_expression` response is suppressed as a silent block.
- No auto-retry on `429` (the UI shows the retry hint and lets the user resubmit), no cached-flag display, no i18n/localization, no offline/PWA support, no user-configurable precision. The initial API key dialog is intentionally non-dismissible until verification; the update dialog can be cancelled via Cancel, close icon, Escape, or backdrop without changing the stored key.
- **Design scope:** the app is a single calculator panel in light and dark themes, with no history/memory keys, examples, or syntax-help panel. Local invalid input has no error message by design; only `=` is disabled. Inter is self-hosted (Latin/unicode-range subsets from `@fontsource/inter`), so no external font requests occur. Sizes step at 640×760 (344px) and 1024×900 (400px); short viewports stay at the smaller tier so the panel fits, and at 320×568 the 682px panel scrolls to its last keypad row (more with an error showing); both key dialogs scroll internally on short viewports. Theme is OS-default or a stored `calculator.theme`; the key is never stored outside `sessionStorage`. The palette is deliberately two-tone: mint `#9BE7A4` for light, deep green `#14321E` for dark, with `<meta name="theme-color">` synced; there is no third high-contrast theme. Responsive tiers are CSS media queries verified by screenshots and temporary headless-browser probes, not committed visual-regression tests.
- Real-browser, mobile, design, and Docker verification were temporary review scripts; no committed E2E or visual-regression suite or CI workflow exists. Frontend coverage is reported via `@vitest/coverage-v8` (committed snapshots under `docs/coverage/`, regenerated with `make coverage`) rather than enforced thresholds/CI; browser-specific behavior (layout, touch, focus-visible, theme rendering) still relies on jsdom/RTL plus manual/headless verification. Static screenshots live in `docs/screenshots/`; the full-page and responsive checks behind them are documented in the verification records.

**Deployment / operations / testing:**

- Compose is a single-host demo stack: plain HTTP, no TLS/reverse proxy, no image digest pinning or scanning in CI, no multi-instance coordination, no metrics/tracing, no persistent storage; all state resets on restart. `VITE_API_BASE_URL` is baked at frontend build time, so changing backend URL/port requires rebuilding; host-port overrides need matching `CORS_ALLOWED_ORIGINS` and rebuild. The Compose stack's default ports (`8080`/`3000`) may conflict with other services; override as documented.
- **Cloud Run deployment is a manual demo deployment:** images are built locally for `linux/amd64` with Docker and pushed to Artifact Registry (`backend:v4`, `frontend:v9`; tags, not digest-pinned), then deployed with `gcloud`; there is no CI/CD, image scanning, custom domain, Cloud Armor/WAF, or monitoring/tracing setup. No budget alert was created (Cloud Billing Budget API is not enabled, so budgets were not independently listed). Both services are public (`allUsers` `run.invoker`); the backend relies solely on the application API key on `/api/v1/*` and `/health` is public. Secrets are in Secret Manager; rotating the key requires a new secret version **and** a new backend revision (existing instances can briefly serve the prior revision during rollout). `min-instances=0` means cold starts (first request slower, cache/limiter empty); `max-instances=3` caps instances/aggregate memory and makes cache/rate-limit state instance-local. If the frontend/backend URLs change, rebuild the frontend with the new `VITE_API_BASE_URL` and update `CORS_ALLOWED_ORIGINS`; changing the backend URL also requires rebuilding the frontend. Cloud Run's edge intercepts exact `/healthz`, so use `/health`. The GCP project (`blissful-epoch-495813-j7`) and these resources (two services, Artifact Registry images, one secret, two runtime SAs) remain deployed and may incur minimal ongoing storage/request costs.
- Building images requires network access for base images and Go/npm dependencies on first build. Docker verification used Docker CLI 27.2.0/engine 20.10.17 + Compose 2.10.2; newer Compose versions may format the required-variable error differently.
- Test coverage gaps by design: defensive tokenizer branches, OS `main`/real-signal/external-close/10s-timeout edges, frontend defensive/UI branches not hit in jsdom (96.61% statements / 91.40% branches; 100% functions), fuzz seed corpora are limited (extended fuzzing optional), no load/soak testing. `cmd/server` coverage is 84.6%. Reports are committed snapshots without thresholds or CI enforcement.

**Suggested next steps:** replace the shared browser key with a server-side proxy/BFF + proper user auth (Cloud Run already provides TLS); add edge rate limiting/WAF (e.g. Cloud Armor) and budget/monitoring alerts; pin/scan container images and add CI/CD (tests, race, fuzz smoke, amd64 image build/scan, deploy, browser E2E); optionally add configurable cache TTL/cap + metrics and an error boundary/fetch timeout; extend the expression language with matching backend/validator parity tests; add calculation history or shareable expressions only if product requirements call for them.

---

## Security notes

- **API key handling.** `CALCULATOR_API_KEY` is read at startup only; no default and no hardcoded key in source, Dockerfiles, Compose, deployment scripts, README, or frontend bundle. In the live Cloud Run deployment it lives only in Secret Manager (`calculator-api-key`) and is injected as a `secretKeyRef`; only the backend runtime service account has `secretmanager.secretAccessor`. Clients send it in `X-API-Key`; comparison is constant-time over SHA-256 digests; missing/invalid keys return the same `401`; key values are never logged (request logs record only method, path, status, bytes, duration, request ID, remote address). Keep env files out of version control and use a long random key anywhere the server is reachable. Retrieve the deployed key from Secret Manager out-of-band; never commit it.
- **The frontend API key is browser-visible; no key is bundled.** The frontend never reads the key from env/build config; the user enters it in the dialog; it is verified with `/api/v1/ping` and kept in `sessionStorage` for the tab session, then sent as `X-API-Key` only to `ping`/`calculate`. Anyone with browser/devtools/script access can read it; it is not a protected secret or production-grade auth. The live Cloud Run frontend is public and the backend is publicly reachable behind the shared key, so anyone who obtains the key can call `/api/v1/*` within the rate limit. The expected key never appears in public response bodies or response headers, CORS preflight headers, or logs, and no public endpoint exposes it. **A production deployment should not ship a shared key to browser users: use a server-side proxy/backend-for-frontend or another secure credential-management approach** (server-held credential, user sessions/OAuth/per-user tokens), with edge protections; the current shared-key flow is for demo/evaluation.
- **Docker/Cloud Run secrets.** `.env` files are git-ignored and excluded from build contexts (`.dockerignore`); Compose passes `CALCULATOR_API_KEY` to the backend at runtime only; Cloud Run injects it from Secret Manager only into the backend (`secretKeyRef`); the frontend build arg is only the public API URL; images, image config, frontend bundle, service spec, and logs contain no plaintext key. The backend runs as non-root uid `10001`; nginx serves static files only. The backend service account has only repo-reader + secret-accessor; the frontend service account has only repo-reader and no secrets. Avoid baking secrets into images or Compose defaults; keep production credentials server-side.
- **Frontend validation is usability, not security.** The browser checks syntax only and never evaluates; the Go API validates/authenticates every request independently (malformed JSON, invalid syntax, invalid keys, oversized bodies, malicious direct requests are all rejected regardless of UI). Never rely on client-side validation for access control/correctness.
- **Expression evaluation is not code execution.** Parsed by a small recursive-descent parser and evaluated over a float64 AST; no `eval`, shell, template expansion, or reflection. Request bodies are capped at 16 KiB and must be a single JSON object with a string `expression`; unknown fields/trailing data rejected.
- **Cache data:** stores only the exact expression string and finite `float64` result — no keys, headers, client IPs, or logs. Every lookup still requires auth and consumes quota; syntax validation precedes the cache; errors are never stored; no public cache/introspection endpoint. Memory is per-process/shared across clients and bounded by aggregate write volume over TTL + sweep lag; no hard cap — add an edge limit/cap for high-cardinality workloads. Cloud Run may run up to 3 instances, each with its own cache; restarts/cold starts clear it; instances do not share it.
- **Rate-limit scope/memory:** per direct client IP in process memory; no XFF trust; does not persist or coordinate across instances (Cloud Run can run up to 3 instances, each with its own bucket, so aggregate per-IP allowance can be up to ~3× and resets on restarts/cold starts); idle cleanup is opportunistic (bounded sweep window). Invalid-key attempts bypass the limiter (auth runs first) — protect credential guessing with edge rate limiting/WAF. Cache hits are rate limited; valid verification consumes a token from the same bucket. NAT/proxy clients share a quota; apply per-client limits at the edge.
- **Transport/deployment:** locally and in Docker Compose the Go server binds all interfaces on `PORT` over plain HTTP; the live Cloud Run services are exposed over Cloud Run-managed HTTPS/TLS, but there is no custom domain, WAF/Cloud Armor, or server-side credential proxy. The backend remains publicly reachable behind the app API key; `/health` and the static frontend are public. CORS is an explicit allowlist of the two exact frontend Cloud Run origins; no `*` in production. Error responses expose only stable codes/messages/positions (no stack traces/internals); panic and unexpected-error details are logged server-side only. Cloud Run's edge intercepts exact `/healthz`; health checks use `/health`.
- **Hardening still recommended:** images are not digest-pinned or scanned, there is no CI/CD pipeline or monitoring/tracing setup, and no budget alert is configured (Cloud Billing Budget API is not enabled; budgets were not independently listed). Failed-key attempts are not throttled (no WAF/Cloud Armor). The shared browser-held key is not production-grade auth; add a server-side proxy/BFF or secure credential management, user auth, edge throttling, TLS for any custom domain, pinned/scanned images, and observability before real production use.

---

## Troubleshooting

| Symptom | Fix |
| --- | --- |
| `go: command not found` | Install Go 1.24+ (`brew install go` on macOS) and reopen your terminal. |
| Vite fails with an unsupported Node version | `nvm use` (`.nvmrc` → Node 24) or install Node 24.15+ / Node 22.22.2+. |
| Vite exits because port 5173 is in use | Stop the process (`lsof -i :5173`) or run `cd frontend && npm run dev -- --port 5174`; then add that origin to `CORS_ALLOWED_ORIGINS`, update `VITE_API_BASE_URL` if needed, and restart the backend. |
| Backend exits with a missing `CALCULATOR_API_KEY` error | `backend/.env.example` ships the key empty. Generate one (`openssl rand -hex 24`), set it in `backend/.env` (or root `.env` for Compose), then restart (`make dev-backend`; `docker compose up -d --force-recreate backend`). The binary does not load `.env` itself; `make dev-backend` sources it. Legacy `API_KEY` variables are ignored. |
| API key rejected in the UI | Click **Update API key** (or enter the key in the dialog) and submit the key matching `CALCULATOR_API_KEY`; a rejected key is never stored and a calculation `401` removes the rejected session key. Restart the backend after changing its key. |
| API key dialog keeps appearing | The key lives in `sessionStorage` for the current tab/session; closing the session, opening a new independent tab/window, or clearing site data asks again (duplicating a tab may copy `sessionStorage`). In private/sandboxed contexts storage may be unavailable, so the key stays in memory only. |
| I closed the API key dialog and can't get it back | The initial setup dialog cannot be dismissed; reload and enter a valid key. When a key is configured, use **Update API key** (which can be cancelled with Cancel, the close icon, Escape, or clicking outside). |
| An invalid expression shows an error but no network request | Expected: the browser syntax validator blocked it. Fix the reported position; the Go API still rejects invalid direct requests. |
| A syntax-valid expression returns a backend 400 (e.g. `1 / 0`, `sqrt(-4)`, `10 ^ 309`) | Expected: the browser checks syntax only; division by zero, domain errors, and overflow are decided by Go and shown with message/HTTP/code. |
| The second identical request returns `"cached": true` (or cached results seem stale) | Expected: successful results are cached for 5 minutes by exact expression; errors are never cached; hits do not refresh TTL. |
| A repeated expression still gets `429`, or cache is cold after restart | Rate limiting runs before the cache and counts cached hits — wait for refill. Cache is per-process memory and empty after restart; whitespace/case variants are separate keys (`"2 + 2"` ≠ `"2+2"`). |
| A client rejects the extra `cached` field / expects 2-key body | Success responses always include `cached` (`true` on hit, `false` on fresh evaluation) alongside `expression` and `result`; error envelopes are unchanged. Clients should ignore unknown additive fields (the frontend does). |
| UI says it cannot reach the API | Start the backend; confirm `VITE_API_BASE_URL` (`frontend/.env` or Compose build arg) matches the published API URL; ensure the page origin is in `CORS_ALLOWED_ORIGINS`; restart Vite/rebuild frontend after env changes. |
| Browser reports a CORS error | Add the exact page origin to `CORS_ALLOWED_ORIGINS` (local dev `http://localhost:5173`; Compose default `http://localhost:3000`) and restart/recreate the backend. |
| Port 8080 is in use (local) | Set `PORT` in `backend/.env` and `VITE_API_BASE_URL` in `frontend/.env` to the new port; restart both. |
| `docker compose` fails with `CALCULATOR_API_KEY is required` (or reports a missing required variable) | Copy `.env.example` → `.env`, generate a key (`openssl rand -hex 24`), set `CALCULATOR_API_KEY=...`, and rerun. Compose refuses to start; the backend container also exits `1` if the key is blank. Older Compose versions may additionally print an "invalid interpolation format" line for `:?`; the required-variable error is the actionable one. |
| Docker ports 8080/3000 already in use | Set `BACKEND_PORT`/`FRONTEND_PORT` **and** matching `VITE_API_BASE_URL`/`CORS_ALLOWED_ORIGINS` in `.env`, then `docker compose up --build`; e.g. `BACKEND_PORT=18080`, `FRONTEND_PORT=13000`, `VITE_API_BASE_URL=http://localhost:18080`, `CORS_ALLOWED_ORIGINS=http://localhost:13000`. Rebuild the frontend when changing the URL. |
| Docker frontend loads but API calls fail / CORS errors | The browser requests `VITE_API_BASE_URL` directly; it must be reachable from the browser (not a container-internal name) and its origin must match `CORS_ALLOWED_ORIGINS`. If you changed ports/URL, rebuild the frontend (`docker compose build frontend`) and recreate the backend. Check `docker compose config`. |
| `docker compose build` fails pulling base images / Go/npm dependencies | First builds need network access to Docker Hub, the Go module proxy, and npm. Retry, check Docker/network/proxy settings, and ensure required images (`golang:1.24-alpine`, `node:24-alpine`, `nginx:1.27-alpine`, `alpine:3.21`) can be pulled. |
| Docker frontend returns `403` for static files | The frontend image normalizes static-file permissions (`chmod -R a+rX /usr/share/nginx/html`); if you customize the Dockerfile, preserve world-readable modes. Rebuild (`docker compose build frontend --no-cache`) if needed. |
| `docker compose up` reports frontend not starting | The frontend waits for the backend to be healthy (`/health`). Check `docker compose logs backend` for config/key errors and `docker compose ps` for health. |
| Rate limit hit while testing | Wait for refill (`RATE_LIMIT_REQUESTS` per `RATE_LIMIT_INTERVAL`, default 60/min) or raise values and restart/recreate; remember cached hits also count. Behind a shared IP/proxy other clients consume the same bucket. |
| `POST /api/v1/calculate` returns `400` | Read `error.code`/`error.message`: `invalid_expression` syntax; `division_by_zero`/`domain_error`/`numeric_overflow` evaluation; `inexact_result` non-representable integer literal/result below `1e21` (e.g. `9007199254740992+1`); `invalid_request` JSON/field shape. |
| `POST /api/v1/calculate` returns `415` or `413` | Send `Content-Type: application/json` (or omit it) and keep the body under 16 KiB. |
| Container logs/stop/cleanup | `docker compose logs -f backend`; `docker compose down` removes containers/network (in-memory cache/rate state is lost; images remain until removed with `docker image rm calculator-backend calculator-frontend`). |
| Cloud Run: `GET .../healthz` returns a Google 404 | Cloud Run's edge intercepts the exact `/healthz` path before the container. Use **`/health`** (`https://calculator-backend-175230600837.europe-west1.run.app/health` → `200 {"status":"ok"}`). `/healthz` remains a local/Compose alias. |
| Cloud Run: deployed UI rejects the API key / returns 401 | Enter the key from Secret Manager (not the old local key): `gcloud secrets versions access latest --secret=calculator-api-key --project=blissful-epoch-495813-j7`. If you rotated the key, roll a backend revision so `secretKeyRef: latest` picks up the new version, then use **Update API key**. |
| Cloud Run: browser reports a CORS error | The backend allows exactly the two frontend Cloud Run origins; make sure you open the deployed frontend URL (canonical or alias) and that it matches `CORS_ALLOWED_ORIGINS`. Update CORS with an env-vars YAML file and roll a backend revision; verify preflight without a key returns `204` with the origin. |
| Cloud Run: frontend loads but API calls fail | The API URL was baked into the frontend at build time (`VITE_API_BASE_URL`); confirm the deployed bundle targets the current backend URL (`calculator-backend-175230600837`). If the backend URL changed, rebuild/push the frontend with the new build arg and redeploy. |
| Cloud Run: backend revision fails to start with `exec format error` | The image was built for the wrong CPU architecture. Build with `docker build --platform linux/amd64 ...`; the Dockerfiles are multi-platform (`$BUILDPLATFORM` builds, target-platform runtimes). |
| Cloud Run: backend fails startup with secret/config errors | Check `gcloud run services describe calculator-backend --region=europe-west1` for the `secretKeyRef` and that `calculator-backend-sa` still has `roles/secretmanager.secretAccessor` on `calculator-api-key`; confirm the secret version is enabled and `CALCULATOR_API_KEY` is non-empty. Use `gcloud logging read` for startup logs. |
| Cloud Run: `gcloud run services update` fails with env var errors | `--update-env-vars` rejects commas in values (and comma-separated CORS origins need care); use `--env-vars-file=cors-env.yaml` with quoted YAML values. Keep the `--set-secrets` binding intact (the env-vars file only sets plain env vars). |
| Cloud Run: first request slow / cache or 429 behavior varies | Expected: services scale to zero (`min-instances=0`) and each of up to 3 instances has its own in-memory cache/rate limiter. Cold starts clear them; a request may land on another instance (cache miss or fresh bucket). Raise `--min-instances`/`--max-instances` only if cost tradeoff is acceptable; no Redis is used. |
| Cloud Run: how to inspect/rotate/clean up | `gcloud run services list --region=europe-west1`, `gcloud run revisions list --service=calculator-backend --region=europe-west1`, `gcloud run services logs read calculator-backend --region=europe-west1`, `gcloud secrets versions list calculator-api-key`. To stop everything: delete the two services, then remove the Secret Manager secret, Artifact Registry images/repo, and runtime service accounts. |
| Cloud Run: wrong key / 401 on browser request | Confirm the API key in the UI matches the latest Secret Manager version and that the backend revision uses `calculator-api-key:latest`; after rotation, old keys return `401` and the UI clears the rejected session key. |

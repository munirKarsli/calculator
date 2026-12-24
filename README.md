# Calculator

A full-stack expression calculator built as a technical assignment: a React + TypeScript + Vite + Tailwind CSS frontend and a Go + Chi REST API with a hand-written expression engine, API-key authentication, per-client-IP rate limiting, and a 5-minute in-memory result cache.

The browser sends expressions to the Go API, which validates, evaluates, and caches them. The frontend validates syntax locally for fast feedback (never evaluates math), prompts for an API key, verifies it with the API, and renders only results returned by the backend.

> **Quick links:** [Run locally](#5-installation) · [Run with Docker Compose](#run-with-docker-compose) · [API key authentication](#9-api-key-authentication) · [API reference](#11-api-endpoint-documentation) · [Curl examples](#12-example-curl-requests-and-responses) · [Tests](#13-how-to-run-backend-and-frontend-tests) · [Known limitations](#16-known-limitations)

## Table of contents

1. [Project overview](#1-project-overview)
2. [Technologies used](#2-technologies-used)
3. [Architecture and folder structure](#3-architecture-and-folder-structure)
4. [Prerequisites](#4-prerequisites)
5. [Installation](#5-installation)
6. [How to run the backend](#6-how-to-run-the-backend)
7. [How to run the frontend](#7-how-to-run-the-frontend)
- [Run with Docker Compose](#run-with-docker-compose)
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

- **Expression engine (Go, standard library only).** Hand-written tokenizer, recursive-descent parser, AST evaluator, and typed errors with `float64` semantics. Supports nested parentheses, operator precedence and associativity, unary minus, decimals, postfix percentage, exponentiation, and `sqrt`. Explicitly rejects invalid syntax, division by zero, domain errors, and overflow/non-finite results.
- **HTTP API (Go + Chi).** `POST /api/v1/calculate` evaluates expressions; `GET /api/v1/ping` verifies an API key; `GET /healthz` is a public liveness probe. All `/api/v1/*` routes require `X-API-Key` and are rate limited per direct client IP. Success responses carry `expression`, `result`, and `cached`; all errors share one JSON envelope.
- **In-memory result cache.** Successful results are cached for 5 minutes keyed by the exact expression, with `sync.RWMutex` concurrency safety and lazy/opportunistic expired-entry cleanup (no Redis, database, or external cache library).
- **React frontend.** Responsive, accessible calculator UI with free typing and a full keypad (digits, operators, parentheses, `sqrt(`, `%`, `^`), five examples, loading/error/result states, and a syntax-only validator that mirrors the Go parser's grammar, messages, and rune positions.
- **API key dialog and session.** On first use the app prompts for the API key, verifies it with `GET /api/v1/ping`, stores it in `sessionStorage` only after a successful `200 {"message":"pong"}`, and sends it as `X-API-Key` on both protected requests. A header indicator shows configured/required; **Update API key**, **Restore current key**, and calculation-`401` recovery are supported.
- **Docker Compose stack.** Multi-stage Dockerfiles build a static Go binary (non-root Alpine runtime) and a static frontend bundle served by nginx. `docker compose up --build` runs both services with health checks and runtime-injected configuration.

### Project status

All milestones are implemented and reviewed:

- Foundation, expression engine, API-key auth, rate limiting, frontend calculator, API key dialog/session flow, client-side syntax validation, in-memory result cache, and whole-project test/reliability hardening.
- Latest independent review: **signed off clean**. **22 Go test files (193 test functions + 2 fuzz targets)**, **98.7%** Go statement coverage (including **100%** of `httpapi`), and **523 frontend tests** across 110 shuffled runs; `-race`, `-shuffle`, fuzz, fresh-clone, real-browser, and Docker Compose verification all passed.
- No backend production bugs were found in the final review; the one runtime fix was rejecting unrepresentable/huge `Retry-After` hints on the frontend.
- This README's Docker section documents exactly what was built and verified; see [Run with Docker Compose](#run-with-docker-compose) for the verification record.

> **Security model in one sentence:** the frontend API key is **exposed to browser users** by design (it is a shared demo credential in `sessionStorage`); a production deployment should use a **server-side proxy / backend-for-frontend or another secure credential-management approach** instead of shipping a shared key to the browser. See [API key authentication](#9-api-key-authentication), [Known limitations](#16-known-limitations), and [Security notes](#security-notes).

---

## 2. Technologies used

| Layer | Technology | Notes |
| --- | --- | --- |
| Frontend | React 19, TypeScript 7, Vite 8 | Strict TypeScript (`noUncheckedIndexedAccess`, `exactOptionalPropertyTypes`, `noImplicitReturns`, `noUnused*`, `verbatimModuleSyntax`, `erasableSyntaxOnly`, `noFallthroughCasesInSwitch`); no `any` or non-null assertions in source. |
| Styling | Tailwind CSS 4 (`@tailwindcss/vite`) | Custom atmospheric styling, responsive layout, reduced-motion-safe spinner, visible focus states. |
| Backend | Go 1.24+ (verified with Go 1.27.5), Chi v5 | Standard library otherwise; single direct dependency (`github.com/go-chi/chi/v5`). |
| Expression engine | Hand-written tokenizer, recursive-descent parser, AST evaluator | Go standard library only; no `eval`, no parser library, no third-party math engine. |
| Browser validation | Hand-written tokenizer + iterative pushdown parser | Syntax only; mirrors Go grammar/messages/rune positions; no evaluation. |
| Result cache | `internal/resultcache` | In-memory, fixed 5-minute TTL, exact-expression keys, `sync.RWMutex`, lazy + opportunistic sweeps; injectable clock for tests. |
| Auth & rate limiting | `internal/auth`, `internal/ratelimit` | Constant-time SHA-256 key comparison; per-IP in-memory token bucket with idle cleanup. |
| Storage | None | No database, no Redis, no external cache; state is process memory (lost on restart, not shared across instances). |
| Frontend tests | Vitest 5, React Testing Library, jest-dom, jsdom | `fetch` mocked; no real network; deterministic random-free tests; shuffled-run verified. |
| Backend tests | Go standard `testing` package (`httptest`, `testing.F` fuzz) | No external test libraries; fake clocks and ephemeral loopback listeners. |
| Containers | Docker, Docker Compose v2, nginx 1.27 Alpine | Multi-stage builds; `golang:1.24-alpine`, `node:24-alpine`, `nginx:1.27-alpine`, `alpine:3.21`; backend runs as non-root uid 10001. |
| Tooling | Make, npm, OpenSSL | `make install`, `make dev-backend`, `make dev-frontend`, `make test`, `make test-backend-race`, `make test-backend-shuffle`, `make typecheck`, `make build`; `openssl rand -hex 24` for key generation. |

**Dependencies are intentionally minimal:** runtime dependencies are only `react` and `react-dom`; Go depends only on `chi`. Dev tooling is limited to Vite/Vitest, React Testing Library (and its required `@testing-library/dom` peer), jest-dom, jsdom, Tailwind, TypeScript, and React types. `@types/node` was removed after confirming the frontend config/source needs no Node globals (Vite/Vitest list it only as an optional peer). No coverage provider, ESLint stack, or test-only production seams were added.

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
│   ├── Dockerfile                  # multi-stage static Go build → non-root Alpine runtime
│   ├── .dockerignore               # excludes .env, bin/, test artifacts, .git
│   ├── .env.example                # backend env template (CALCULATOR_API_KEY left empty)
│   ├── go.mod
│   └── go.sum
├── frontend/
│   ├── public/                     # favicon.svg
│   ├── src/
│   │   ├── components/             # Calculator, ApiKeyModal, ErrorPanel, ExpressionInput, Keypad/KeyButton, ResultDisplay, examples, help, icons
│   │   ├── hooks/                  # useApiKey (session key + dialog), useCalculation (validation + request lifecycle)
│   │   ├── lib/                    # expressionValidator, apiKeyStorage, errors, examples
│   │   ├── services/               # calculatorApi: calculate + ping transport, X-API-Key, Retry-After, typed ApiError
│   │   ├── test/                   # Vitest setup (RTL cleanup, mock/env/storage isolation)
│   │   ├── App.tsx                 # page shell, key status/update, modal, footer disclosures
│   │   ├── main.tsx                # React root + StrictMode
│   │   └── index.css               # Tailwind entry
│   ├── Dockerfile                  # multi-stage Vite build → nginx static runtime
│   ├── nginx.conf                  # SPA fallback, /healthz, security headers, asset caching
│   ├── .dockerignore               # excludes .env, node_modules/, dist/, VCS
│   ├── .env.example                # VITE_API_BASE_URL only (no API key)
│   ├── package.json / package-lock.json
│   └── vite.config.ts / tsconfig*.json
├── docker-compose.yml              # backend + frontend services, health checks, runtime env wiring
├── .env.example                    # root Compose env template (empty CALCULATOR_API_KEY)
├── Makefile                        # install, dev, test, race, shuffle, typecheck, build
├── .gitignore                      # ignores .env*, node_modules, dist, binaries, coverage
├── .editorconfig
├── .nvmrc                          # Node 24
└── README.md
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
         ├─ GET /healthz ──────────────────────────────► health handler (public, no rate limit)
         └─ /api/v1 group
              └─ API-key auth → per-client-IP token bucket (in-memory, idle cleanup)
                   ├─ GET  /ping      ─────────────────► ping handler (verifies user-entered keys)
                   └─ POST /calculate ─────────────────► request validation → compile/syntax check
                                                         → cache lookup (hit: return cached:true)
                                                         → evaluate → cache store (success only)
                                                         → respond cached:false
```

The nginx frontend container only serves static files (plus `/healthz`); it does **not** proxy API calls or hold credentials. The browser calls the Go API directly at the URL baked into the bundle via `VITE_API_BASE_URL`, so that URL must be browser-reachable and its origin listed in `CORS_ALLOWED_ORIGINS`.

### Backend layers

Layers are deliberately separate so each concern can be tested and replaced independently:

- **`internal/calculator`** — the pure expression engine; imports only the Go standard library; knows nothing about HTTP, JSON envelopes, auth, caching, or rate limiting.
  - `token.go`: runes → tokens (numbers, operators, parentheses, `%`, `sqrt` identifier) with 1-based rune positions and lexical errors (invalid character, malformed number, literal overflow).
  - `ast.go`: plain AST nodes (number, unary, binary, postfix percent, `sqrt` call).
  - `parser.go`: recursive-descent parser enforcing precedence/associativity/syntax; performs no arithmetic.
  - `eval.go`: AST evaluator over `float64`; checks division by zero, sqrt domain, non-real powers, NaN, and overflow.
  - `errors.go`: typed `*calculator.Error` with stable `Code`, message, optional 1-based position.
  - `calculator.go`: `Compile(expression) (*Compiled, error)` tokenizes/parses only (syntax validation); `(*Compiled).Evaluate()` evaluates and normalizes `-0`; `Evaluate(expression)` remains a compile-then-evaluate wrapper.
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
5. **Evaluate** — walk the AST with `float64`. Division by zero → `division_by_zero`; negative sqrt/non-real power → `domain_error`; `±Inf` → `numeric_overflow`; `NaN` is never returned. Evaluation errors (`400`) and unexpected errors (`500`) are never cached.
6. **Store only on success** — write the successful result with a fresh 5-minute TTL (overwriting an expired entry). Hits do not refresh TTLs.
7. **Respond** — `{"expression": ..., "result": ..., "cached": true|false}` (same three keys for hits and misses), or the standard error envelope. No HTTP/JSON types exist inside the engine or cache package.

### Frontend structure

- **`src/services/calculatorApi.ts`** — the only network layer: `calculateExpression(expression, { apiKey, signal })` and `verifyApiKey(apiKey, { signal })`, both sending `X-API-Key` explicitly. Base URL read lazily from `VITE_API_BASE_URL` (trimmed; default `http://localhost:8080`). Verification succeeds only on HTTP 200 with `{"message":"pong"}`. Errors become typed `ApiError`s (`retryAfterSeconds` parsed from `Retry-After`, including safe-integer bounds); aborts propagate as `AbortError`; no arithmetic and no key in error messages.
- **`src/lib/expressionValidator.ts`** — syntax-only Go-parity tokenizer + iterative pushdown parser (no recursion/AST/evaluation), stack-safe for deep inputs, Go-compatible whitespace/identifiers/numbers/messages/1-based rune positions, literal overflow detection, and UTF-16 selection mapping for highlighting.
- **`src/lib/apiKeyStorage.ts`** — `sessionStorage`-only storage (`calculator.api-key`, trimmed; never `localStorage`/cookies; storage failures degrade to in-memory); only written after server verification.
- **`src/lib/errors.ts`** — maps `ApiError`, validation issues, and empty input to display-ready `{ tone, title, message, hint?, code?, status?, inputInvalid, position?, selection? }`; prototype-safe constraint lookup; `inputInvalid` only for expression-caused failures.
- **`src/hooks/useApiKey.ts`** — session key + dialog state: reads `sessionStorage` on load (no stored key → dialog opens with no network; stored key → no dialog/mount ping), opens update mode prefilled, clears the stored key and reopens with an "API key rejected" error on calculation `401`, and stores only after successful verification.
- **`src/hooks/useCalculation.ts`** — idle → loading → success | error; validates syntax first, aborts/stales in-flight requests on new submit/reset/unmount, routes `401` to the key dialog (no inline duplicate, no auto-retry), and clears stale state on key changes.
- **`src/components/`** — accessible non-dismissible `ApiKeyModal` (password + reveal, focus trap, inert background, scroll lock, focus restore, `aria-busy` verifying state, **Submit & verify**, update-mode prefill + **Restore current key**), shared `ErrorPanel`, `Calculator` (expression/caret/keypad/submit/keyboard/touch), `ExpressionInput`, `Keypad`/`KeyButton`, `ResultDisplay`, `ExampleExpressions`, `CalculatorHelp`, `Kbd`, `Icons`.
- **`src/App.tsx`** — page shell, header API-key status (**API key configured** / **API key required**) + **Update/Set API key**, calculator workspace, examples/help rail, session-key disclosures, and modal mounting keyed by request id.
- **`src/lib/examples.ts`** — five example expressions as pure data; no precomputed results.

**No client-side math; syntax validation only.** The browser tokenizes/validates the grammar so obvious mistakes never make a request, but performs no arithmetic and has no evaluator/AST/`eval`/`new Function` or precomputed results. Semantic failures (`1/0`, `sqrt(-4)`, `10^309`, `(-8)^(1/3)`) deliberately reach the Go API, which validates independently and is the source of truth. Frontend validation is a usability aid, not a security boundary.

---

## 4. Prerequisites

| Requirement | Version / notes |
| --- | --- |
| **Go** | **1.24 or newer** (`go.mod` declares `go 1.24.0`; verified with Go **1.27.5**). |
| **Node.js** | **24.15+** (24 LTS; verified with **24.22.3**) or **22.22.2+** (22 LTS). `.nvmrc` selects Node 24; `package.json` `engines` is `^22.22.2 \|\| ^24.15.0 \|\| >=26.0.0`. |
| **npm** | Ships with Node.js. |
| **OpenSSL** | Used to generate a random API key (`openssl rand -hex 24`); any strong random source works. |
| **make** | Optional convenience wrapper; plain commands are documented throughout. |
| **Docker + Docker Compose v2** | Optional for the container workflow. Verified with Docker CLI **27.2.0** / Docker Desktop engine **20.10.17** and Docker Compose **v2.10.2**. Requires network access to pull base images (`golang:1.24-alpine`, `node:24-alpine`, `nginx:1.27-alpine`, `alpine:3.21`) and dependencies during the first build. |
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
curl -sS http://localhost:8080/healthz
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
- Health is public at `/healthz`; `/api/v1/ping` requires `X-API-Key` and is the endpoint the frontend uses to verify a key.
- If the API is behind a reverse proxy or on an untrusted network, terminate TLS and add edge rate limiting there; the server itself speaks plain HTTP. See [Security notes](#security-notes).

---

## 7. How to run the frontend

```bash
make dev-frontend
```

This runs Vite at `http://localhost:5173` (strict port). In a second terminal, with the backend running:

1. Open <http://localhost:5173>.
2. On first use, the **API key dialog** opens automatically. Paste the key from `backend/.env` (`CALCULATOR_API_KEY`) and click **Submit & verify**. The app verifies it with `GET /api/v1/ping`; only a `200 {"message":"pong"}` closes the dialog and stores the key in `sessionStorage`.
3. The header shows **API key configured** plus **Update API key**. Type an expression (for example `(5 + 3) * 2`) or click an example; the browser checks syntax locally and sends valid expressions to `POST /api/v1/calculate` with `X-API-Key`.
4. **Update API key** opens a prefilled dialog with **Restore current key**; a failed replacement never overwrites the stored key, and calculation `401` clears the session key and reopens the dialog with an "API key rejected" message.

Without `make`:

```bash
cd frontend
cp .env.example .env      # only VITE_API_BASE_URL is needed
npm install
npm run dev
```

The frontend expects the API at `VITE_API_BASE_URL` (default `http://localhost:8080`, set in `frontend/.env`). The page origin must be listed in the backend's `CORS_ALLOWED_ORIGINS` (defaults include `http://localhost:5173` and `http://127.0.0.1:5173`). Restart the backend after changing CORS and Vite after changing `VITE_API_BASE_URL`.

> **Browser-visible API key — important for production:** the key is entered by the user, sent from the browser, and kept in `sessionStorage`. Anyone with access to the browser, its devtools, or script running on the page can read it. It is a **demo/shared credential**, not secure for production. A production deployment should not give a shared API credential to browser users: put the calculator/credential behind a **server-side proxy or backend-for-frontend** that holds the credential server-side and authenticates users properly (sessions, OAuth/OIDC, per-user tokens), or use another secure credential-management approach. See [API key authentication](#9-api-key-authentication), [Known limitations](#16-known-limitations), and [Security notes](#security-notes).

For a static deployment, build with `VITE_API_BASE_URL` set to the public API origin (`npm run build`), serve `dist/` from any static host (the Docker frontend uses nginx), and add that host's origin to `CORS_ALLOWED_ORIGINS`. The API key is never a build-time variable.

---

## Run with Docker Compose

The repository includes a complete two-service Compose stack:

| File | Purpose |
| --- | --- |
| `backend/Dockerfile` | Multi-stage build: `golang:1.24-alpine` compiles a static binary; `alpine:3.21` runtime runs `/app/server` as non-root uid `10001`, with a `/healthz` health check. No `.env`/secret is copied. |
| `frontend/Dockerfile` | Multi-stage build: `node:24-alpine` runs `npm ci` + `npm run build` with `VITE_API_BASE_URL` build arg; `nginx:1.27-alpine` serves the static bundle. No Node toolchain or secret in the final image. |
| `frontend/nginx.conf` | SPA fallback (`try_files … /index.html`), `/healthz`, security headers (`X-Content-Type-Options`, `X-Frame-Options`, `Referrer-Policy`), gzip with `Vary: Accept-Encoding`, long-lived caching for hashed assets, no-cache for `index.html`. |
| `docker-compose.yml` | `backend` + `frontend` services, health checks, `depends_on: service_healthy`, runtime env injection, published ports, build arg for the API URL. |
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
- **Backend API:** <http://localhost:8080> — `curl http://localhost:8080/healthz` → `{"status":"ok"}`.

Useful commands:

```bash
docker compose ps                  # service/health/port status
docker compose logs -f backend     # structured API request logs (no keys/expressions)
docker compose logs -f frontend    # nginx access/error logs
docker compose down                # stop and remove containers + network (in-memory cache/rate state is lost)
docker compose up -d --build       # rebuild and run detached
```

### Configuration and port overrides

Defaults (also documented in [Required environment variables](#8-required-environment-variables)):

| Compose variable | Default | Effect |
| --- | --- | --- |
| `CALCULATOR_API_KEY` | **required, no default** | Passed to the backend container at runtime only. Compose refuses to start without it; the backend also exits with a clear error if blank. |
| `BACKEND_PORT` | `8080` | Host port published to container port `8080`. The Go server always listens on `8080` inside the container. |
| `FRONTEND_PORT` | `3000` | Host port published to nginx port `80`. |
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
- API checks against the running containers: `/healthz` `200 {"status":"ok"}`; `ping` with `X-API-Key` `200 {"message":"pong"}`; calculate miss `{"expression":"(5 + 3) * 2","result":16,"cached":false}` then hit `"cached":true`; no key `401`; CORS actual response and preflight (`204`, `Access-Control-Allow-Origin: http://localhost:13000`, allowed headers/methods) correct.
- Real-browser check (headless Chrome against the nginx-served frontend, **10/10 checks**): fresh session prompts for the key and makes no mount request; key verification succeeds against the containerized API; nested-parentheses expression `((2 + 3) * 4)` evaluates to `20` via the API with `X-API-Key`; second submit succeeds; local `2 + @` validation blocks the request with the Go-compatible error; all preflights are `204`; favicon and assets return `200`; no external requests, console errors, or exceptions; key absent from visible DOM.
- Image/log isolation checks: no API key in either image's config or filesystem; no `.env` in images; frontend bundle contains `http://localhost:18080` (build arg applied) and no key; backend runs as uid `10001`; container logs contain no key, `X-API-Key`, expressions, or errors.
- One issue was found and fixed during this verification: static files copied with restrictive host permissions (e.g. `favicon.svg` mode `600`) returned `403` from the nginx worker; the frontend Dockerfile now runs `chmod -R a+rX /usr/share/nginx/html`, and favicon/assets return `200`.
- A **fresh clone of the committed tree** was then verified from scratch: `make install`, `make test` (Go + 523 Vitest + typecheck), and `make build` passed locally; `docker compose up -d --build` built both images from committed files only, both services reached `healthy`, API miss→hit/CORS, favicon/static headers, and image/log secret-isolation checks passed, and the same real-browser suite passed **10/10** (`((2 + 3) * 4)` → `20`, local validation, preflights, favicon, no leaks/errors).
- The Compose stack was stopped and removed after verification (`docker compose down`); the default-port configuration is validated by `docker compose config`, while the live runs used the overrides above.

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

### Changing/rotating the key

1. Generate a new key (`openssl rand -hex 24`).
2. Update `CALCULATOR_API_KEY` in `backend/.env` (local) or root `.env` (Compose), then restart the backend (`make dev-backend`; `docker compose up -d --force-recreate backend`).
3. In the browser use **Update API key** and verify the new key; the old key is immediately rejected (`401`). A calculation `401` clears the stale session key and reopens the dialog.

---

## 9. API key authentication

### Mechanism

- The expected key is read at startup from `CALCULATOR_API_KEY` only. There is **no default, no hardcoded key, and no public endpoint that exposes it**; missing/blank configuration refuses startup.
- Clients send the key in the **`X-API-Key`** request header on both protected endpoints (`GET /api/v1/ping`, `POST /api/v1/calculate`). `GET /healthz` is public and key-independent.
- Comparison is constant-time over SHA-256 digests (`subtle.ConstantTimeCompare`). Missing and invalid keys return the **identical** `401` envelope, so callers cannot distinguish "no key" from "wrong key". An empty configured key fails closed (all requests rejected).
- If multiple `X-API-Key` headers are sent, only the first value is used; a later valid duplicate cannot rescue a wrong/empty first one. Keys are matched exactly (the configured key is trimmed at startup; request values are not normalized). Header-name lookup is case-insensitive as usual HTTP.
- Authentication runs **before** rate limiting and body parsing: unauthenticated requests return `401`, carry no `X-RateLimit-*` headers, and consume no quota. Every protected request must carry a valid key, including cache hits, and `/api/v1/ping` shares the per-IP bucket with `/api/v1/calculate`.
- Keys are never placed in URLs/query strings, response bodies or response headers, CORS preflight headers, cookies, error messages, or logs (clients send the key in the request's `X-API-Key` header). Request logs record only method, path, status, bytes, duration, request ID, and remote address.

### Frontend flow

1. On load, a key is read from `sessionStorage` (`calculator.api-key`). A stored key means **no dialog and no mount-time network request**; no stored key opens the initial dialog automatically.
2. The dialog uses a password input (with show/hide), rejects empty/whitespace locally with no request, and sends the key to `GET /api/v1/ping` in `X-API-Key`.
3. Only HTTP `200` with the exact body `{"message":"pong"}` verifies the key: it is stored in `sessionStorage` and the dialog closes. `401`, `429`, `500`, network failures, and malformed `2xx` bodies keep the dialog open with specific guidance and never store the key.
4. **Update API key** opens a prefilled dialog; a failed replacement keeps the old stored key; **Restore current key** refills/clears errors without closing or requesting; submitting verifies the key before closing.
5. A calculation `401` clears the stored key, opens the dialog with an "API key rejected" error, preserves the typed expression, and does **not** auto-retry. Re-verifying allows resubmission.
6. The dialog is intentionally non-dismissible (no Cancel/Escape/backdrop close) and traps focus with an inert background; only successful verification closes it.
7. The key is sent explicitly on every protected request. It is never read from environment variables, never compiled into the bundle, never included in error messages, and never rendered as visible text outside the key field; the dialog masks it by default (the reveal toggle shows it only at the user's request), and it is held in that field while the dialog is open and in `sessionStorage` after verification (both readable via browser/devtools, as warned).

### Browser exposure and production deployment

> **The frontend API key is exposed to browser users.** A shared API key entered in the UI and kept in `sessionStorage` can be read from devtools, browser storage, network traffic, or any script running on the page. It is visible to every user of the app and disappears only when the browser session ends. This design is suitable for a **demo/technical evaluation**, not for production security.

A production deployment should **not** distribute a shared API credential to browser users. Instead:

- Put the calculator API behind a **server-side proxy / backend-for-frontend (BFF)** that holds the upstream API credential server-side and authenticates/authorizes users with proper sessions, OAuth/OIDC, or per-user tokens; the browser talks to the proxy over TLS, and the proxy injects the upstream credential.
- Alternatively use another secure credential-management approach (per-user API keys issued and revocable by an identity service, workload identity, or a secrets manager accessed server-side).
- Enforce authentication and rate limiting at the server/edge (including throttling failed credential attempts), use HTTPS/TLS, and never ship a shared secret in a frontend bundle or `VITE_*` variable.

The current code keeps the key out of the bundle, env, logs, URLs, and server logs, and verifies it before storing — but that does not make a browser-held shared key secret. See [Known limitations](#16-known-limitations) and [Security notes](#security-notes).

### Key rotation

Update `CALCULATOR_API_KEY` in `backend/.env` or root `.env`, restart/recreate the backend, then use **Update API key** in the app. Chrome/other clients holding the old key receive `401` and are prompted to re-enter the new one.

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
- **Exemptions:** `/healthz` and allowed-origin CORS preflight (`OPTIONS` with `Access-Control-Request-Method`) are answered before auth/rate limiting and are not counted. Methods outside Chi's recognized set (e.g. `BREW`) are rejected with `405` before group middleware.
- **Scope/limits:** per process; resets on restart and is **not shared across instances**. `/api/v1/ping` and `/api/v1/calculate` share one bucket per IP. Failed API-key attempts are **not** rate limited because auth runs first — protect credential guessing at the edge (see [Known limitations](#16-known-limitations)).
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

Compose passes `RATE_LIMIT_REQUESTS`/`RATE_LIMIT_INTERVAL` from root `.env` to the backend. Invalid values fail startup with a clear configuration error. `GET /healthz` remains available while a client is limited. For manual testing, lower the limit and restart (`make dev-backend` or recreate the Compose backend). The `X-RateLimit-Remaining`/`Retry-After` headers show current state; see [Example curl requests and responses](#12-example-curl-requests-and-responses) for a verified `429`.

---

## 11. API endpoint documentation

Base URL: `http://localhost:8080` for local dev and Docker defaults (`http://localhost:18080` in the overridden Compose verification). All responses that carry a body are JSON (`Content-Type: application/json`, `X-Content-Type-Options: nosniff`); allowed-origin CORS preflights are `204` with an empty body. Header names are case-insensitive.

| Method | Path | Auth | Rate limited | Success response |
| --- | --- | --- | --- | --- |
| `GET` | `/healthz` | Public | No | `200 {"status":"ok"}` |
| `GET` | `/api/v1/ping` | `X-API-Key` | Yes | `200 {"message":"pong"}` |
| `POST` | `/api/v1/calculate` | `X-API-Key` | Yes | `200 {"expression":"...","result":16,"cached":false}` |

`GET /api/v1/ping` is a protected connectivity probe and the endpoint the frontend uses to verify a user-entered key: `200 {"message":"pong"}` means accepted, `401` missing/invalid, `429` rate limited. `POST /api/v1/calculate` evaluates an expression and serves a cached result for the same exact expression when available. There is no dedicated/public verification route and no public endpoint exposes the expected key.

### `GET /healthz`

Public liveness probe; independent of auth, rate limiting, cache, and config beyond startup. Returns `200 {"status":"ok"}`. Used by Docker/Compose health checks.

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
- Response echoes the decoded `expression` as submitted (whitespace preserved; JSON escapes decoded) and returns `result` as a `float64` JSON number. `-0` is normalized to `0` on both cached and fresh results. `cached` is always present on success (`true` only on a cache hit).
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
| `0.1 + 0.2` | `0.30000000000000004` | Raw `float64` (IEEE 754); no rounding |
| `sqrt(sqrt(16))` | `2` | Nested square roots |

Semantics and limits:

- **Numbers** are plain decimal literals (`42`, `3.14`, `.5`, `5.`). Scientific notation (`1e3`), thousands separators, and hex are rejected. A literal that rounds to a finite `float64` (up to `MaxFloat64`) is accepted; a literal above that range (including the halfway tie at the top) returns `numeric_overflow`; extremely small subnormal literals underflow to `0` per IEEE 754. Arithmetic rounding applies too: `MaxFloat64 + 1` rounds to finite `MaxFloat64`, while `MaxFloat64 * 2` overflows.
- **Whitespace** (spaces, tabs, newlines, Unicode whitespace) is ignored between tokens; the response echoes it unchanged.
- **Unary minus only.** Unary plus is unsupported (`+5`, `2++3` invalid; `2+-3` and `2--3` valid). Chained unary minus allowed.
- **No implicit multiplication** (`2(3)`, `2sqrt(9)` invalid; write `2 * (3)`).
- **`%` is percentage, not modulo.** `5 % 2` is invalid; `5 + 50%` = `5.5`, `200 * 10%` = `20`.
- **`sqrt` is the only function**, case-sensitive, parentheses required (`sqrt 9`, `SQRT(9)`, `sin(1)` invalid).
- **Exponentiation edge cases:** `0 ^ 0` = `1`; `0` to a negative power → `division_by_zero`; negative bases require an integer-valued `float64` exponent (`(-2)^3` = `-8`); non-integer exponents on negative bases (`(-2)^0.5`, `(-8)^(1/3)`) → `domain_error`.
- **No `NaN`/infinity is returned.** Division by zero → `division_by_zero`; negative sqrt/non-real power → `domain_error`; overflow (`10 ^ 309`, `10 ^ 308 * 10`, `Max*2`) → `numeric_overflow`. Results use `float64`; no arbitrary precision or rounding controls.
- **Not supported (by design):** other functions/constants, factorials, modulo, implicit multiplication, unary plus, scientific notation, arbitrary-precision arithmetic.
- **Browser-side syntax check:** the frontend mirrors tokenizer/parser rules (whitespace, identifiers, decimals, precedence, positions, messages) to block malformed input before a request; it never evaluates. Well-formed expressions that fail mathematically still reach the Go engine, which validates independently.

### Caching

Successful calculation results are cached **in process memory** for **5 minutes** (fixed `resultcache.DefaultTTL`; no environment variable, Redis, database, or external cache library). Each server process has its own cache, lost on restart and not shared across instances.

- **Key:** the exact decoded expression string — no whitespace, case, or formatting normalization. `"2 + 2"`, `"2+2"`, and `" 2 + 2 "` are independent entries; a hit echoes the current request expression. No single-flight: concurrent cold requests for the same expression may all evaluate and report `cached:false`; completed results are shared with later requests.
- **What is stored:** only successful results (a finite `float64` returned after evaluating a syntactically valid expression). Invalid JSON/requests, syntax/lexical errors (including literal overflow), division by zero, domain errors, and evaluation overflow are **never cached**; repeating them repeats the error and never returns a cached success. The cache stores only the expression key and result number — no API keys, headers, client IPs, or logs.
- **TTL and expiration:** an entry is valid while `now < storedAt + 5m` and expired at exactly `now >= storedAt + 5m`; expired entries are treated as misses. Hits **do not** refresh the TTL. A new successful evaluation after expiry stores a fresh 5-minute entry. A hit returns `"cached": true`; a miss evaluates and returns `"cached": false`.
- **Ordering:** authenticate → rate limit → content-type/body/JSON validation → syntax compile/validate → cache lookup → (hit return) → evaluate → store success → respond. Even a cached expression still requires a valid key, consumes rate-limit quota (`429` when exhausted), and fails `400` if syntactically invalid. Caching only skips evaluation for valid, already-cached expressions.
- **Cleanup and memory:** lazy and unsupervised — no background goroutine and no `Close`. Reading an expired entry deletes it and returns a miss. A full sweep deletes all expired entries on writes (`Set`) and on cache misses/expired lookups, at most once per `min(TTL, 1m)` (once a minute at default TTL); valid hits never sweep and unexpired entries are never evicted. An idle cache or all-hit workload may retain expired entries until the next write, miss, or expired lookup; there is **no hard entry cap or LRU eviction**. Memory is bounded by aggregate write volume over `TTL + sweep lag`; per-IP limits bound each client's write rate, but the cache is shared across clients and many IPs or a raised limit can retain more entries. Restart clears everything.
- **Concurrency:** `sync.RWMutex`; valid hits take only the read lock and return without mutating; writes, misses, expired deletions, and sweeps take the write lock. A miss releases the read lock before taking the write lock; each operation reads the injectable clock once. Expiry/cleanup is tested deterministically with a fake clock, not real waits.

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
| `401` | `unauthorized` | Missing or invalid `X-API-Key`; no rate-limit headers, no quota consumed. |
| `404` | `not_found` | No route matches the path. |
| `405` | `method_not_allowed` | Path exists, method does not; known paths include `Allow` (e.g. `GET` for ping, `POST` for calculate). |
| `413` | `payload_too_large` | Request body exceeds 16 KiB. |
| `415` | `unsupported_media_type` | Explicit `Content-Type` other than `application/json`. |
| `429` | `rate_limit_exceeded` | Client IP bucket empty; see `Retry-After` and `X-RateLimit-*`. |
| `500` | `internal_error` | Unexpected server error; details logged, never returned. |

Error messages include a 1-based character position when tied to a token/operator (e.g. `Division by zero at position 3`); whitespace-only input reports `Expression is empty`. No `eval` or code execution occurs in parsing. Unknown paths/wrong standard methods under `/api/v1` run auth and rate limiting first (so an unauthenticated unknown `/api/v1` path → `401`, and an exhausted client → `429` before `404`/`405`/`400`). Extension methods (`BREW`) bypass group middleware via Chi and return `405` (see endpoint rules).

### CORS

The API allows browser requests from origins listed in `CORS_ALLOWED_ORIGINS` (exact match; `*` wildcard supported for local experimentation). Preflight (`OPTIONS` with allowed `Origin` and `Access-Control-Request-Method`) is answered before auth/rate limiting with `204` and:

- `Access-Control-Allow-Origin`: request origin
- `Access-Control-Allow-Methods`: `GET, POST, OPTIONS`
- `Access-Control-Allow-Headers`: `Content-Type, X-API-Key`
- `Access-Control-Max-Age`: `600`
- `Vary: Origin`

Allowed actual responses (including errors `400`, `401`, `413`, `415`, `429`, `500`) also carry `Access-Control-Allow-Origin`, `Vary: Origin`, and `Access-Control-Expose-Headers: Retry-After, X-RateLimit-Limit, X-RateLimit-Remaining, X-Request-Id` (so the browser can read `Retry-After` on `429`). Disallowed origins receive no CORS headers. Compose defaults to the frontend origin `http://localhost:3000`; local dev defaults to `http://localhost:5173`.

---

## 12. Example curl requests and responses

> Replace `<your-generated-key>` with the key from `backend/.env` / root `.env`. Never commit real keys or paste them into shared logs. Responses below were captured against a freshly started backend; `Date`, `X-Request-Id`, and exact rate-limit remaining values vary per request/run. The capture run used `RATE_LIMIT_REQUESTS=10` and `RATE_LIMIT_INTERVAL=1m` so the examples fit in one bucket — with the default 60/minute, `X-RateLimit-Limit` is `60` and remaining starts at `59`. Response header names are case-insensitive (`X-Ratelimit-*` is Go's canonical wire spelling of `X-RateLimit-*`).

```bash
export API_BASE='http://localhost:8080'        # http://localhost:18080 in the overridden Compose run
export API_KEY='<your-generated-key>'
```

### Health check (public, no key)

```bash
curl -i "$API_BASE/healthz"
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

For Compose defaults, use `Origin: http://localhost:3000` (or the configured `CORS_ALLOWED_ORIGINS`). Actual allowed responses (including `200`, `400`, `401`, `429`) carry `Access-Control-Allow-Origin` plus `Access-Control-Expose-Headers`.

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
(cd frontend && npm test)                          # Vitest (523 tests, mocked fetch)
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
- Frontend tests live in `App.test.tsx` and `src/{services,lib}/*.test.ts`; they use Vitest + React Testing Library + jest-dom + jsdom with strict `mockBackend`/`fetchMock` helpers that reject unexpected requests.
- For deterministic runs after changes, run `make test-backend-race`, a few `go test -shuffle=on` seeds, and several frontend shuffle seeds (e.g. `--sequence.seed=16`, `43`, `1`).
- A fresh clone check was performed: `make install`, `make test` (Go + 523 Vitest + typecheck), `make test-backend-race`, `make test-backend-shuffle`, `make build`, and empty-key startup refusal all pass.
- Docker builds/tests were run after the test suite; the container setup does not change the test suites or counts above.
- `go test -fuzz` may write corpus artifacts under `testdata/fuzz`; none are committed.

---

## 14. Test coverage information

### Summary

| Area | Tests | Coverage / evidence |
| --- | --- | --- |
| **Backend (Go)** | **22 test files; 193 test functions + 2 fuzz targets** | **98.7% of statements overall**. `auth`, `config`, `httpjson`, `ratelimit`, `resultcache`, **`httpapi` = 100%**; `calculator` 99.2%; `cmd/server` 84.6% (process/lifecycle paths covered by tests + live smoke). |
| **Frontend (Vitest/RTL)** | **523 tests** in 5 files: App 104, API service 104, error mapping 48, expression validator 256, API key storage 11 | Behavioural/contract coverage of every checklist area; no frontend coverage provider was added (see notes). |
| **Stability** | `-race`, `-shuffle`, repeated runs, fuzz | `go test -race`, shuffled seeds, repeated stress, fuzz targets (`FuzzEvaluate`, `FuzzCalculateHandler`), 110/110 frontend shuffled runs (seeds 1–100 + 16/43 ×5), fresh-clone verification. |
| **Live verification** | Temporary review probes (not committed CI) | 80/80 real-browser E2E (local backend), 5/5 live rate-limit UI (**429** hint/chips/key retention/retry), Docker Compose stack 10/10 browser + API/image/log checks; reviewer independent: 100/100 shuffled seeds, 23/23 live API probes, 15/15 browser checks, mixed-concurrency/ordering/500 probes, fuzz runs. |

Coverage commands:

```bash
cd backend && go test -count=1 -coverprofile=cover.out ./... && go tool cover -func=cover.out
# or per package: go test -cover ./...
```

**Uncovered Go code (intentional, not padded):** defensive tokenizer branches unreachable for scanner-validated text, AST marker methods (never called), `cmd/server` `main`/real OS-signal/`serve` external-close/10s-timeout edges covered by lifecycle seams + live smoke, and the non-engine `500` helper is tested directly (`httpapi` 100%). No production seams or abstractions were added just to raise coverage. The frontend has no coverage provider dependency; tests were audited branch-by-branch instead.

### What is covered

**Backend — expression engine** (Go stdlib `testing` + `FuzzEvaluate`):

- Tokenizer: numbers/decimals, operators, parentheses, `%`, `sqrt`, Go whitespace, positions; invalid characters/numbers, invalid UTF-8/NUL/non-ASCII digits, huge/16,000-digit literals, exact `float64` boundaries (literal rounding to `MaxFloat64` accepted; halfway tie/above → `numeric_overflow`).
- Parser: AST shapes proving precedence/associativity (`1 + 2 * 3`, `2 ^ 3 ^ 2`, `-2 ^ 2`, `10 - 3 - 2`, `8 / 4 / 2`, `50%`, `sqrt(9)`), syntax errors, incomplete expressions, mismatched parentheses, positions; no evaluation in parser tests.
- Evaluator/`Evaluate`: all supported operations, nested parentheses, precedence, associativity, unary minus, decimals, whitespace, `sqrt`, percentages (chains, `%` vs `^`, `(1/0)%` error propagation), negative bases, combined expressions, negative zero; division by zero, negative sqrt, non-real powers, `0 ^ -1`, huge literals, overflow, empty/incomplete/invalid input, unsupported syntax; exact `MaxFloat64` boundaries (`Max+1` finite; `Max*2`, `Max*1.5`, `Max/0.5`, `Max+Max`, `Max^2` overflow at operator position; `Max*1`, `Max/2`, `sqrt(Max)` finite); near-body-limit deep nesting (8,000 parens, 16,000 unary minuses, 1,000 nested `sqrt`, 8,000 terms, 400 `%`); defensive foreign AST handling.
- `Compile` / `(*Compiled).Evaluate`: syntax/lexical errors fail at compile time; semantic errors deferred to `Evaluate`; nil/zero compiled values fail closed; compiled expressions reusable and concurrent-safe; `Compile`+`Evaluate` and `Evaluate` wrapper match prior behavior on results, errors, positions, and `-0` normalization (309-expression baseline differential: 0 mismatches).
- `FuzzEvaluate`: seed corpus runs under `go test`; arbitrary input must never panic, every error must be `*calculator.Error`, every success finite. Optional extended fuzz run verified (~1.5M execs in 5s).

**Backend — HTTP layer, auth, rate limiting, cache, concurrency**:

- Config: defaults, custom values, invalid ports/rate values, legacy env ignored, CORS parsing; no secret in errors.
- Auth: missing/empty/wrong/prefix/suffix/case-wrong keys, header-name casing, duplicate `X-API-Key` first-wins, padded/embedded spaces, 4096-byte exact keys, off-by-one/8192-byte wrong keys, empty configured key fail-closed, identical `401` with no quota, key never logged/exposed (responses, headers, CORS preflight, panic/500 paths, logs, query-only keys), no public verification endpoint, health public.
- Rate limiter: capacity/refill with injected clock (including backward jumps), per-key isolation, same-IP/different-port sharing, IPv4/IPv6, idle cleanup/concurrent cleanup, `Retry-After` rounding/overflow/proportions, middleware headers/`429`, exact 60/min default, HTTP concurrency across clients, ordering vs auth/routing.
- Handlers/router: health/ping/auth/CORS/`404`/`405`+`Allow`/protected-method/extension-method behavior; shared error-envelope matrix (`400/401/404/405/413/415/429/500`, content-type, nosniff, CORS, no leaks); calculate validation (malformed/missing/null/empty/wrong-type, unknown/trailing/duplicate fields, content-type variants, whitespace body, invalid UTF-8/lone surrogates/valid pairs, 16 KiB boundary/oversized/chunked/declared/body-read errors, deep nesting, echo/JSON matching, `-0`, expression error mapping, `405`/`BREW`, `cached` flag, cache hit/miss/expiry/exact keys/long keys/malformed-cached tolerance, validation-before-cache, auth/rate-before-cache, malformed-vs-throttled ordering, unexpected-error 500 helper direct test).
- Cache (`internal/resultcache`, 100%): `DefaultTTL=5m`; invalid TTL panic; nil options/clock; miss/hit; ±1ns/exact-5m boundary; hits do not refresh TTL; overwrite refreshes; exact/whitespace keys; lazy expiry removal; sweep on Set/Get-miss/expired preserving unexpired; sweep interval cap/frequency; zero-time clock; memory bound under writes; concurrent reads/writes/sweeps/clock and one clock read/op under `-race`.
- Concurrency & fuzzing: `TestMixedConcurrentHTTPRequests` (52 concurrent + follow-up across 4 IPs incl. IPv6; IP A exactly 20 allowed/10×429; warm/cold cache; valid/invalid/malformed; CORS; one log per request, fixed fields, no leaks, no 5xx); `FuzzCalculateHandler` (39 seeds, two identical requests through full router: only 200/400/413/415, exact success/error envelopes, miss→hit, errors repeat and never cache, no key/header/log leaks; 5s extended fuzz clean); server lifecycle (config errors, port conflict, signal shutdown, drain, forced timeout, serve errors, per-server cache isolation, timeouts).
- Middleware: panic recovery JSON `500` (partial-write, CORS, request ID), request IDs, implicit-200 logging, duplicate `WriteHeader`, `ResponseController` flush, CORS list parsing, structured log field allowlist (never keys/headers/query/body).

**Frontend** (Vitest + RTL, mocked API):

- Expression input & keypad: free typing (decimals/parentheses/whitespace sent unchanged), all 23 keys (digits, `.`, `+ - * / ^ %`, `sqrt(`, `(`, `)`, Backspace, Clear, Calculate), caret insertion, selection-aware delete, clear, examples (all five), keyboard Enter/`=`, modified/IME handling, touch/mouse/coarse-pointer focus behavior.
- Parentheses/operators/buttons: keypad-built nested parentheses `((2+3)*4)` → API; every operation button exercised; examples cover parentheses, division, sqrt, powers, mixed precedence.
- API responses & states: loading/disabled/aria-busy/no duplicate submit, successful results rendered exactly as received (API-only proof: mocked `987.5` shown without local math; echo; `0`, negatives, precision, `1e308`, raw `-0` normalized for display), result replacement, editing clears stale state, abort/stale/unmount/key-change races, error clearing.
- Auth/key lifecycle: auto-open with no key/no mount request; stored key → no dialog/no mount ping; password + reveal; empty/whitespace rejected locally; verification only on `200 {"message":"pong"}` (HTML/`{}`/wrong message/arrays/null/malformed/500/429/network fail keep dialog open, preserve old key); non-dismissible Escape/backdrop/focus trap/inert/scroll lock/focus return; update prefill, wrong replacement keeps old key, **Restore current key** semantics, unchanged verify closes; calculation `401` (including no-envelope status-only) clears key/reopens/preserves expression/no auto-retry; in-flight `401` during Update; late `pong` ignored; StrictMode single verify; new session re-prompts; `sessionStorage` only/no localStorage/cookies; storage failure matrix.
- Invalid expressions: validator 256 parity cases (valid grammar, precedence, nested parens, unary minus, decimals, exponentiation, sqrt, percent, whitespace, Unicode, invalid chars/numbers/operators/parens/functions/exponentiation/empty, literal overflow vs semantic pass-through, deep inputs, UTF-16 selection); UI local errors never fetch, show Go-compatible message/position, highlight/select rune, `aria-invalid`, no HTTP/code chips; backend semantic errors (`1/0`, `sqrt(-4)`, `10^309`, etc.) render backend 400 with chips; defensive backend `invalid_expression` handled.
- Rate-limit & transport errors: 429 seconds/HTTP-date/missing/malformed/huge `Retry-After` (+ safe-integer fallback, generic wait hint), retry recovery; 401/404/405/413/415/500/network/malformed-2xx; cached-contract tolerance (`cached:true|false`, extra fields, malformed `cached` ignored; only expression/result surfaced); malformed envelopes, primitives/arrays/null, empty/non-JSON bodies, abort shapes from fetch/body, non-abort body-read failures, `statusText` fallback; prototype-safe error mappings and code/status fallbacks.
- Test isolation: `src/test/setup.ts` `afterEach` restores mocks/globals/env and clears storage; 110/110 shuffled runs pass.

### Review evidence summary

- **Reviewer (independent):** Go `test`/`-race`/`-shuffle`/repeated stress/fuzz; 100/100 frontend shuffled seeds + 16/43 repeats; fresh clone clean `npm ci --offline` without `@types/node`; 23/23 live API probes; 15/15 real-browser E2E; own mixed-concurrency/ordering/500 probes; README/Makefile/deps/TS audit. **Sign-off: clean; no blockers/should-fix.**
- **Lead:** full suites, race, shuffle, fuzz (~1.52M engine execs; handler ~68k execs in 5s), 80/80 local-browser E2E, 5/5 live rate-limit UI, Docker Compose build/run + 10/10 browser + API/image/log checks; fresh-clone verification.
- **Honest scope:** real-browser, rate-limit, and Docker checks above were run as temporary verification scripts during review; the committed automated suites are Go tests/fuzz + Vitest/RTL. No CI workflow is included.

---

## 15. Design decisions and assumptions

### Architecture and stack

- **Go stdlib engine + Chi only; React/TS/Vite/Tailwind frontend.** Hand-written tokenizer/parser/evaluator avoids parser/eval libraries, keeps semantics explicit, and makes the grammar testable independently. Chi is the single backend dependency; React/ReactDOM are the only runtime frontend dependencies.
- **Separate packages for separate concerns.** `calculator` (pure engine), `resultcache` (pure TTL cache), `auth`, `ratelimit`, `httpapi` (orchestration), `httpjson`, `config`, `cmd/server` (composition root). The engine knows nothing about HTTP/JSON/cache; the cache knows nothing about the engine/HTTP; auth and rate limiting are middleware.
- **In-memory state only (no DB/Redis).** Rate-limit buckets and the result cache are process-local; simple, fast, and dependency-free for a demo/evaluation. Trade-off: state resets on restart and is not shared across instances.
- **Docker:** multi-stage builds; static backend binary on Alpine running as non-root uid `10001`; nginx serves the static frontend; health checks and `depends_on: service_healthy`; runtime-injected key, build-time public API URL. No secrets in images; `.dockerignore` excludes `.env*`. Defaults 8080/3000; host-port overrides require updating `VITE_API_BASE_URL` and `CORS_ALLOWED_ORIGINS` together because CORS and the API URL are browser-facing.
- **Frontend talks directly to the API (no nginx proxy).** Keeps the container simple and makes CORS/API-key handling explicit; production should instead use a server-side proxy/BFF for credentials (below).

### API and engine semantics

- **`POST /api/v1/calculate` with a single JSON object** and strict validation (unknown fields/trailing values rejected, 16 KiB body cap, content-type checks) keeps the contract small and explicit. Echoing the decoded expression makes responses self-describing; `cached` is additive (`true`/`false`, always present on success; errors never include it) and clients tolerate unknown fields (the frontend ignores `cached`).
- **Consistent error envelope** (`{"error":{"code","message"}}`) with stable codes and 1-based positions; all expression/evaluation failures are `400`; `401` is identical for missing/invalid keys; `429` carries `Retry-After`; `405` carries `Allow`; `500` is generic with details logged only.
- **`float64` arithmetic, no rounding controls.** Results are JSON numbers computed with IEEE 754 `float64`; `-0` normalizes to `0`; non-finite results are never returned (`division_by_zero`/`domain_error`/`numeric_overflow`). Grammar choices: postfix `%` divides by 100; `^` right-associative; unary `-` binds looser than `^`; `sqrt` is the only function; no implicit multiplication/unary plus/scientific notation; negative bases require integer exponents; `0^0 = 1`. These are documented and contract-tested.
- **Strict request ordering:** authenticate → rate limit → content-type/body/JSON → compile/syntax validate → cache lookup → evaluate → store success → respond. This prevents invalid syntax from ever returning a cached value, ensures auth/rate limits cannot be bypassed by cache hits, and avoids double parsing on misses (`Compile` + `(*Compiled).Evaluate`). Semantic errors occur after the cache miss and are never cached.
- **Cache:** 5-minute fixed TTL by exact expression; only successful finite results; hits do not refresh TTL; overwrite refreshes; lazy removal + opportunistic sweeps at most once per `min(TTL, 1m)`; no background goroutine, no `Close`, no hard entry cap, no single-flight. Rationale: simple, deterministic tests, no lifecycle leaks, bounded under write traffic; trade-offs documented in known limitations. A hit skips only evaluation; auth, rate limiting, and syntax validation still run.
- **Rate limiting:** token bucket per direct client IP with burst capacity = interval quota, lazy refill, `Retry-After` rounded up, opportunistic idle cleanup. Only direct peer IP is trusted (`X-Forwarded-For` ignored) to avoid trivial quota bypass; behind a proxy, apply limits at the edge. Cached hits count; authenticated malformed requests count; auth failures do not count (and are therefore not throttled — a documented limitation requiring edge protection).
- **Duplicate header semantics:** first `X-API-Key` value wins (Go `Header.Get`); keys matched exactly after startup trimming of the configured value. Config rejects missing/blank key; empty configured key fails closed at middleware too.

### Authentication and security model

- **Shared demo API key in `X-API-Key`; browser-held `sessionStorage`; verified via `/api/v1/ping` before storing; non-dismissible dialog; update/restore flow; calculation-`401` recovery.** The key is never read from env/bundle, never logged, never in URLs, and never exposed by a public endpoint. The non-dismissible dialog guarantees the app is not usable until a key is verified (and avoids an unauthenticated half-state).
- **Assumption:** the frontend key is **visible to browser users** and this project is a demo/technical evaluation, not a production auth design. Production should use a server-side proxy/BFF or other secure credential management (see [API key authentication](#9-api-key-authentication) and [Security notes](#security-notes)). No user accounts, OAuth, TLS termination, or secret manager are included.
- **No TLS/reverse proxy included.** The Go server binds all interfaces over plain HTTP; terminate TLS and add edge protections in production. No CSP/header hardening beyond nginx's basic headers.
- **Frontend validation is UX only.** Duplicate syntax logic is justified by immediate feedback and zero-request invalid input; the Go API remains the independent source of truth. Parity is verified with 256 frontend validator tests, backend tables, and differential runs during review.

### Testing and tooling

- **Deterministic tests over sleeps:** injected fake clocks for limiter/cache TTL/cleanup; `httptest` for handlers; ephemeral loopback listeners with channel-synchronized signals/watchdogs for server lifecycle; `fetch` mocks for frontend; `Date.now` stubs for HTTP-date `Retry-After`; no real 5-minute waits or artificial sleeps.
- **Fuzz + race + shuffle:** engine and calculate-handler fuzz targets, `-race`, shuffled seeds, mixed concurrent HTTP workload, 110 frontend shuffled runs, and global test isolation.
- **No coverage-only abstractions:** direct in-package tests for the unexpected-`500` helper; defensive/OS-process paths intentionally uncovered; no production seams added solely for coverage; no frontend coverage provider/ESLint stack; `@types/node` removed after clean-install verification; `make test` includes typecheck.
- **Review verification vs committed tests:** browser/Docker/rate-limit probes were performed with temporary scripts and are documented as evidence; committed automation is Go tests/fuzz + Vitest/RTL. No CI pipeline is configured.
- **Makefile/env examples:** `make install`, `make dev-backend`, `make dev-frontend`, `make test`, `make test-backend-race`, `make test-backend-shuffle`, `make typecheck`, `make build`; env examples ship with empty key; root `.env.example` documents Compose defaults and coupling.

### Assumptions

- Single-instance, single-host deployment for the demo (no shared rate/cache state, no load balancing, no distributed coordination).
- Expressions are stateless and deterministic; results depend only on the expression string and `float64` semantics; caching exact strings is valid.
- Users run modern browsers with `fetch`, `AbortController`, `sessionStorage`, `inert`; JavaScript is required (no SSR).
- Docker users have network access for base images/module downloads on first build and can expose ports 8080/3000 (or override all three coupled values). Browsers reach the API at the configured `VITE_API_BASE_URL` (localhost defaults).
- Operators can generate a strong random key (`openssl rand -hex 24`), keep `.env` private, and use out-of-band key sharing. For production, the architecture assumes a TLS-terminating proxy/BFF/identity layer added in front.
- English-only UI, no persistence/history, no multi-tenant concerns, no offline mode.

---

## 16. Known limitations

**Authentication / security (most important):**

- **The frontend API key is exposed to browser users** (entered at runtime, readable in `sessionStorage`/devtools/network/page scripts). It is a shared demo credential, not production-grade auth. Production must use a **server-side proxy/BFF or another secure credential-management approach** with proper user auth (sessions/OAuth/OIDC/per-user tokens); no such proxy is included here.
- No per-user accounts/roles, no key revocation API (rotation is by changing env + restarting/recreating the backend), no audit trail, no MFA, no rate limiting of failed API-key attempts (auth runs before the limiter, so wrong-key attempts return `401` without quota; protect credential guessing at the edge). No TLS/HTTPS; the server binds all interfaces over plain HTTP. No CSP beyond nginx security headers; no secret manager.
- Browser `sessionStorage` is per-tab/session and can be copied by duplicating a tab or `window.open` with an opener; it is unavailable in some private/sandboxed contexts (the app then keeps the key in memory for the page only).

**Rate limiting:**

- Per-process, in-memory token bucket keyed by direct client IP only; no `X-Forwarded-For` trust, no distributed coordination, resets on restart, not shared across instances. Behind NAT or a reverse proxy, clients share the proxy's bucket; apply per-client limiting at the edge or adjust topology.
- Opportunistic cleanup can retain idle buckets within the sweep window (bounded by active clients × window); no hard global cap. Burst size equals the interval quota. No per-route or per-user weighting; unauthenticated/failed-key traffic is not rate limited (see above). Edge/gateway protection is required for internet exposure.

**Caching:**

- Fixed 5-minute TTL (no env/config), no hard entry cap or LRU eviction, no single-flight (concurrent cold identical requests may all evaluate and report `cached:false`), no cross-process sharing/invalidation/versioning, no cache metrics; cleared on restart.
- Cleanup is lazy/opportunistic: no background goroutine; idle/all-hit workloads can retain expired entries until the next write, miss, or expired lookup. Memory is bounded by aggregate write volume over `TTL + sweep lag`; many IPs or a raised rate limit can retain more (~`rate × TTL` per IP), and per-IP limits do not cap aggregate memory.
- Keys are exact strings (whitespace/case variants are separate entries); only successful results are stored; `cached` is exposed by the API but not displayed in the UI. A pre-seeded semantic-error entry would be served on a hit only by internal cache manipulation (handler never stores errors), which is out of scope.

**Expression engine:**

- `float64` only: no arbitrary precision, rounding controls, scientific notation, factorials, modulo, implicit multiplication, unary plus, extra functions/constants, or history/shareable links/offline mode. Raw IEEE 754 artifacts are shown (`0.1 + 0.2` = `0.30000000000000004`).
- Requests are capped at 16 KiB; deep nesting is handled iteratively within that cap but extreme expression sizes are rejected. `%` is postfix divide-by-100 (not modulo); `sqrt` is the only function; negative bases require integer exponents; `0 ^ 0 = 1`; `-0` normalizes to `0`.

**Frontend / UX:**

- No browser-level fetch timeout or React error boundary: a stalled network request remains in the loading state until the user edits/navigates (the Go server bounds server-side work with read/write/idle timeouts), and a render exception would blank the app. These are future hardening options.
- No auto-retry on `429` (the UI shows the retry hint and lets the user resubmit), no cached-flag display, no i18n/localization, no offline/PWA support, no user-configurable precision. The API key dialog is intentionally non-dismissible until verification.
- Real-browser automation and Docker verification were temporary review scripts; no committed E2E suite or CI workflow exists. No frontend coverage provider was added (by design), and browser-specific behavior relies on jsdom/RTL plus manual/headless verification.

**Deployment / operations / testing:**

- Compose is a single-host demo stack: plain HTTP, no TLS/reverse proxy, no image digest pinning or scanning in CI, no multi-instance coordination, no metrics/tracing, no persistent storage; all state resets on restart. `VITE_API_BASE_URL` is baked at frontend build time, so changing backend URL/port requires rebuilding; host-port overrides need matching `CORS_ALLOWED_ORIGINS` and rebuild. The Compose stack's default ports (`8080`/`3000`) may conflict with other services; override as documented.
- Building images requires network access for base images and Go/npm dependencies on first build. Docker verification used Docker CLI 27.2.0/engine 20.10.17 + Compose 2.10.2; newer Compose versions may format the required-variable error differently.
- Test coverage gaps by design: defensive tokenizer branches, OS `main`/real-signal/external-close/10s-timeout edges, no frontend coverage percentage, fuzz seed corpora are limited (extended fuzzing optional), no load/soak testing. `cmd/server` coverage is 84.6%.

**Suggested next steps:** replace the shared browser key with a server-side proxy/BFF + proper user auth; terminate TLS and add edge rate limiting/credential-guess protection; pin/scan container images and add CI (tests, race, fuzz smoke, image build/scan, browser E2E); optionally add configurable cache TTL/cap + metrics and an error boundary/fetch timeout; extend the expression language with matching backend/validator parity tests; add calculation history or shareable expressions only if product requirements call for them.

---

## Security notes

- **API key handling.** `CALCULATOR_API_KEY` is read at startup only; no default and no hardcoded key in source, Dockerfiles, Compose, or frontend bundle. Clients send it in `X-API-Key`; comparison is constant-time over SHA-256 digests; missing/invalid keys return the same `401`; key values are never logged (request logs record only method, path, status, bytes, duration, request ID, remote address). Keep env files out of version control and use a long random key anywhere the server is reachable.
- **The frontend API key is browser-visible; no key is bundled.** The frontend never reads the key from env/build config; the user enters it in the dialog; it is verified with `/api/v1/ping` and kept in `sessionStorage` for the tab session, then sent as `X-API-Key` only to `ping`/`calculate`. Anyone with browser/devtools/script access can read it; it is not a protected secret or production-grade auth. The expected key never appears in public response bodies or response headers, CORS preflight headers, or logs, and no public endpoint exposes it. **A production deployment should not ship a shared key to browser users: use a server-side proxy/backend-for-frontend or another secure credential-management approach** (server-held credential, user sessions/OAuth/per-user tokens), with TLS and edge protections; the current shared-key flow is for demo/evaluation.
- **Docker secrets.** `.env` files are git-ignored and excluded from build contexts (`.dockerignore`); the backend receives `CALCULATOR_API_KEY` at runtime only; the frontend build arg is only the public API URL; images, image config, bundle, and logs contain no key. The backend runs as non-root uid `10001`; nginx serves static files only. Avoid baking secrets into images or Compose defaults; use a secret manager/orchestrator secrets for real deployments.
- **Frontend validation is usability, not security.** The browser checks syntax only and never evaluates; the Go API validates/authenticates every request independently (malformed JSON, invalid syntax, invalid keys, oversized bodies, malicious direct requests are all rejected regardless of UI). Never rely on client-side validation for access control/correctness.
- **Expression evaluation is not code execution.** Parsed by a small recursive-descent parser and evaluated over a float64 AST; no `eval`, shell, template expansion, or reflection. Request bodies are capped at 16 KiB and must be a single JSON object with a string `expression`; unknown fields/trailing data rejected.
- **Cache data:** stores only the exact expression string and finite `float64` result — no keys, headers, client IPs, or logs. Every lookup still requires auth and consumes quota; syntax validation precedes the cache; errors are never stored; no public cache/introspection endpoint. Memory is per-process/shared across clients and bounded by aggregate write volume over TTL + sweep lag; no hard cap — add an edge limit/cap for high-cardinality workloads. Restart clears it; instances do not share it.
- **Rate-limit scope/memory:** per direct client IP in process memory; no XFF trust; does not persist or coordinate across instances; idle cleanup is opportunistic (bounded sweep window). Invalid-key attempts bypass the limiter (auth runs first) — protect credential guessing with edge rate limiting/WAF. Cache hits are rate limited; valid verification consumes a token from the same bucket. NAT/proxy clients share a quota; apply per-client limits at the edge.
- **Transport/deployment:** server binds all interfaces on `PORT` over plain HTTP; no separate bind-host setting, TLS, or reverse proxy included. On untrusted networks, firewall/front with TLS-terminating proxy and edge protections. CORS is an explicit allowlist of exact origins; avoid `*` outside local experimentation. Error responses expose only stable codes/messages/positions (no stack traces/internals); panic and unexpected-error details are logged server-side only.
- **Docker/production hardening:** images are not digest-pinned, no image scanning/CSP hardening or secret manager is included; terminate TLS and use a hardened reverse proxy/auth layer before exposing the stack.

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
| I closed the API key dialog and can't get it back | The dialog is intentionally non-dismissible until verification; reload and enter a valid key (or use **Update API key** when configured). |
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
| `docker compose up` reports frontend not starting | The frontend waits for the backend to be healthy (`/healthz`). Check `docker compose logs backend` for config/key errors and `docker compose ps` for health. |
| Rate limit hit while testing | Wait for refill (`RATE_LIMIT_REQUESTS` per `RATE_LIMIT_INTERVAL`, default 60/min) or raise values and restart/recreate; remember cached hits also count. Behind a shared IP/proxy other clients consume the same bucket. |
| `POST /api/v1/calculate` returns `400` | Read `error.code`/`error.message`: `invalid_expression` syntax; `division_by_zero`/`domain_error`/`numeric_overflow` evaluation; `invalid_request` JSON/field shape. |
| `POST /api/v1/calculate` returns `415` or `413` | Send `Content-Type: application/json` (or omit it) and keep the body under 16 KiB. |
| Container logs/stop/cleanup | `docker compose logs -f backend`; `docker compose down` removes containers/network (in-memory cache/rate state is lost; images remain until removed with `docker image rm calculator-backend calculator-frontend`). |

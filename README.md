# Calculator

A full-stack expression calculator built as a technical assignment: a React + TypeScript + Vite + Tailwind CSS frontend and a Go + Chi REST API with a hand-written expression engine, API-key authentication, and per-client-IP token-bucket rate limiting.

> **Milestone 5 — Cached results.** The Go backend evaluates complete mathematical expressions through `POST /api/v1/calculate`: nested parentheses, operator precedence and associativity, unary minus, decimals, percentages, `sqrt`, exponentiation, and explicit errors for invalid input, division by zero, domain errors, and overflow. All calculator endpoints require an API key (`CALCULATOR_API_KEY`, sent as `X-API-Key`) and are rate limited per client IP (default: 60 requests per minute). Successful results are cached in process memory for **5 minutes** by exact expression, and every success response carries `"cached": true|false`; auth, rate limiting, request validation, and syntax validation all run before the cache, and errors are never cached. The React frontend prompts for the API key on first use, verifies it with `GET /api/v1/ping` before storing it in `sessionStorage` for the browser session, and validates expression syntax locally (same grammar, messages, and positions as the Go parser; no evaluation) before sending requests. The Go API remains the source of truth for auth, validation, caching, and every calculation result; no key is bundled into the frontend.

> **Milestone 6 — Test & reliability hardening.** Parser, auth, rate-limiting, handler, and frontend requirement areas are now covered by deterministic tests: **22 Go test files (193 test functions + 2 fuzz targets)**, **98.7%** Go statement coverage (including **100%** of `httpapi`), and **523 frontend tests** across 110 shuffled runs, with race detector, shuffle, and fuzz checks. This pass found no backend production bugs and needed no production Go changes; the one runtime fix was rejecting unrepresentable/huge `Retry-After` delays on the frontend. Mixed concurrent full-stack traffic, engine/handler fuzzing, malformed-vs-throttled ordering, the unexpected-error `500` path, `cached`-contract tolerance, `Retry-After` edge values, and dependency/TypeScript audits were added.

## Stack

| Layer | Technology |
| --- | --- |
| Frontend | React 19, TypeScript 7, Vite 8 |
| Styling | Tailwind CSS 4 (`@tailwindcss/vite`) |
| Backend | Go 1.24+ (verified with Go 1.27.5) |
| Expression engine | Hand-written tokenizer, recursive-descent parser, AST evaluator (Go standard library only; no `eval` or parser libraries) |
| Browser validation | Hand-written tokenizer + iterative parser mirroring the Go grammar (syntax only; no evaluation; no parser library) |
| HTTP router | Chi v5 |
| API | REST with JSON |
| Frontend tests | Vitest 5, React Testing Library, jest-dom, jsdom |
| Backend tests | Go standard `testing` package (`httptest`, no external test libraries) |
| Data / storage | None — no database, no Redis; rate-limit buckets and the 5-minute result cache live in process memory |

## Project structure

```text
calculator/
├── backend/
│   ├── cmd/server/           # composition root: config, server, graceful shutdown
│   ├── internal/
│   │   ├── auth/             # API-key authentication middleware
│   │   ├── ratelimit/        # per-client-IP in-memory token bucket, cleanup, middleware
│   │   ├── resultcache/      # in-memory 5-minute TTL cache for successful results (RWMutex, lazy/sweep cleanup)
│   │   ├── httpapi/          # Chi router, middleware, handlers (health, ping, calculate + cache lookup/store)
│   │   ├── httpjson/         # shared JSON / error-envelope helpers
│   │   ├── config/           # environment configuration and validation
│   │   └── calculator/       # expression engine: tokenizer, parser, AST, evaluator, errors
│   ├── .env.example
│   ├── go.mod
│   └── go.sum
├── frontend/
│   ├── src/
│   │   ├── components/       # Calculator, ApiKeyModal, ErrorPanel, ExpressionInput, Keypad/KeyButton, ResultDisplay, examples, help, icons
│   │   ├── hooks/            # useApiKey (session key + dialog), useCalculation (validation + request lifecycle)
│   │   ├── lib/              # expressionValidator (syntax-only Go-parity parser), apiKeyStorage (sessionStorage), errors, examples
│   │   ├── services/         # calculatorApi: calculate + ping transport, X-API-Key, error mapping
│   │   ├── test/             # Vitest setup
│   │   ├── App.tsx           # page shell, key status/update, modal, footer
│   │   ├── App.test.tsx
│   │   ├── main.tsx
│   │   └── index.css         # Tailwind entry
│   ├── public/
│   ├── .env.example
│   ├── index.html
│   ├── vite.config.ts
│   ├── tsconfig*.json
│   ├── package.json
│   └── package-lock.json
├── Makefile                  # convenience commands for install/dev/test/build
├── .gitignore
├── .editorconfig
├── .nvmrc                    # Node 24 LTS
└── README.md
```

## Prerequisites

- **Go 1.24 or newer** (verified with Go 1.27.5). Install from [go.dev/dl](https://go.dev/dl/) or, on macOS, `brew install go`.
- **Node.js 24.15 or newer** (24 LTS; recommended; verified with Node 24.22.3) or **Node.js 22.22.2+** (22 LTS). The repo includes `.nvmrc` (`nvm use` selects the latest installed Node 24). The frontend's `engines` field mirrors this LTS range (`^22.22.2 || ^24.15.0 || >=26.0.0`); odd-numbered Node releases are not targeted. Vite, Vitest, and jsdom require these versions.
- **npm** (ships with Node.js).
- **make** (optional — the install, dev, test, and build steps are also documented as plain commands below).

Check versions:

```bash
go version
node --version   # v24.15+ or v22.22.2+
npm --version
```

## Quick start

The frontend talks to the backend at `http://localhost:8080` and the Vite dev server runs at `http://localhost:5173` (strict port).

```bash
# 1. Create local env files (from the committed examples) and install dependencies
make install

# 2. Generate an API key and set it in backend/.env (it ships empty in .env.example)
openssl rand -hex 24          # copy the generated 48-character hex value
# edit backend/.env: CALCULATOR_API_KEY=<generated value>

# 3. Terminal A — start the Go API
make dev-backend

# 4. Terminal B — start the Vite dev server
make dev-frontend
```

Open <http://localhost:5173>. On first use, the API key dialog opens automatically: paste the same key you put in `backend/.env` and click **Submit & verify**. The frontend verifies it with `GET /api/v1/ping` (sending `X-API-Key`), stores it in `sessionStorage` for this browser session, and closes the dialog only after a successful `200 {"message":"pong"}`. The header then shows **API key configured** with an **Update API key** action. Type an expression (for example `(5 + 3) * 2`) or click an example; the browser checks the syntax locally, sends valid expressions to `POST /api/v1/calculate` with the session key, and displays the result from the Go API.

> **Session key only:** the key is **not** read from `frontend/.env` and is never compiled into the frontend bundle. It lives in `sessionStorage` for the current tab/session — reloads keep it, while closing the session or opening a new independent tab/window asks again (duplicating a tab or `window.open` with an opener can copy `sessionStorage`) — and anyone with access to the browser or its devtools can read it. Treat it as a demo credential, not a production secret. See [Security notes](#security-notes).

### Without make

```bash
# Backend
cd backend
cp .env.example .env          # only if backend/.env does not exist yet
# set CALCULATOR_API_KEY in backend/.env to a generated key: openssl rand -hex 24
go mod download
set -a && . ./.env && set +a  # load PORT, CALCULATOR_API_KEY, rate-limit and CORS settings
go run ./cmd/server

# Frontend (second terminal)
cd frontend
cp .env.example .env          # only if frontend/.env does not exist yet; only VITE_API_BASE_URL is needed
npm install
npm run dev
```

For the backend you can also export the variables manually (for example `CALCULATOR_API_KEY="$(openssl rand -hex 24)" go run ./cmd/server`, then enter that same key in the UI dialog) — `CALCULATOR_API_KEY` is required and the server exits with a clear error if it is missing or blank. The Go binary reads environment variables only; it does not load `.env` by itself (`make dev-backend` sources it for you).

Both `.env` files are git-ignored; only `.env.example` files are committed. `backend/.env.example` deliberately leaves `CALCULATOR_API_KEY` empty so no usable key ships in a tracked file — generate your own strong key and set it in `backend/.env`. The frontend needs no key in its `.env`; the key is entered in the dialog at runtime. No API key is hardcoded in the Go source or compiled into the frontend.

## Build

```bash
make build             # backend binary + frontend production bundle

# Or individually
cd backend && go build -o bin/server ./cmd/server
cd frontend && npm run build
```

- **Backend binary:** `backend/bin/server` (git-ignored). Export the values from `backend/.env` before running it, or use `make dev-backend` for local development.
- **Frontend bundle:** `frontend/dist` (git-ignored). Vite inlines `VITE_*` values at build time, so set `VITE_API_BASE_URL` before `npm run build` when targeting a different API origin. The API key is **not** a build-time variable and is never inlined — users enter it at runtime. Serve the bundle from any static host and add that host's origin to `CORS_ALLOWED_ORIGINS`.
- To preview the built bundle locally, run `cd frontend && npm run preview` (serves at `http://localhost:4173`) and add `http://localhost:4173` to `CORS_ALLOWED_ORIGINS` first.

## Configuration

### Backend (`backend/.env`)

| Variable | Default | Description |
| --- | --- | --- |
| `PORT` | `8080` | Port the API listens on (integer, 1–65535). |
| `CALCULATOR_API_KEY` | **required** | Shared secret checked against the `X-API-Key` request header. No default and no hardcoded fallback; the server refuses to start if it is missing or blank. |
| `RATE_LIMIT_REQUESTS` | `60` | Token-bucket capacity per client IP — the maximum burst of requests allowed at once (integer ≥ 1). Also the number of tokens refilled each interval. |
| `RATE_LIMIT_INTERVAL` | `1m` | Refill interval as a Go duration (`1m`, `60s`, `500ms`, …; must be positive). The bucket refills `RATE_LIMIT_REQUESTS` tokens over this interval, so the default is 60 requests per minute (1 token/sec). |
| `CORS_ALLOWED_ORIGINS` | `http://localhost:5173,http://127.0.0.1:5173` | Comma-separated exact browser origins allowed to call the API. `*` allows any origin (local experimentation only). |

The backend reads only these names; the older `API_KEY`, `RATE_LIMIT_RPS`, and `RATE_LIMIT_BURST` variables are not read, so update an existing `backend/.env` if you are upgrading from an earlier revision. `CALCULATOR_API_KEY` is required, and `backend/.env.example` ships it empty: generate one with `openssl rand -hex 24` and set it in `backend/.env`. The frontend no longer reads an API key from the environment — the old `VITE_API_KEY`/`VITE_CALCULATOR_API_KEY` variables are removed; delete those lines from any existing `frontend/.env` and enter the key in the app dialog instead.

### Frontend (`frontend/.env`)

| Variable | Default | Description |
| --- | --- | --- |
| `VITE_API_BASE_URL` | `http://localhost:8080` | Base URL of the Go API. Trailing slashes are trimmed. |

The API key is deliberately **not** a frontend environment variable: it is entered in the API key dialog, verified with `GET /api/v1/ping`, kept in `sessionStorage` for the browser session, and sent only in the `X-API-Key` request header. Nothing prefixed with `VITE_` holds the credential and it is never compiled into the bundle. Vite only exposes `VITE_*` variables to the browser; see [Security notes](#security-notes).

## API reference

Base URL: `http://localhost:8080`. All responses that carry a body are JSON; allowed-origin CORS preflight responses are `204` with an empty body.

| Method | Path | Auth | Rate limited | Success response |
| --- | --- | --- | --- | --- |
| `GET` | `/healthz` | Public | No | `200 {"status":"ok"}` |
| `GET` | `/api/v1/ping` | `X-API-Key` | Yes | `200 {"message":"pong"}` |
| `POST` | `/api/v1/calculate` | `X-API-Key` | Yes | `200 {"expression":"...","result":16,"cached":false}` |

`GET /api/v1/ping` is a protected connectivity probe and the endpoint the frontend uses to verify a user-entered API key: `200 {"message":"pong"}` means the key was accepted, `401` means missing/invalid, and `429` means rate limited. `POST /api/v1/calculate` evaluates a mathematical expression, reusing a cached result for the same exact expression when one is available (see [Caching](#caching)); every success response includes `expression`, `result`, and `cached`. There is no dedicated/public verification route and no public endpoint exposes the expected key. Requests to `/api/v1/*` using standard HTTP methods run authentication, then rate limiting. Methods outside Chi's recognized set (for example a custom `BREW`) are rejected by Chi with `405` before the group's auth/rate-limit middleware runs and never reach a handler — see [Error format](#error-format).

### Calculate an expression

Request body:

```json
{
  "expression": "(5 + 3) * (10 - 2) / 4"
}
```

Response (`200 OK`):

```json
{
  "expression": "(5 + 3) * (10 - 2) / 4",
  "result": 16,
  "cached": false
}
```

Repeating the same expression within 5 minutes returns the same three keys with `"cached": true` and the stored result (no re-evaluation); the first request after expiry evaluates again and returns `"cached": false`. Errors always use the error envelope and never include `cached`.

```bash
curl -i http://localhost:8080/api/v1/calculate \
  -H 'Content-Type: application/json' \
  -H 'X-API-Key: <your-generated-key>' \
  -d '{"expression":"(5 + 3) * (10 - 2) / 4"}'
# HTTP/1.1 200 OK
# Content-Type: application/json
#
# {"expression":"(5 + 3) * (10 - 2) / 4","result":16,"cached":false}
```

Request rules:

- The body must be a **single JSON object** with an `expression` field whose value is a **string**. Unknown fields, trailing JSON values, and non-string values are rejected with `400 invalid_request`. Field matching follows Go's `encoding/json`: `expression` is matched case-insensitively (so `Expression` is accepted) and the last occurrence of a repeated key wins; prefer the exact lowercase field name.
- A missing or `null` `expression` field returns `400 invalid_request`. An empty or whitespace-only expression returns `400 invalid_expression`.
- `Content-Type: application/json` is expected. An explicitly different media type (for example `text/plain`) returns `415 unsupported_media_type`; an omitted `Content-Type` is tolerated and the body is still parsed as JSON. Parameters such as `charset=utf-8` are allowed.
- The request body is limited to **16 KiB**; any body larger than that returns `413 payload_too_large`, even if its contents are malformed or the length is only known while streaming (chunked). The limit is checked before JSON decoding.
- The response echoes the decoded `expression` string as submitted (including whitespace; JSON escapes are decoded before evaluation and echo) and returns `result` as a JSON number computed with `float64`. `-0` is normalized to `0` on both cached and freshly evaluated results. `cached` is always present on success; it is `true` only when the result came from the cache.
- Errors inside the expression (syntax, division by zero, domain errors, overflow) return `400` with a specific `error.code` and a message that includes a 1-based character position when one applies. See [Error format](#error-format).
- Calculation errors are always client errors (`400`), never `500`. A `500` indicates an unexpected server bug.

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

Precedence and associativity:

| Precedence | Operators | Associativity / notes |
| --- | --- | --- |
| 1 (highest) | `( ... )`, `sqrt( ... )` | Grouping / function call |
| 2 | `%` | Postfix; chains left to right (`50%%` = `0.005`) |
| 3 | `^` | **Right-associative**: `2 ^ 3 ^ 2` = `2 ^ (3 ^ 2)` = `512` |
| 4 | unary `-` | Binds **looser** than `^`: `-2 ^ 2` = `-(2 ^ 2)` = `-4`; chaining allowed (`--5` = `5`) |
| 5 | `*`, `/` | Left-associative: `8 / 4 / 2` = `(8 / 4) / 2` = `1` |
| 6 (lowest) | `+`, `-` | Left-associative: `10 - 3 - 2` = `(10 - 3) - 2` = `5` |

Supported operations:

| Operation | Syntax | Notes |
| --- | --- | --- |
| Addition | `a + b` | |
| Subtraction | `a - b` | |
| Multiplication | `a * b` | Explicit operator required |
| Division | `a / b` | Dividing by `0` (or `-0`) is a `division_by_zero` error |
| Exponentiation | `a ^ b` | Right-associative; negative exponents allowed (`2 ^ -3` = `0.125`) |
| Square root | `sqrt(a)` | Parentheses required; `sqrt(-1)` is a `domain_error` |
| Percentage | `a%` | Postfix: divides the operand by 100 |

Examples:

| Expression | Result | Demonstrates |
| --- | --- | --- |
| `(5 + 3) * (10 - 2) / 4` | `16` | Parentheses and precedence |
| `2 + 3 * (4 - 1) ^ 2` | `29` | Nested precedence |
| `2 ^ 3 ^ 2` | `512` | Right-associative exponentiation |
| `2 * 3 ^ 2` | `18` | Exponentiation before multiplication |
| `-2 ^ 2` | `-4` | Unary minus binds after `^` |
| `(-2) ^ 2` | `4` | Parenthesized negative base |
| `(-2) ^ 3` | `-8` | Negative base with integer exponent |
| `2 ^ -3` | `0.125` | Negative exponent |
| `sqrt(16 + 9)` | `5` | Square root of an expression |
| `sqrt(sqrt(16))` | `2` | Nested square roots |
| `sqrt(16) ^ 2` | `16` | Square-root result as an exponent base |
| `200 * 10%` | `20` | Percentage as a factor |
| `50%` | `0.5` | Postfix percent divides by 100 |
| `50%%` | `0.005` | Chained postfix percent |
| `5 + 50%` | `5.5` | Percent is `/100`, not "percentage of the left operand" |
| `10 - 3 - 2` | `5` | Left-associative subtraction |
| `8 / 4 / 2` | `1` | Left-associative division |
| `--5` | `5` | Chained unary minus |
| `.5 + .5` | `1` | Leading decimal point |
| `5.` | `5` | Trailing decimal point |
| `0.1 + 0.2` | `0.30000000000000004` | `float64` (IEEE 754) arithmetic; no rounding |

Semantics and limits:

- **Numbers** are plain decimal literals: digits with an optional fractional part (`42`, `3.14`, `.5`, `5.`). Scientific notation (`1e3`), thousands separators, and hex are not supported and are rejected as invalid input. A literal that rounds to a finite `float64` (up to `MaxFloat64`) is accepted; a literal above that range (including the halfway tie at the top of the range) is a `numeric_overflow` error. An extremely small literal below the subnormal range underflows to `0` following IEEE 754 rounding.
- **Whitespace** (spaces, tabs, newlines, and other Unicode whitespace) is ignored between tokens, including inside parentheses. The response echoes it unchanged.
- **Unary minus only.** Unary plus is not supported: `+5` and `2++3` are invalid; `2+-3` and `2--3` are valid because the `-` is unary. Chained unary minus is allowed (`--5` = `5`).
- **No implicit multiplication.** `2(3)` and `2sqrt(9)` are invalid; write `2 * (3)` and `2 * sqrt(9)`.
- **`%` is percentage, not modulo.** `5 % 2` is invalid. As a postfix operator it divides the operand by 100, so `5 + 50%` = `5.5`, not `5.5` via a special "percent of" rule. If you want a percentage of a value, multiply: `200 * 10%` = `20`.
- **`sqrt` is the only function** and is case-sensitive; it requires parentheses and takes a full expression. `sqrt 9`, `SQRT(9)`, and `sin(1)` are invalid.
- **Exponentiation edge cases:** `0 ^ 0` = `1`; `0` to a negative power is `division_by_zero`; negative bases require an integer-valued `float64` exponent (`(-2) ^ 3` = `-8`). A non-integer exponent on a negative base (`(-2) ^ 0.5`, `(-8) ^ (1 / 3)`) is a `domain_error`: odd roots of negative numbers are real, but they are intentionally not supported here (the engine follows `math.Pow`, which only accepts integer exponents for negative bases).
- **No `NaN` or infinity is ever returned.** Division by zero is `division_by_zero`; `sqrt` of a negative number and non-real powers are `domain_error`; overflow to `±Inf` (for example `10 ^ 309` or `10 ^ 308 * 10`) is `numeric_overflow`. Results are computed in `float64`, so ordinary binary floating-point rounding applies; for example `MaxFloat64 + 1` rounds back to finite `MaxFloat64`, whereas `MaxFloat64 + MaxFloat64` and `MaxFloat64 * 2` overflow.
- **Not supported (by design):** other functions/constants, factorials, modulo, implicit multiplication, unary plus, scientific notation, and arbitrary-precision arithmetic.
- **Browser-side syntax check:** the frontend mirrors the tokenizer/parser rules above (Go whitespace/identifiers, decimals, precedence grammar, positions, and messages) to catch malformed input before a request. It is syntax-only and never evaluates; well-formed expressions that fail mathematically (`1 / 0`, `sqrt(-4)`, `10 ^ 309`, `(-8)^(1/3)`) still reach the Go engine, which validates independently.

### Authentication

The expected key is read at startup from the `CALCULATOR_API_KEY` environment variable. There is no default and no hardcoded key in the source; if the variable is missing or blank the server refuses to start. Every calculator endpoint — `GET /api/v1/ping` and `POST /api/v1/calculate` — requires the key; `GET /healthz` is public and key-independent.

The frontend **does not ship or read a key at build time**. It opens an API key dialog when no session key is present, verifies the entered key with `GET /api/v1/ping` (sending `X-API-Key`), and only stores it in `sessionStorage` after a `200 {"message":"pong"}` response. Every protected request (`ping` and `calculate`) sends the stored key in `X-API-Key`. A `401` on a calculation clears the stored key and reopens the dialog with a clear error; updating the key uses the same verification and replaces the session value only after success. The key is never placed in a URL, query string, response, log, or public endpoint.

Send the shared key in the `X-API-Key` header:

```bash
curl -i http://localhost:8080/api/v1/ping \
  -H 'X-API-Key: <your-generated-key>'
# HTTP/1.1 200 OK
# Content-Type: application/json
#
# {"message":"pong"}
```

Missing or incorrect keys receive the same response, so callers cannot tell whether a key exists:

```bash
curl -i http://localhost:8080/api/v1/ping
# HTTP/1.1 401 Unauthorized
#
# {"error":{"code":"unauthorized","message":"Missing or invalid API key"}}
```

The same rule applies to `POST /api/v1/calculate`: authentication runs in its own middleware before the body is parsed and before rate limiting, so an unauthenticated request returns `401` even if the JSON or expression is invalid and does not consume rate-limit quota. The comparison is constant-time (SHA-256 digests compared with `subtle.ConstantTimeCompare`), and key values are never logged (neither by the auth middleware nor by request logging). If a request carries multiple `X-API-Key` headers, only the first value is used; keys are matched exactly (the configured key is trimmed at startup; request values are not normalized).

### Rate limiting

In-memory token bucket **per client IP**:

- The client IP is the direct connection address (`RemoteAddr` host, port ignored; IPv4 and IPv6 are both supported). `X-Forwarded-For` is not trusted, so a reverse proxy in front of the API will make all clients share the proxy's IP unless you add edge/IP handling there.
- Bucket capacity: `RATE_LIMIT_REQUESTS` (default `60`); the bucket refills `RATE_LIMIT_REQUESTS` tokens per `RATE_LIMIT_INTERVAL` (default `1m`), i.e. **60 requests per minute** with one token per second at defaults. The bucket starts full, so a client may burst up to the configured limit immediately.
- Every rate-limited response includes `X-RateLimit-Limit` (the capacity, default `60`) and `X-RateLimit-Remaining` (whole tokens left after the request).
- When the bucket is empty the API returns `429 Too Many Requests` with a `Retry-After` header (integer seconds, minimum 1) and code `rate_limit_exceeded`.
- All calculator routes share the same bucket per client IP, so `GET /api/v1/ping` and `POST /api/v1/calculate` draw from one quota for that IP. Different client IPs have independent buckets.
- **Cleanup:** a bucket that has been idle for at least one full `RATE_LIMIT_INTERVAL` has refilled completely and is indistinguishable from a new client, so idle entries are removed. Sweeps run opportunistically inside `Allow` at most once per `min(interval, 1m)`, under the same mutex as token updates; memory stays bounded by recently active clients.
- State is in memory and per process: it resets when the server restarts and is not shared across instances (no Redis, by design). `/healthz` is exempt, as are CORS preflight requests from allowed origins (answered before auth and rate limiting).
- On `/api/v1/*`, authentication runs before rate limiting. Invalid or missing keys are rejected with `401`, carry no rate-limit headers, and do not consume bucket tokens. Rate limiting runs before request validation, so an exhausted bucket returns `429` even for a malformed calculation request with a valid key; conversely, authenticated malformed or wrong-content-type requests still consume one token before returning `400`/`415` (verified by `TestRequestOrderingUnderRateLimit`).

Exhausting the default bucket (60 requests/minute/ip):

```bash
for i in $(seq 1 65); do
  curl -s -o /dev/null -w '%{http_code}\n' http://localhost:8080/api/v1/ping \
    -H 'X-API-Key: <your-generated-key>'
done
# 200s while the initial 60-token burst lasts, then 429s; tokens refill at
# 60 per interval (1 per second by default), so waits of a second succeed.
```

For a quick manual test, lower the limit in `backend/.env` (for example `RATE_LIMIT_REQUESTS=3`, `RATE_LIMIT_INTERVAL=10s`) and restart the backend.

### Caching

Successful calculation results are cached **in process memory** for **5 minutes** (fixed `resultcache.DefaultTTL`; no environment variable, Redis, database, or external cache library). Each server process has its own cache, which is lost on restart and not shared across instances.

- **Key:** the exact decoded expression string — no whitespace, case, or formatting normalization. `"2 + 2"`, `"2+2"`, and `" 2 + 2 "` are independent entries; a hit echoes the current request's expression. There is no single-flight/coalescing: concurrent cold requests for the same expression may all evaluate and report `cached:false`; completed results are shared by later requests.
- **What is stored:** only successful results, i.e. a finite `float64` returned after the engine evaluates a syntactically valid expression. Invalid JSON/requests, syntax/lexical errors (including literal overflow), division by zero, domain errors, and evaluation overflow are **never cached**; repeating them repeats the error and never returns a cached success. The cache holds only the expression key and the result number — no API keys, headers, client IPs, or logs.
- **TTL and expiration:** an entry is valid while `now < storedAt + 5m` and expired at exactly `now >= storedAt + 5m`; expired entries are treated as misses. Hits **do not** refresh the TTL. If an expression is evaluated again after expiry, the new success is stored with a fresh 5-minute TTL. A cache hit returns the stored result with `"cached": true`; a miss evaluates and returns `"cached": false`.
- **Ordering — cache never bypasses auth, limits, or validation:** request flow is **authenticate → rate limit → content-type/body/JSON validation → syntax compile/validate → cache lookup → (hit return) → evaluate → store success → respond**. This means even a cached expression still requires a valid `X-API-Key`, still consumes per-IP rate-limit quota (an exhausted bucket returns `429`, not a cached `200`), and still fails with `400` if the expression is syntactically invalid (a syntax error can never return a cached value). Caching only skips the evaluation step for valid, already-cached expressions.
- **Cleanup and memory:** cleanup is lazy and unsupervised — there is no background goroutine and no `Close` method. Reading an expired entry deletes it and returns a miss. A full sweep deletes every expired entry on writes (`Set`) and on cache misses/expired lookups, at most once per `min(TTL, 1m)` (once per minute at the default TTL); valid hits never sweep, and unexpired entries are never evicted. An idle cache or an all-hit workload may therefore retain expired entries until the next write, miss, or expired lookup; there is no hard entry cap or LRU eviction. Memory is bounded by aggregate write volume over `TTL + sweep lag`; per-IP rate limits bound each client's write rate, but the cache is shared across all clients and has no hard cap, so many client IPs or a raised limit can retain more entries. Restarting the process clears everything.
- **Concurrency:** the cache uses `sync.RWMutex`. Valid hits take only the read lock and return without mutating state; writes, misses, expired deletions, and sweeps take the write lock. A miss releases the read lock before taking the write lock, and each operation reads the injectable clock once. Expiry/cleanup behavior is tested deterministically with a fake clock, not real waits.

### Error format

Every error uses one envelope:

```json
{
  "error": {
    "code": "invalid_expression",
    "message": "Unexpected token '*' at position 5"
  }
}
```

| Status | `error.code` | Meaning |
| --- | --- | --- |
| `400` | `invalid_request` | Malformed JSON, missing/`null`/non-string `expression`, unknown fields, or trailing JSON. |
| `400` | `invalid_expression` | Lexical or syntax error: empty expression, invalid character, bad number, mismatched or missing parentheses, invalid operator sequence, incomplete expression, unknown function. |
| `400` | `division_by_zero` | Division by zero, or zero raised to a negative power. |
| `400` | `domain_error` | `sqrt` of a negative number, a negative base without an integer exponent, or any other non-real result. |
| `400` | `numeric_overflow` | A numeric literal too large for `float64`, or a result that overflows to `±Inf`. |
| `401` | `unauthorized` | Missing or invalid `X-API-Key`; no rate-limit headers are set and no quota is consumed. |
| `404` | `not_found` | No route matches the path. |
| `405` | `method_not_allowed` | Path exists, method does not. For known paths the response carries an `Allow` header listing supported methods (for example `GET` for `/api/v1/ping`, `POST` for `/api/v1/calculate`). |
| `413` | `payload_too_large` | Request body exceeds the 16 KiB limit. |
| `415` | `unsupported_media_type` | An explicit `Content-Type` other than `application/json`. |
| `429` | `rate_limit_exceeded` | The client IP's token bucket is empty; see `Retry-After` and the `X-RateLimit-*` headers. |
| `500` | `internal_error` | Unexpected server error; details are logged, never returned. |

Calculation error messages include a 1-based character position when the failure is tied to a token or operator (for example `Division by zero at position 3`); a whitespace-only expression reports `Expression is empty`. Parse errors never execute any code and no `eval` mechanism is used anywhere.

On `/api/v1/*`, authentication and rate limiting are attached to the route group and run before route resolution and request validation for standard HTTP methods: an unknown path or wrong standard method without a valid key returns `401`, a request with a valid key can return `429` ahead of `404`/`405`/`400` when that client IP's bucket is empty, and a malformed `/api/v1/calculate` request from an exhausted client IP returns `429` rather than `400`.

One router-level exception: HTTP methods outside Chi's recognized set (the standard methods; for example a custom `BREW`) are rejected by Chi with `405` **before** the `/api/v1` group middleware runs. Such requests are neither authenticated nor rate limited and never reach a handler; for a known path they still receive the correct `Allow` header, while on a nonexistent path they get `405` with no `Allow` header. Standard wrong methods (`POST /api/v1/ping`, `GET /api/v1/calculate`, `PUT`, `HEAD`, `OPTIONS`, …) do go through auth and rate limiting first, as tested.

### CORS

The API allows browser requests from origins listed in `CORS_ALLOWED_ORIGINS` (exact match; `*` wildcard supported). Preflight requests (`OPTIONS` with an allowed origin and `Access-Control-Request-Method`) are answered before auth and rate limiting and return `204` with:

- `Access-Control-Allow-Origin`: the request origin
- `Access-Control-Allow-Methods`: `GET, POST, OPTIONS`
- `Access-Control-Allow-Headers`: `Content-Type, X-API-Key`
- `Access-Control-Max-Age`: `600`
- `Vary: Origin`

Allowed actual responses (including error responses such as `401`, `413`, `415`, `429`, and `400`) also carry `Access-Control-Allow-Origin`, `Vary: Origin`, and:

- `Access-Control-Expose-Headers`: `Retry-After, X-RateLimit-Limit, X-RateLimit-Remaining, X-Request-Id`

Exposing those headers is what lets the browser-side API client read `Retry-After` on a `429` and show a precise retry hint. Disallowed origins receive no CORS headers.

## Architecture

### Backend request flow

```text
Chi router
  └─ global middleware: RequestID → request logging → CORS → panic recovery
       ├─ GET /healthz ──────────────────────────────► health handler
       └─ /api/v1 group
            └─ API-key auth → per-client-IP token bucket (in-memory, idle cleanup)
                 ├─ GET  /ping      ─────────────────► ping handler (also verifies user-entered keys)
                 └─ POST /calculate ─────────────────► request validation → compile/syntax check
                                                       → cache lookup (hit: return cached:true)
                                                       → evaluate → cache store (success only)
                                                       → respond cached:false
```

Layers are deliberately separate so each concern can be tested and replaced independently:

- **`internal/calculator`** — the pure expression engine. It imports only the Go standard library and knows nothing about HTTP, JSON envelopes, auth, or rate limiting.
  - `token.go` — tokenizer: runes → tokens (numbers, operators, parentheses, `%`, `sqrt` identifier), with 1-based rune positions and lexical errors (invalid character, malformed number, literal overflow).
  - `ast.go` — plain AST nodes: number, unary, binary, postfix percent, and `sqrt` function call.
  - `parser.go` — recursive-descent parser: tokens → AST, enforcing precedence, associativity, and syntax rules. It performs no arithmetic.
  - `eval.go` — AST evaluator: walks the tree with `float64`, checking division by zero, square-root domain, non-real powers, NaN, and overflow.
  - `errors.go` — typed `*calculator.Error` with a stable `Code`, a message, and an optional 1-based position.
  - `calculator.go` — `Compile(expression string) (*Compiled, error)` tokenizes and parses (syntax validation only), `(*Compiled).Evaluate()` walks the AST and normalizes negative zero, and `Evaluate(expression string) (float64, error)` remains the compile-then-evaluate convenience wrapper. The engine knows nothing about caching.
- **`internal/httpapi`** — Chi router and middleware; handlers for health, ping, and calculate. `calculate.go` handles JSON decoding/validation, the 16 KiB body limit, content-type checks, `Compile` syntax validation, the cache lookup/evaluate/store sequence (only successful evaluations are stored), and mapping `*calculator.Error` to `400` codes. It is the only place calculation results become HTTP responses; cached and freshly evaluated responses share the same `{"expression","result","cached"}` shape.
- **`internal/resultcache`** — standalone, concurrency-safe in-memory TTL cache for successful results. It knows nothing about HTTP, JSON, auth, or the engine: callers pass the exact expression string and a `float64`. `DefaultTTL` is 5 minutes; `New(ttl, WithClock(...))` supports an injectable clock; `Get`/`Set` use `sync.RWMutex` (valid hits take only the read lock). Expired entries are deleted lazily on read and swept opportunistically on writes and misses/expired lookups at most once per `min(TTL, 1m)`; there is no background goroutine, no `Close`, and no hard entry cap. One cache is created per server process; it is not shared across instances and is lost on restart.
- **`internal/auth`** — API-key middleware, separate from handlers and rate limiting. It compares SHA-256 digests of the configured `CALCULATOR_API_KEY` and the `X-API-Key` header in constant time, fails closed, and returns the shared `401` envelope. It never logs the key and stores no key material in the request context (no downstream consumer needs it).
- **`internal/ratelimit`** — generic per-key token-bucket limiter, HTTP middleware, and `ClientIP` extraction. It knows nothing about auth: the router supplies `ratelimit.ClientIP` as the key function. Buckets are concurrency-safe (`sync.Mutex`), refill lazily from capacity `RATE_LIMIT_REQUESTS` at `RATE_LIMIT_REQUESTS` per `RATE_LIMIT_INTERVAL`, report `X-RateLimit-*` headers, return `429` + `Retry-After` + the standard error envelope, and prune idle client entries once they have been idle for a full refill interval (at the next sweep, which runs during `Allow`).
- **`internal/httpjson`** — shared JSON response and error-envelope helpers used by handlers and middleware so error shapes stay consistent.
- **`internal/config`** — environment parsing/validation (`PORT`, `CALCULATOR_API_KEY`, `RATE_LIMIT_REQUESTS`, `RATE_LIMIT_INTERVAL`, `CORS_ALLOWED_ORIGINS`), testable without mutating process env.
- **`cmd/server`** — composition root and lifecycle: `main.go` loads config, registers OS signals and binds the listener (failing fast on config or port errors), then `server.go` (`newServer`, `serve`, `shutdownServer`) builds the router with its limiter and a fresh 5-minute result cache plus production read/write/idle timeouts, serves until `SIGINT`/`SIGTERM`, drains in-flight requests within 10s, and forces close on timeout. The lifecycle seam is tested without real signals or fixed ports.

Panics are recovered and returned as the standard JSON `500` envelope; stack traces are logged server-side. Request logs are structured (`log/slog`) and include method, path, status, duration, and request ID. The API key is never logged, and expression bodies are not logged.

### Calculation pipeline

1. **Validate the request** — require JSON content type (or omitted), read the body under the 16 KiB cap, decode a single JSON object with a string `expression` field, and reject malformed/unknown/trailing input with the standard envelope. No cache interaction happens before this or before auth/rate limiting.
2. **Compile (syntax validation)** — tokenize and parse the expression into an AST without evaluating it. Malformed characters/numbers, mismatched parentheses, missing operands, and invalid operator sequences fail here with `invalid_expression` (or `numeric_overflow` for a literal outside `float64`); these errors are returned as `400` and are **never** cached. A syntactically invalid expression therefore cannot return a cached value.
3. **Cache lookup** — look up the exact expression in the in-memory 5-minute cache. A valid hit returns the stored result with `"cached": true` immediately, skipping evaluation; an expired entry is a miss and is treated as absent.
4. **Evaluate** — on a miss, walk the AST with `float64`. Division by zero → `division_by_zero`; negative sqrt / non-real power → `domain_error`; `±Inf` → `numeric_overflow`; `NaN` is never returned. `0 ^ 0` is `1`; negative bases require integer exponents. Evaluation errors (`400`) and unexpected internal errors (`500`) are never cached.
5. **Store on success** — only a successful evaluation is written to the cache with a fresh 5-minute TTL, replacing any expired entry for that expression. Hits do not refresh TTLs.
6. **Respond** — return `{"expression": ..., "result": ..., "cached": true|false}` as JSON (same three keys for hits and misses), or map a typed engine error to the standard error envelope with `400`. No HTTP or JSON types exist inside the engine or the cache package.

In the backend evaluation path there is no use of `eval`, a third-party expression parser, or string-based arithmetic shortcuts. The frontend performs no expression evaluation either — it sends the expression string to the API and renders the returned number.

### Frontend structure

- **`src/services/calculatorApi.ts`** — the only network layer. It exposes `calculateExpression(expression, { apiKey, signal })` (`POST /api/v1/calculate`) and `verifyApiKey(apiKey, { signal })` (`GET /api/v1/ping`). Both send the user's key explicitly in `X-API-Key`; the key is never read from an environment variable or compiled into the bundle. The base URL is read lazily from `VITE_API_BASE_URL` (trimmed; default `http://localhost:8080`). Verification succeeds only on HTTP 200 with `{"message":"pong"}`; 401/429/5xx/network/malformed-2xx responses become typed `ApiError`s (`retryAfterSeconds` parsed from `Retry-After`). Aborts (from `fetch` or response-body reads) propagate as `AbortError`. The backend's additive `cached` boolean is ignored by the browser parser (it reads only `expression` and `result`), so no UI changes are needed for cache hits. No arithmetic is performed and no key is ever put into an error message.
- **`src/lib/expressionValidator.ts`** — syntax-only validation mirroring the Go tokenizer/parser: Go-compatible whitespace and Unicode identifier rules, ASCII decimal literals (including literal float64 overflow as `numeric_overflow`; underflow and leading zeros are valid), 1-based Unicode code-point positions, and Go-compatible error codes/messages/positions (`invalid_expression`, `numeric_overflow`). It uses an iterative pushdown state machine (no recursion, no AST, no evaluation), so deep inputs such as 2,000/8,000 nested parentheses or 16,000 unary minuses cannot overflow the JavaScript stack. Semantic failures (`1/0`, `sqrt(-4)`, `10^309`, `(-8)^(1/3)`) deliberately pass so the Go API evaluates them. `getIssueSelection` maps a rune position to a UTF-16 selection range for highlighting.
- **`src/lib/apiKeyStorage.ts`** — session-only storage helper (`calculator.api-key` in `sessionStorage`; read/write/clear, trimmed; never `localStorage` or cookies; storage failures degrade to in-memory). It is only called with a key that the API verified.
- **`src/lib/errors.ts`** — maps `ApiError`, local validation issues, and empty input to display-ready `{ tone, title, message, hint?, code?, status?, inputInvalid, position?, selection? }`: 400 engine codes keep the backend message/position; local syntax/overflow errors use the Go-compatible message without HTTP/code chips; 401/429/500/404/405/413/415/network/invalid-response/missing-key have specific guidance; verification-401 and calculation-401 copy are tailored. Constraint lookup is prototype-safe (`Map`), and `inputInvalid` marks only expression-caused failures for `aria-invalid`.
- **`src/hooks/useApiKey.ts`** — owns the session key and dialog state: reads `sessionStorage` on load (no stored key → dialog opens automatically with **no** network call; stored key → no dialog and no mount ping), opens update mode prefilled with the current key, clears the stored key and opens the dialog with an "API key rejected" error on a calculation 401, and writes the session key only after successful verification.
- **`src/hooks/useCalculation.ts`** — idle → loading → success | error state machine. It validates syntax first: empty or syntactically invalid input becomes a local error without any request. Valid expressions are sent with the session key; in-flight requests are aborted on a new submit/reset/unmount and stale responses ignored; a 401 is handed to the key dialog (no duplicate inline error, no auto-retry); a key change resets stale calculation state while the expression is preserved.
- **`src/components/`** — reusable, typed components:
  - `ApiKeyModal` — accessible, non-dismissible dialog (`role="dialog"`, `aria-modal`, labelled/described, focus trap, inert background, body-scroll lock, focus restore): password input with show/hide toggle, local empty validation, `aria-busy` verifying state with disabled submit and read-only input (no double submit), `ErrorPanel` for backend/transport errors, a **Submit & verify** primary button, and — in update mode — a prefilled current key plus **Restore current key** (refills the stored verified key and clears the error without closing or requesting). It closes only after successful verification; there is no Cancel/Escape/backdrop close.
  - `ErrorPanel` — shared assertive error alert (title, message, hint, optional HTTP/code chips) used by the dialog and result area.
  - `Calculator` — expression state, caret-aware keypad insertion, selection-aware backspace, clear, submit; passes the session key and 401 callback to `useCalculation`; highlights invalid expression input (rose border/ring + `aria-invalid`) and selects the offending rune for local validation errors.
  - `ExpressionInput` — auto-growing textarea; free typing; Enter and `=` submit instead of inserting a newline; `aria-invalid`/`aria-describedby` wiring.
  - `Keypad` / `KeyButton`, `ResultDisplay`, `ExampleExpressions`, `CalculatorHelp`, `Kbd`, `Icons` — keypad, idle/loading/result/error display, one-click examples, syntax/help notes (including browser validation and session-key disclosure), keyboard hints, and inline SVGs.
- **`src/App.tsx`** — page shell: brand header with a small API-key status (**API key configured** / **API key required**) and **Update API key** (or **Set API key**) action, hero, calculator workspace, examples/help rail, footer session-key disclosure, and the `ApiKeyModal` when open. The page behind the dialog is `inert` while it is open.
- **`src/lib/examples.ts`** — the five example expressions as pure data; no precomputed results.

TypeScript is configured with `strict`, `noUncheckedIndexedAccess`, `noImplicitReturns`, and `exactOptionalPropertyTypes`; there are no `any` types or non-null assertions in `src/`, and the root element is checked before mounting.

**No client-side math; syntax validation only.** The browser tokenizes and validates the same grammar as the Go parser so obvious mistakes never make a request, but it performs no arithmetic and has no evaluator, AST, `eval`, `new Function`, or precomputed results. Syntax-valid expressions that fail mathematically (division by zero, domain errors, overflow such as `10 ^ 309`) still go to the Go API, which validates independently and is the source of truth. Frontend validation is a usability aid, not a security boundary; direct API requests with invalid or malicious input are rejected by the backend. The API key is entered at runtime and kept in `sessionStorage` only — never bundled; see [Security notes](#security-notes). React StrictMode double-invokes effects in development, but requests are driven by explicit submits (and key verification by explicit dialog submits), so no duplicate API calls or mount-time pings occur.

## Testing

```bash
make test                      # go test ./... + npm test + tsc -b (frontend typecheck)
make test-backend-race         # go test -race ./...
make test-backend-shuffle      # go test -shuffle=on ./...
make typecheck                 # tsc -b

# Or individually
cd backend && go test ./...                      # all Go tests
cd backend && go test -race ./...                # race detector
cd backend && go test -shuffle=on ./...          # order-independent tests
cd backend && go test -cover ./...               # statement coverage per package
cd backend && go test ./internal/calculator/...  # engine only
cd backend && go test -fuzz=FuzzEvaluate ./internal/calculator        # optional engine fuzz
cd backend && go test -fuzz=FuzzCalculateHandler ./internal/httpapi   # optional handler fuzz
cd frontend && npm test                          # vitest run (523 tests)
cd frontend && npm test -- --sequence.shuffle --sequence.seed=16     # shuffled order
cd frontend && npm run typecheck                 # tsc -b
```

Current coverage: **98.7% of Go statements overall** across **22 Go test files** (**193 test functions + 2 fuzz targets**) — `auth`, `config`, `httpjson`, `ratelimit`, `resultcache`, and `httpapi` 100%; `calculator` 99.2%; `cmd/server` 84.6% (the composition root and process/lifecycle paths; real OS-signal wiring and `main` are covered by live smoke runs). The frontend has **523 tests** (App 104, API service 104, error mapping 48, expression validator 256, API key storage 11) and compiles under `strict`, `noUncheckedIndexedAccess`, `noImplicitReturns`, `exactOptionalPropertyTypes`, `noUnusedLocals`, `noUnusedParameters`, `verbatimModuleSyntax`, `erasableSyntaxOnly`, and `noFallthroughCasesInSwitch`.

**Reliability and dependency checks:**

- **Deterministic tests.** Limiter and cache TTL/cleanup use injected fake clocks; there are no `time.Sleep` calls or real 5-minute waits in tests. Handler tests use `httptest` (no live network); server lifecycle tests use ephemeral loopback listeners with channel-synchronized signals and watchdog timeouts; frontend tests mock `fetch`, reject unexpected requests, and use no artificial sleeps or fake-timer manipulation (only bounded RTL `waitFor` polling; the Retry-After HTTP-date tests stub `Date.now`).
- **Order and state isolation.** Go tests build fresh routers/clocks/caches per test and run cleanly under `-shuffle`; the frontend `afterEach` restores mocks, globals, and env stubs and clears `sessionStorage`/`localStorage`, so no test depends on the previous one. The frontend suite has been verified across **110 shuffled runs** (seeds 1–100 plus five repeats each of seeds 16 and 43).
- **Concurrency and fuzzing.** `go test -race ./...` and `make test-backend-race` cover the limiter, cache, compiled AST, handlers/middleware, and server lifecycle, including a mixed concurrent full-stack workload; `FuzzEvaluate` and `FuzzCalculateHandler` run their seed corpora under normal `go test` and can be extended (`-fuzz`). See the coverage bullets below.
- **Strict frontend typing and runtime validation.** No `any`, non-null assertions, `@ts-ignore`, `eval`, or `innerHTML`; untrusted JSON is cast only via `JSON.parse(...) as unknown` followed by runtime validation of API payloads/envelopes (`as const` appears only on literal data tables). `make test` now runs `tsc -b` as well, and `test-backend-race` / `test-backend-shuffle` make the reliability checks one command each.
- **Minimal dependencies.** Runtime dependencies are only `react` and `react-dom`; the Go module depends only on `chi` (standard library otherwise). Dev tooling is limited to Vite/Vitest, React Testing Library (plus its required `@testing-library/dom` peer), jest-dom, jsdom, Tailwind, TypeScript, and React types. `@types/node` was removed after confirming nothing in the frontend config/source needs Node globals (Vite/Vitest list it only as an optional peer; clean `npm ci --offline` verified without it). No coverage provider, ESLint stack, or test-only production seams/abstractions were added for coverage.

What is covered:

- **Backend — expression engine (Go stdlib `testing`, no external deps)**
  - Tokenizer: numbers and decimals, operators, parentheses, `%`, `sqrt`, whitespace, token positions; invalid characters/numbers, invalid UTF-8/NUL/non-ASCII digits, huge and 16,000-digit literals, and exact `float64` boundaries (a literal rounding to `MaxFloat64` is accepted; the halfway tie and values above overflow with `numeric_overflow`).
  - Parser: AST shapes proving precedence and associativity (`1 + 2 * 3`, `2 ^ 3 ^ 2`, `-2 ^ 2`, `10 - 3 - 2`, `8 / 4 / 2`, `50%`, `sqrt(9)`); syntax errors, incomplete expressions, mismatched parentheses, and positions; no evaluation in parser tests.
  - Evaluator / `Evaluate`: all supported operations, nested parentheses, precedence, associativity, unary minus, decimals, whitespace, `sqrt`, percentages (including postfix chains and error propagation through `%`, e.g. `(1/0)%`), negative bases, combined expressions, and negative zero; error cases for division by zero, negative sqrt, non-real powers, `0 ^ -1`, huge literals, overflow, empty/incomplete/invalid input, and unsupported syntax; exact `MaxFloat64` boundaries (`Max + 1` rounds to finite `Max`; `Max*2`, `Max*1.5`, `Max/0.5`, `Max+Max`, and `Max^2` overflow at the operator position; `Max*1`, `Max/2`, and `sqrt(Max)` stay finite); near-body-limit deep nesting (8,000 parentheses, 16,000 unary minuses, 1,000 nested `sqrt`, 8,000 terms, 400 `%`); defensive handling of foreign AST nodes/operators.
  - `Compile` / `(*Compiled).Evaluate`: syntax/lexical errors fail at compile time; semantic errors are deferred to `Evaluate`; nil/zero compiled values fail closed; compiled expressions are reusable and safe for concurrent evaluation; `Compile`+`Evaluate` and the `Evaluate` wrapper match the pre-cache engine on results, errors, positions, and `-0` normalization.
  - `FuzzEvaluate`: seed corpus runs under normal `go test`; arbitrary input must never panic, every error must be `*calculator.Error`, and every success must be finite. (Optional extended run: `go test -fuzz=FuzzEvaluate ./internal/calculator`.)
  - `FuzzCalculateHandler`: 39 seeds run two identical requests each through the full router; arbitrary bodies/content types must never panic or return 5xx (only 200/400/413/415), must keep the exact success/error JSON envelope, must return `cached:false` then `cached:true` for a valid first request, repeat errors identically without caching them, and never leak the API key into response bodies, headers, or logs; logs carry only fixed request fields (no expression, headers, or body), while success responses only echo the submitted expression as documented. (Optional extended run: `go test -fuzz=FuzzCalculateHandler ./internal/httpapi`.)
- **Backend — HTTP layer**
  - Config: defaults (`CALCULATOR_API_KEY` required, 60 requests / 1m, port 8080, CORS origins), custom values, invalid ports/rate requests/intervals, old env names ignored, CORS origin parsing.
  - Auth: missing/empty/wrong/prefix/suffix keys, wrong header-name casing, case-sensitive key values, and an empty configured key failing closed, on both `/api/v1/ping` and `/api/v1/calculate`; duplicate `X-API-Key` headers use the first value only (a later valid duplicate cannot rescue a wrong/empty first one); padded/embedded-space keys, 4096-byte exact keys, off-by-one and 8192-byte wrong keys; key never logged; unauthenticated requests consume no rate-limit quota; health is public.
  - User-entered key verification & key-exposure safety: `/healthz` fixed and key-independent; ping missing/wrong/wrong-case/query-only keys → identical `401` with no quota consumed; valid key → `200 {"message":"pong"}` + rate headers; exhausted bucket → `429`; no dedicated verification route exists; a sweep of responses, headers, CORS preflight, error paths, panic/500, and logs finds no configured or presented key, no response `X-API-Key`, and no cookie; request logs omit keys, headers, query strings, and bodies. Direct requests carrying invalid/malformed input are rejected independently of the browser.
  - Rate limiter: capacity/refill with an injected clock (including backward clock jumps: no tokens are conjured, retry delay is unchanged, and later forward refill counts from the last real use), per-client-IP isolation, same-IP-different-port sharing, IPv4/IPv6, idle-entry cleanup, concurrency safety including concurrent cleanup, `Retry-After` rounding and overflow-safe clamping for extreme intervals, middleware headers, `429` + `Retry-After`, and the 60-requests-per-minute default. HTTP-level concurrency tests mix ping/calculate across clients and assert exactly `limit` successes per IP.
  - Router/handlers: health, ping, `401`, `429`, CORS preflight/allowed/disallowed origins, `404`, `405` with `Allow`, protected-method handling (HEAD/OPTIONS/PUT/DELETE), and `Access-Control-Expose-Headers` on allowed responses (including `401`); per-IP quota shared across ping/calculate; `/healthz` and allowed-origin preflight exempt; exhausted valid-key clients get `429` before routing 404/405; a shared error-envelope matrix across `400/401/404/405/413/415/429/500` (status, content type, `nosniff`, CORS, no internal leaks).
  - Calculate endpoint: example response and echo (including decoded JSON escapes), expression table (nested/precedence/associativity/sqrt/percent/decimals/whitespace), auth, shared per-IP quota, CORS on success and error responses (including `400`, `413`, and `415`), malformed/missing/null/empty/wrong-type requests, whitespace-only bodies, invalid UTF-8 outside strings, duplicate/repeated keys with wrong-type first/last values, unknown fields, trailing data, JSON field matching, content-type variants, 16 KiB body limit (`413`) including malformed oversized and unknown-length bodies plus the exact 16,384-byte boundary, body-read failures (`400`), valid surrogate pairs, invalid UTF-8/lone-surrogate bodies, deep nesting near the body limit, expression error mapping (syntax/domain/div-zero/overflow, including through postfix `%`), `405` with `Allow: POST`, extension-method (`BREW`) behavior, negative-zero normalization, and the `cached` flag on miss/hit responses.
  - Ordering and failure paths: auth runs before rate limiting (wrong/missing/wrong-case keys return `401` and consume no quota); authenticated malformed/415 requests still spend one token; an exhausted bucket returns `429` before the body is parsed; source ordering is content-type → body/JSON → compile → cache → evaluate (`TestRequestOrderingUnderRateLimit`). The previously unreachable non-engine error path is tested directly: `writeCalculatorError` returns the generic `500` envelope with no `cached`/internal details and logs only the stage and error (`httpapi` is now at 100% statement coverage, without adding a production seam).
  - Middleware: panic recovery as JSON `500` (including CORS headers and request ID when the origin is allowed, and partial-write behavior), request IDs, implicit-`200` logging, duplicate `WriteHeader` handling, `http.ResponseController` flushing through wrappers, configurable CORS list parsing, and structured logging that never records API keys, headers, query strings, or request bodies.
  - Concurrency & fuzzing: `TestMixedConcurrentHTTPRequests` runs 52 concurrent requests plus a follow-up across four client IPs (including IPv6) mixing auth failures, a 20-request bucket exhausted to exactly 20 allowed / 10×`429`, cache hits and misses, valid and invalid calculations (`1 / 0`, `sqrt(-4)`, syntax, malformed JSON), ping/calculate, CORS/no-CORS, and asserts per-request status/body/`cached`/envelope, aggregate partitions, cache state, exactly one log line per request with only fixed fields, no 5xx, no key material in responses, and no keys, expressions, headers, or bodies in logs. `FuzzCalculateHandler` fuzzes arbitrary bodies/content types through the full router; see the engine/testing bullets above.
  - Server lifecycle (`cmd/server`): config-error paths (missing key, invalid port/rate values, legacy env ignored, no secret leaks), port-conflict failure, signal-driven graceful shutdown, draining an in-flight request, forced shutdown after the timeout, serve-error propagation via an injected listener/signal seam, and per-server cache isolation.
- **Result cache (`internal/resultcache` + HTTP integration) — deterministic fake clocks, no real-time waits**
  - Unit (100% of statements): `DefaultTTL` is exactly 5 minutes; invalid TTL panics; nil options/clock are ignored; miss/hit; valid before expiry and expired at exactly +5m (±1ns boundary); hits do not refresh TTL; overwrite refreshes value and expiry; exact-expression keys (whitespace/Unicode variants independent); lazy expired removal; sweep on `Set`, on `Get` miss, and on expired `Get` removes expired entries while preserving unexpired ones; sweep interval is `min(TTL, 1m)` and runs at most once per interval; zero-time clock; memory bounded under sustained writes; concurrent reads/writes, concurrent clock advance/sweeps, and one clock read per operation under `-race`.
  - HTTP integration: first request `cached:false`, second identical `cached:true` with the same three-key JSON shape and echo/CORS; a pre-seeded sentinel result proves cache hits bypass evaluation; TTL expiry/re-store at the 5-minute boundary via the shared fake clock; independent expressions, whitespace variants, long expression keys, and `-0` normalization on miss and hit; malformed JSON, missing/empty, syntax, lone-surrogate, literal overflow, division-by-zero, domain, and overflow errors repeat identically and are never cached; validation-before-cache (pre-seeded syntax-invalid key still returns `400`); auth-before-cache (missing/wrong/case-wrong keys still `401` even for a warm key); rate-limit-before-cache (cached hits consume quota and an exhausted bucket returns `429`, not a cached `200`); warm concurrent hits; required-`Cache` panic; cached and non-cached error/success contract compatibility.
- **Frontend (Vitest + React Testing Library; 523 tests, mocked `fetch`)**
  - API key dialog/session, API transport, error mapping, and storage (App 104, API service 104, errors 48, storage 11 across suites): initial auto-open with no key and no mount request; no dialog with a valid session key and no mount ping; password input + reveal; empty/whitespace rejected locally with no request; backend 401 shows a clear error, keeps the dialog open, marks the input invalid, and stores nothing; verification succeeds only on HTTP 200 `{"message":"pong"}` (200 HTML/`{}`/wrong message, 429 with `Retry-After`, 500, network failure all keep the dialog open and preserve an existing key); loading/`aria-busy`/disabled submit/no double submit; non-dismissible Escape/backdrop/focus trap/inert background; update mode prefilled, wrong replacement keeps the old key, Restore current key, unchanged submission verifies and closes; calculation 401 clears the stored key, opens the dialog with an "API key rejected" error, preserves the expression, and does not auto-retry; new session (empty `sessionStorage`) re-prompts; `sessionStorage` only (no `localStorage`/cookies); every protected request carries the explicit key in `X-API-Key`.
  - Transport/error edges: request/response contracts (JSON, content-type, exact URL/key, abort passthrough, default/trimmed/base-path values), additive `cached` tolerance (`true`, `false`, extra fields, malformed `cached` ignored; only `expression`/`result` surfaced), malformed/empty/non-JSON/array/primitive bodies, malformed error envelopes, `statusText` fallback, AbortError shapes from fetch and body reads, non-abort body-read failures, and network failures; `Retry-After` parsing for integer/decimal/whitespace seconds (rounded up), future HTTP-dates (rounded up), and rejection of zero/negative/blank/`Infinity`/NaN/overflow/past-date values — with a new safe-integer guard so unrepresentable huge delays fall back to the generic wait hint rather than rendering an absurd seconds value; prototype-safe error-code mapping and code-only/status-only fallbacks; storage getter/`getItem`/`setItem`/`removeItem` failure matrix.
  - Test isolation: the shared `afterEach` cleans up RTL, restores mocks/globals/env stubs, and clears session/local storage even after failed assertions; suite verified across 110 shuffled runs.
  - Expression validator (256 tests): grammar-parity table covering valid arithmetic, precedence, nested parentheses, unary minus, decimals, exponentiation, square root, percentages, whitespace, and combined expressions; invalid characters, invalid numbers, missing operands, invalid operator sequences, unbalanced parentheses, invalid function/sqrt syntax, invalid exponentiation, and empty/whitespace input with Go-compatible messages and rune positions; Go whitespace/identifier/quoting parity; literal overflow vs. semantic pass-through (`1/0`, `sqrt(-4)`, `10^309`, `(-8)^(1/3)` pass); UTF-16 selection mapping including `𝕏 + @`; stack-safe deep inputs (2,000/8,000 parentheses, 16,000 unary minuses, 1,000 nested `sqrt`).
  - Calculator UI/validation integration: invalid expressions never fetch and show the local Go-compatible message/position with `aria-invalid` + selection highlight and no HTTP/code chips; valid expressions send `X-API-Key` and render backend results (including `cached:true|false` and malformed-`cached` tolerance); keypad-built nested parentheses (`((2+3)*4)`) calculate through the API; syntax-valid semantic errors reach the backend and render its 400 error; a defensive backend `invalid_expression` is still displayed; a 401 without an error envelope still opens the API key dialog via the status path and recovers; malformed/huge `Retry-After` values fall back to a wait hint and recover on retry; all existing calculator behaviors (23-key keypad, five examples, loading, abort/stale handling, 429 retry, touch/keyboard behavior, `aria-invalid`/live-region semantics, API-result-vs-local-math proof) remain covered.
  - Tests mock `fetch`; no real network or backend is required. Backend tests separately cover direct invalid/malformed requests, so the API stays the source of truth.

## Scope and next steps

Implemented:

- Foundation: repository tooling, layered Go API (API-key auth via `CALCULATOR_API_KEY`, per-client-IP token-bucket rate limiting with idle cleanup, CORS, logging, recovery, graceful shutdown), and test setup for both apps.
- Backend expression engine: hand-written tokenizer, recursive-descent parser, AST evaluator, and typed errors with `float64` semantics.
- `POST /api/v1/calculate` with JSON validation, body limit, content-type handling, consistent error envelopes/status codes, and comprehensive handler test coverage (including malformed/oversized bodies, extension methods, deep nesting, and CORS on errors).
- **Frontend calculator:** responsive React + TypeScript + Vite + Tailwind expression calculator with free-typing input, a full keypad (including parentheses, `sqrt(`, `%`, `^`), five one-click examples, API-only results with echoed expression, loading state, and meaningful 400/401/429/500/network/missing-key errors.
- **API key prompt & session auth:** automatic, non-dismissible API key dialog with password input, local empty validation, backend-verified submission (`GET /api/v1/ping`, only `200 {"message":"pong"}` closes), clear 401/429/500/network errors, update mode with prefilled current key and Restore, a configured/required header indicator, and `sessionStorage` persistence for the browser session. No key is bundled or read from frontend env; calculation 401 clears the stored key and reopens the dialog. All protected requests send `X-API-Key`.
- **Browser syntax validation:** a stack-safe, syntax-only tokenizer + iterative parser mirrors the Go grammar, messages, and rune positions; invalid input is blocked locally with actionable errors and input highlighting, while valid and semantic-error expressions reach the backend. The Go API remains the independent source of truth for validation, auth, and evaluation.
- **In-memory result cache:** a separate `internal/resultcache` package caches successful results for 5 minutes keyed by the exact expression, with `sync.RWMutex` concurrency safety, lazy expiry plus opportunistic expired-entry sweeps, injectable clocks for deterministic tests, and no external cache/database/Redis. The handler compiles/validates, checks the cache, evaluates on misses, stores only successes, and returns a uniform `{"expression","result","cached"}` response; auth, rate limiting, and syntax validation always run before the cache.
- Reliability hardening from the test/reliability review: server lifecycle seam + tests, race/shuffle/fuzz-verified limiter/cache/handlers, a mixed concurrent full-stack HTTP workload, calculate-handler fuzzing, malformed-vs-throttled ordering, direct coverage of the unexpected-error `500` path, deterministic fake clocks, prototype-safe frontend error mapping, abort/body-read handling, `Retry-After` safe-integer fallback, cached-contract tolerance, global frontend test isolation, touch/keyboard focus fixes, `aria-invalid` semantics, stricter TypeScript checks, `@types/node` cleanup, race/shuffle/typecheck Make targets, and **22 Go test files (193 tests + 2 fuzz targets) / 523 frontend tests**.
- README, Makefile, env examples, and API documentation.

**Not implemented yet (intentionally):**

- Calculation history (persisted or session list), shareable expression links, result precision/rounding controls, additional functions/constants, and offline mode. Every displayed result comes from the Go API.
- Other functions/constants, factorials, modulo, implicit multiplication, unary plus, scientific notation, and arbitrary-precision arithmetic (see [Expression language](#expression-language)).
- Persistent API-key storage, user accounts/sessions, per-user keys, and multi-instance rate-limit/cache storage (the API key is deliberately `sessionStorage`-only; the cache is per-process in-memory; no database, no external auth, no Redis).
- Configurable cache TTL or size, a hard entry cap/LRU eviction, request coalescing/single-flight, cache metrics, or cross-process cache invalidation. The TTL is fixed at 5 minutes and memory is bounded by aggregate write volume over `TTL + sweep lag` (per-IP rate limits bound each client's write rate, not total memory), not by a fixed cap.
- Semantic or arithmetic validation in the browser: the frontend checks syntax only; division by zero, domain errors, and overflow are always decided by the Go API.
- Browser-level request timeout and a React error boundary: in-flight requests abort on expression edit, unmount, or key change, and the Go server enforces read/write/idle timeouts, but a network stall otherwise leaves the loading state until the user edits/navigates; a render exception would surface as a blank app. These remain future hardening options, not current guarantees.

Suggested next steps: add optional calculation history, extend the expression language (e.g., more functions) with matching backend tests and browser-parser parity tests, make cache TTL/size configurable with metrics if deployment needs it, or harden deployment with server-side sessions/backend-for-frontend instead of a shared browser-entered key, TLS, and edge rate limiting.

## Security notes

- **API key handling.** The expected key is read at startup from `CALCULATOR_API_KEY` only; it has no default and is never hardcoded in the source. The server refuses to start if it is missing or blank. Clients send it in `X-API-Key`; comparison is constant-time over SHA-256 digests, missing and invalid keys return the same `401`, and key values are never written to logs (request logs record only method, path, status, timing, request ID, and remote address). Keep `backend/.env` out of version control and use a long random key anywhere the server is reachable by others.
- **The session API key is browser-visible; no key is bundled.** The frontend never reads the key from env or build config. The user enters it in the dialog; it is verified with `GET /api/v1/ping` and kept in `sessionStorage` for the tab session, then sent as `X-API-Key` only to `ping`/`calculate`. `sessionStorage` is readable by anyone with access to the browser or devtools (and by script on the page), and disappears when the browser session ends; it is not a protected secret or production-grade auth. The expected key never appears in public responses, headers, CORS preflight, or logs, and there is no public endpoint that exposes it. Keep `backend/.env` out of version control, share the key out-of-band, and use a strong random value (`openssl rand -hex 24`). A real deployment would replace a shared browser-entered key with server-side sessions, a backend-for-frontend, or per-user auth.
- **Frontend validation is usability, not security.** The browser checks syntax only and never evaluates. The Go API validates and authenticates every request independently (malformed JSON, invalid syntax, invalid keys, oversized bodies, and malicious direct requests are rejected regardless of the UI); semantic errors and all results are decided server-side. Never rely on client-side validation for access control or correctness.
- **Expression evaluation is not code execution.** Expressions are parsed by a small recursive-descent parser and evaluated over a float64 AST; there is no `eval`, shell, template expansion, or reflection. Request bodies for `/api/v1/calculate` are capped at 16 KiB and must be a single JSON object with a string `expression`; unknown fields and trailing data are rejected (field-name matching follows Go's `encoding/json`, as noted in the API reference).
- **The result cache holds only expressions and results.** The in-memory cache stores the exact expression string and its finite `float64` result — never API keys, request headers, client IPs, or logs. Every lookup still requires a valid key and consumes rate-limit quota, and syntax validation runs before the cache; errors are never stored, and there is no public cache/introspection endpoint. Memory is per process, shared across all clients, and bounded by aggregate write volume over the 5-minute TTL plus sweep lag; per-IP rate limits bound each client's write rate, not total memory. There is no hard entry cap, so an authenticated high-cardinality workload — or many client IPs / a raised rate limit — can retain roughly `rate × TTL` entries per client IP; apply an edge limit or add a cap if that matters for the deployment. Restarting clears the cache; multiple instances do not share it.
- **Resource bounds:** the body limit bounds expression size; there is no separate token/AST size limit, and recursion depth follows expression nesting within that byte cap. Rate limiting bounds authenticated request volume per client IP, and cache cleanup bounds retained results by TTL and write volume. If the API is exposed to untrusted clients, add an edge limit as well.
- **Rate-limit scope and memory.** Rate limiting is per client IP in process memory (direct `RemoteAddr`, `X-Forwarded-For` is not trusted). It does not persist across restarts or coordinate across instances. Idle client entries are pruned once they have been idle for a full refill interval, but cleanup is opportunistic (it runs on request activity, at most once per minute), so a burst of many distinct source addresses — for example IPv6 rotation — can grow the map within a sweep window; use an edge limiter or hard cap in front if that matters. Because authentication runs before rate limiting, invalid-key attempts (including failed dialog verifications) return `401` without consuming quota; a valid verification consumes one token from the same per-IP bucket as calculations (a 429 is a rate-limit verdict, not a bad key). Cache hits are still rate limited: every `POST /api/v1/calculate`, cached or not, consumes one token, so an exhausted bucket returns `429` even for a cached expression. An internet-facing deployment should add edge/gateway rate limiting to slow credential guessing. Clients behind the same NAT share an IP and therefore a quota; behind a reverse proxy all requests appear to come from the proxy's IP, so apply per-client limiting at the proxy/edge or adjust deployment topology. The server speaks plain HTTP locally; terminate TLS at a reverse proxy on untrusted networks.
- Error responses include only stable codes, user-facing messages, and character positions for expression errors; internal details and stack traces are logged, never returned.
- CORS is an explicit allowlist of exact origins; avoid `*` outside local experimentation.
- The API binds all interfaces on `PORT`; there is no separate bind-host setting yet. On an untrusted network, firewall the port or front the API with a reverse proxy, and terminate TLS there — the server itself speaks plain HTTP (appropriate for local development).

## Troubleshooting

| Symptom | Fix |
| --- | --- |
| `go: command not found` | Install Go 1.24+ (`brew install go` on macOS) and reopen your terminal. |
| Vite fails with an unsupported Node version | `nvm use` (uses `.nvmrc` → Node 24) or install Node 24.15+ / Node 22.22.2+. |
| Vite exits because port 5173 is in use | Stop the process using it (`lsof -i :5173`) or run `cd frontend && npm run dev -- --port 5174`; then add that origin to `CORS_ALLOWED_ORIGINS` and restart the backend. |
| Backend exits with a missing `CALCULATOR_API_KEY` error | `backend/.env.example` deliberately ships `CALCULATOR_API_KEY=` empty. Generate a key (`openssl rand -hex 24`), set it in `backend/.env`, then run `make dev-backend` (or source `backend/.env` before `go run`, since the binary does not load `.env` itself). Old `API_KEY` variables are ignored. |
| API key rejected in the UI | Click **Update API key** (or enter the key in the dialog) and submit the key that matches `backend/.env`'s `CALCULATOR_API_KEY`; a rejected key is never stored and a calculation `401` removes the rejected session key. If you changed the backend key, restart the backend first. |
| API key dialog keeps appearing | The key is stored in `sessionStorage` for the current tab/session only; closing the session, opening a new independent tab/window, or clearing site data asks again (duplicating a tab can copy `sessionStorage`). Enter the key at the prompt. In private/sandboxed contexts `sessionStorage` may be unavailable, so the key is kept in memory only for that page. |
| I closed the API key dialog and can't get it back | The dialog is intentionally non-dismissible until a key is verified; reload the page and enter a valid key (or use **Update API key** when a session key is already configured). |
| An invalid expression shows an error but no network request | Expected: the browser syntax validator rejected it before calling the API. Fix the reported position; the Go API still validates independently for direct requests. |
| A syntax-valid expression returns a backend 400 (e.g. `1 / 0`, `sqrt(-4)`, `10 ^ 309`) | Expected: the browser validates syntax only; division by zero, domain errors, and overflow are decided by the Go engine and shown with its message/HTTP/code. See [Error format](#error-format). |
| The second identical request returns `"cached": true` (or cached results seem stale) | Expected: successful results are cached for 5 minutes by exact expression. Errors are never cached; hits do not refresh the TTL; a new successful evaluation after expiry stores a fresh 5-minute entry. See [Caching](#caching). |
| A repeated expression still gets `429` or an empty-cache/cold response after restart | `429` is rate limiting, which runs before the cache and counts cached hits too — wait for the bucket to refill. The cache is per-process in-memory and empty after restart; whitespace/case variants are separate keys (`"2 + 2"` ≠ `"2+2"`). |
| A client rejects the extra `cached` field or expects the old 2-key body | Success responses now always include `cached` (`true` on a hit, `false` on a fresh evaluation) alongside `expression` and `result`; error envelopes are unchanged. Clients should ignore unknown additive fields (the bundled frontend does). |
| UI says it cannot reach the API | Start the backend, confirm `VITE_API_BASE_URL` in `frontend/.env` matches its `PORT`, and make sure the page origin is listed in `CORS_ALLOWED_ORIGINS`; restart Vite after env changes. |
| Browser reports a CORS error | The page origin (`http://localhost:5173`) must be listed in `CORS_ALLOWED_ORIGINS`; restart the backend after changing it. |
| Port 8080 is in use | Set `PORT` in `backend/.env` and `VITE_API_BASE_URL` in `frontend/.env` to the new port, then restart both. |
| Rate limit hit while testing | Wait for the current client IP's bucket to refill (`RATE_LIMIT_REQUESTS` per `RATE_LIMIT_INTERVAL`, default 60 per minute) or raise those values and restart the backend. Behind a shared IP/proxy, other clients may be consuming the same bucket; see [Rate limiting](#rate-limiting). |
| `POST /api/v1/calculate` returns `400` | Read `error.code` and `error.message`: `invalid_expression` is syntax, `division_by_zero` / `domain_error` / `numeric_overflow` are evaluation limits, `invalid_request` is JSON/field shape. See [Error format](#error-format). |
| `POST /api/v1/calculate` returns `415` or `413` | Send `Content-Type: application/json` (or omit it) and keep the JSON body under 16 KiB. |

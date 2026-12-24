# Calculator

A full-stack expression calculator built as a technical assignment: a React + TypeScript + Vite + Tailwind CSS frontend and a Go + Chi REST API with a hand-written expression engine, API-key authentication, and per-client-IP token-bucket rate limiting.

> **Milestone 3 — Full-stack calculator.** The Go backend evaluates complete mathematical expressions through `POST /api/v1/calculate`: nested parentheses, operator precedence and associativity, unary minus, decimals, percentages, `sqrt`, exponentiation, and explicit errors for invalid input, division by zero, domain errors, and overflow. All calculator endpoints require an API key (`CALCULATOR_API_KEY`, sent as `X-API-Key`) and are rate limited per client IP (default: 60 requests per minute). The React frontend provides a responsive expression calculator with a keypad, sample expressions, loading states, and friendly validation/API errors; it sends every expression to the backend and never evaluates math in the browser.

## Stack

| Layer | Technology |
| --- | --- |
| Frontend | React 19, TypeScript 7, Vite 8 |
| Styling | Tailwind CSS 4 (`@tailwindcss/vite`) |
| Backend | Go 1.24+ (verified with Go 1.27.5) |
| Expression engine | Hand-written tokenizer, recursive-descent parser, AST evaluator (Go standard library only; no `eval` or parser libraries) |
| HTTP router | Chi v5 |
| API | REST with JSON |
| Frontend tests | Vitest 5, React Testing Library, jest-dom, jsdom |
| Backend tests | Go standard `testing` package (`httptest`, no external test libraries) |
| Data / storage | None — no database, no Redis; rate-limit state is in memory |

## Project structure

```text
calculator/
├── backend/
│   ├── cmd/server/           # composition root: config, server, graceful shutdown
│   ├── internal/
│   │   ├── auth/             # API-key authentication middleware
│   │   ├── ratelimit/        # per-client-IP in-memory token bucket, cleanup, middleware
│   │   ├── httpapi/          # Chi router, middleware, handlers (health, ping, calculate)
│   │   ├── httpjson/         # shared JSON / error-envelope helpers
│   │   ├── config/           # environment configuration and validation
│   │   └── calculator/       # expression engine: tokenizer, parser, AST, evaluator, errors
│   ├── .env.example
│   ├── go.mod
│   └── go.sum
├── frontend/
│   ├── src/
│   │   ├── components/       # Calculator, ExpressionInput, Keypad/KeyButton, ResultDisplay, examples, help, icons
│   │   ├── hooks/            # useCalculation: request lifecycle, abort/stale handling
│   │   ├── lib/              # error → UI mapping, example expressions
│   │   ├── services/         # calculatorApi: POST /api/v1/calculate transport
│   │   ├── test/             # Vitest setup
│   │   ├── App.tsx           # calculator page shell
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

# 2. Terminal A — start the Go API
make dev-backend

# 3. Terminal B — start the Vite dev server
make dev-frontend
```

Open <http://localhost:5173>. Type an expression (for example `(5 + 3) * 2`) or click one of the example chips; the page sends it to `POST /api/v1/calculate` and displays the result. Both servers must be running, and `VITE_CALCULATOR_API_KEY` in `frontend/.env` must match `CALCULATOR_API_KEY` in `backend/.env`. The frontend never evaluates expressions itself — every result comes from the Go API.

> **Demo credential:** `VITE_CALCULATOR_API_KEY` is compiled into the browser bundle and is visible to anyone using the app. It is a demonstration credential for this assignment, not a production secret. See [Security notes](#security-notes).

### Without make

```bash
# Backend
cd backend
cp .env.example .env          # only if backend/.env does not exist yet
go mod download
set -a && . ./.env && set +a  # load PORT, CALCULATOR_API_KEY, rate-limit and CORS settings
go run ./cmd/server

# Frontend (second terminal)
cd frontend
cp .env.example .env          # only if frontend/.env does not exist yet
npm install
npm run dev
```

For the backend you can also export the variables manually (for example `CALCULATOR_API_KEY=dev-api-key-change-me go run ./cmd/server`) — `CALCULATOR_API_KEY` is required and the server exits with a clear error if it is missing. The Go binary reads environment variables only; it does not load `.env` by itself (`make dev-backend` sources it for you).

Both `.env` files are git-ignored; only `.env.example` files are committed. The example API key is for local development only — change it if you expose the server beyond your machine. No API key is hardcoded in the Go source; it is read at startup from `CALCULATOR_API_KEY`.

## Build

```bash
make build             # backend binary + frontend production bundle

# Or individually
cd backend && go build -o bin/server ./cmd/server
cd frontend && npm run build
```

- **Backend binary:** `backend/bin/server` (git-ignored). Export the values from `backend/.env` before running it, or use `make dev-backend` for local development.
- **Frontend bundle:** `frontend/dist` (git-ignored). Vite inlines `VITE_*` values at build time, so set `VITE_API_BASE_URL` and `VITE_CALCULATOR_API_KEY` before `npm run build` when targeting a different API origin. Serve the bundle from any static host and add that host's origin to `CORS_ALLOWED_ORIGINS`.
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

The backend reads only these names; the older `API_KEY`, `RATE_LIMIT_RPS`, and `RATE_LIMIT_BURST` variables are not read, so update an existing `backend/.env` if you are upgrading from an earlier revision. The frontend's API-key variable was likewise renamed from `VITE_API_KEY` to `VITE_CALCULATOR_API_KEY`; update any existing `frontend/.env`.

### Frontend (`frontend/.env`)

| Variable | Default | Description |
| --- | --- | --- |
| `VITE_API_BASE_URL` | `http://localhost:8080` | Base URL of the Go API. Trailing slashes are trimmed. |
| `VITE_CALCULATOR_API_KEY` | empty | Demo API credential sent as `X-API-Key` on `POST /api/v1/calculate`. Must match the backend's `CALCULATOR_API_KEY` (the frontend check reports "API key rejected" on 401). If empty, submitting an expression shows setup guidance and makes no request. |

Vite only exposes variables prefixed with `VITE_` to the browser. **`VITE_CALCULATOR_API_KEY` is compiled into the client bundle and is visible to anyone using the browser — it is a demonstration credential, not a protected secret.** Vite environment variables do not protect client-side values; see [Security notes](#security-notes).

## API reference

Base URL: `http://localhost:8080`. All responses that carry a body are JSON; allowed-origin CORS preflight responses are `204` with an empty body.

| Method | Path | Auth | Rate limited | Success response |
| --- | --- | --- | --- | --- |
| `GET` | `/healthz` | Public | No | `200 {"status":"ok"}` |
| `GET` | `/api/v1/ping` | `X-API-Key` | Yes | `200 {"message":"pong"}` |
| `POST` | `/api/v1/calculate` | `X-API-Key` | Yes | `200 {"expression":"...","result":16}` |

`GET /api/v1/ping` is a protected connectivity probe. `POST /api/v1/calculate` evaluates a mathematical expression. Requests to `/api/v1/*` using standard HTTP methods run authentication, then rate limiting. Methods outside Chi's recognized set (for example a custom `BREW`) are rejected by Chi with `405` before the group's auth/rate-limit middleware runs and never reach a handler — see [Error format](#error-format).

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
  "result": 16
}
```

```bash
curl -i http://localhost:8080/api/v1/calculate \
  -H 'Content-Type: application/json' \
  -H 'X-API-Key: dev-api-key-change-me' \
  -d '{"expression":"(5 + 3) * (10 - 2) / 4"}'
# HTTP/1.1 200 OK
# Content-Type: application/json
#
# {"expression":"(5 + 3) * (10 - 2) / 4","result":16}
```

Request rules:

- The body must be a **single JSON object** with an `expression` field whose value is a **string**. Unknown fields, trailing JSON values, and non-string values are rejected with `400 invalid_request`. Field matching follows Go's `encoding/json`: `expression` is matched case-insensitively (so `Expression` is accepted) and the last occurrence of a repeated key wins; prefer the exact lowercase field name.
- A missing or `null` `expression` field returns `400 invalid_request`. An empty or whitespace-only expression returns `400 invalid_expression`.
- `Content-Type: application/json` is expected. An explicitly different media type (for example `text/plain`) returns `415 unsupported_media_type`; an omitted `Content-Type` is tolerated and the body is still parsed as JSON. Parameters such as `charset=utf-8` are allowed.
- The request body is limited to **16 KiB**; any body larger than that returns `413 payload_too_large`, even if its contents are malformed or the length is only known while streaming (chunked). The limit is checked before JSON decoding.
- The response echoes the decoded `expression` string as submitted (including whitespace; JSON escapes are decoded before evaluation and echo) and returns `result` as a JSON number computed with `float64`. `-0` is normalized to `0`.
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

- **Numbers** are plain decimal literals: digits with an optional fractional part (`42`, `3.14`, `.5`, `5.`). Scientific notation (`1e3`), thousands separators, and hex are not supported and are rejected as invalid input. A literal too large for `float64` is a `numeric_overflow` error; an extremely small literal below the subnormal range underflows to `0` following IEEE 754 rounding.
- **Whitespace** (spaces, tabs, newlines, and other Unicode whitespace) is ignored between tokens, including inside parentheses. The response echoes it unchanged.
- **Unary minus only.** Unary plus is not supported: `+5` and `2++3` are invalid; `2+-3` and `2--3` are valid because the `-` is unary. Chained unary minus is allowed (`--5` = `5`).
- **No implicit multiplication.** `2(3)` and `2sqrt(9)` are invalid; write `2 * (3)` and `2 * sqrt(9)`.
- **`%` is percentage, not modulo.** `5 % 2` is invalid. As a postfix operator it divides the operand by 100, so `5 + 50%` = `5.5`, not `5.5` via a special "percent of" rule. If you want a percentage of a value, multiply: `200 * 10%` = `20`.
- **`sqrt` is the only function** and is case-sensitive; it requires parentheses and takes a full expression. `sqrt 9`, `SQRT(9)`, and `sin(1)` are invalid.
- **Exponentiation edge cases:** `0 ^ 0` = `1`; `0` to a negative power is `division_by_zero`; negative bases require an integer-valued `float64` exponent (`(-2) ^ 3` = `-8`). A non-integer exponent on a negative base (`(-2) ^ 0.5`, `(-8) ^ (1 / 3)`) is a `domain_error`: odd roots of negative numbers are real, but they are intentionally not supported here (the engine follows `math.Pow`, which only accepts integer exponents for negative bases).
- **No `NaN` or infinity is ever returned.** Division by zero is `division_by_zero`; `sqrt` of a negative number and non-real powers are `domain_error`; overflow to `±Inf` (for example `10 ^ 309` or `10 ^ 308 * 10`) is `numeric_overflow`. Results are computed in `float64`, so ordinary binary floating-point rounding applies.
- **Not supported (by design):** other functions/constants, factorials, modulo, implicit multiplication, unary plus, scientific notation, and arbitrary-precision arithmetic.

### Authentication

The expected key is read at startup from the `CALCULATOR_API_KEY` environment variable. There is no default and no hardcoded key in the source; if the variable is missing or blank the server refuses to start. Every calculator endpoint — `GET /api/v1/ping` and `POST /api/v1/calculate` — requires the key; `GET /healthz` is public.

Send the shared key in the `X-API-Key` header:

```bash
curl -i http://localhost:8080/api/v1/ping \
  -H 'X-API-Key: dev-api-key-change-me'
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

The same rule applies to `POST /api/v1/calculate`: authentication runs in its own middleware before the body is parsed and before rate limiting, so an unauthenticated request returns `401` even if the JSON or expression is invalid and does not consume rate-limit quota. The comparison is constant-time (SHA-256 digests compared with `subtle.ConstantTimeCompare`), and key values are never logged (neither by the auth middleware nor by request logging).

### Rate limiting

In-memory token bucket **per client IP**:

- The client IP is the direct connection address (`RemoteAddr` host, port ignored; IPv4 and IPv6 are both supported). `X-Forwarded-For` is not trusted, so a reverse proxy in front of the API will make all clients share the proxy's IP unless you add edge/IP handling there.
- Bucket capacity: `RATE_LIMIT_REQUESTS` (default `60`); the bucket refills `RATE_LIMIT_REQUESTS` tokens per `RATE_LIMIT_INTERVAL` (default `1m`), i.e. **60 requests per minute** with one token per second at defaults. The bucket starts full, so a client may burst up to the configured limit immediately.
- Every rate-limited response includes `X-RateLimit-Limit` (the capacity, default `60`) and `X-RateLimit-Remaining` (whole tokens left after the request).
- When the bucket is empty the API returns `429 Too Many Requests` with a `Retry-After` header (integer seconds, minimum 1) and code `rate_limit_exceeded`.
- All calculator routes share the same bucket per client IP, so `GET /api/v1/ping` and `POST /api/v1/calculate` draw from one quota for that IP. Different client IPs have independent buckets.
- **Cleanup:** a bucket that has been idle for at least one full `RATE_LIMIT_INTERVAL` has refilled completely and is indistinguishable from a new client, so idle entries are removed. Sweeps run opportunistically inside `Allow` at most once per `min(interval, 1m)`, under the same mutex as token updates; memory stays bounded by recently active clients.
- State is in memory and per process: it resets when the server restarts and is not shared across instances (no Redis, by design). `/healthz` is exempt, as are CORS preflight requests from allowed origins (answered before auth and rate limiting).
- On `/api/v1/*`, authentication runs before rate limiting. Invalid or missing keys are rejected with `401`, carry no rate-limit headers, and do not consume bucket tokens. Rate limiting runs before request validation, so an exhausted bucket returns `429` even for a malformed calculation request with a valid key.

Exhausting the default bucket (60 requests/minute/ip):

```bash
for i in $(seq 1 65); do
  curl -s -o /dev/null -w '%{http_code}\n' http://localhost:8080/api/v1/ping \
    -H 'X-API-Key: dev-api-key-change-me'
done
# 200s while the initial 60-token burst lasts, then 429s; tokens refill at
# 60 per interval (1 per second by default), so waits of a second succeed.
```

For a quick manual test, lower the limit in `backend/.env` (for example `RATE_LIMIT_REQUESTS=3`, `RATE_LIMIT_INTERVAL=10s`) and restart the backend.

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
                 ├─ GET  /ping      ─────────────────► ping handler
                 └─ POST /calculate ─────────────────► JSON validation → expression engine
```

Layers are deliberately separate so each concern can be tested and replaced independently:

- **`internal/calculator`** — the pure expression engine. It imports only the Go standard library and knows nothing about HTTP, JSON envelopes, auth, or rate limiting.
  - `token.go` — tokenizer: runes → tokens (numbers, operators, parentheses, `%`, `sqrt` identifier), with 1-based rune positions and lexical errors (invalid character, malformed number, literal overflow).
  - `ast.go` — plain AST nodes: number, unary, binary, postfix percent, and `sqrt` function call.
  - `parser.go` — recursive-descent parser: tokens → AST, enforcing precedence, associativity, and syntax rules. It performs no arithmetic.
  - `eval.go` — AST evaluator: walks the tree with `float64`, checking division by zero, square-root domain, non-real powers, NaN, and overflow.
  - `errors.go` — typed `*calculator.Error` with a stable `Code`, a message, and an optional 1-based position.
  - `calculator.go` — `Evaluate(expression string) (float64, error)` orchestrates tokenize → parse → evaluate and normalizes negative zero.
- **`internal/httpapi`** — Chi router and middleware; handlers for health, ping, and calculate. `calculate.go` handles JSON decoding/validation, the 16 KiB body limit, content-type checks, and mapping `*calculator.Error` to `400` codes. It is the only place calculation results become HTTP responses.
- **`internal/auth`** — API-key middleware, separate from handlers and rate limiting. It compares SHA-256 digests of the configured `CALCULATOR_API_KEY` and the `X-API-Key` header in constant time, fails closed, and returns the shared `401` envelope. It never logs the key and stores no key material in the request context (no downstream consumer needs it).
- **`internal/ratelimit`** — generic per-key token-bucket limiter, HTTP middleware, and `ClientIP` extraction. It knows nothing about auth: the router supplies `ratelimit.ClientIP` as the key function. Buckets are concurrency-safe (`sync.Mutex`), refill lazily from capacity `RATE_LIMIT_REQUESTS` at `RATE_LIMIT_REQUESTS` per `RATE_LIMIT_INTERVAL`, report `X-RateLimit-*` headers, return `429` + `Retry-After` + the standard error envelope, and prune idle client entries once they have been idle for a full refill interval (at the next sweep, which runs during `Allow`).
- **`internal/httpjson`** — shared JSON response and error-envelope helpers used by handlers and middleware so error shapes stay consistent.
- **`internal/config`** — environment parsing/validation (`PORT`, `CALCULATOR_API_KEY`, `RATE_LIMIT_REQUESTS`, `RATE_LIMIT_INTERVAL`, `CORS_ALLOWED_ORIGINS`), testable without mutating process env.
- **`cmd/server`** — composition root and lifecycle: `main.go` loads config, registers OS signals and binds the listener (failing fast on config or port errors), then `server.go` (`newServer`, `serve`, `shutdownServer`) builds the router/limiter with production read/write/idle timeouts, serves until `SIGINT`/`SIGTERM`, drains in-flight requests within 10s, and forces close on timeout. The lifecycle seam is tested without real signals or fixed ports.

Panics are recovered and returned as the standard JSON `500` envelope; stack traces are logged server-side. Request logs are structured (`log/slog`) and include method, path, status, duration, and request ID. The API key is never logged, and expression bodies are not logged.

### Calculation pipeline

1. **Tokenize** — scan the expression as runes, skip whitespace, and emit tokens with positions. Malformed characters and numbers fail here with `invalid_expression` or `numeric_overflow`.
2. **Parse** — recursive descent builds an AST. Precedence climbs from `+`/`-` through `*`/`/` and unary minus to `^` (right-associative) and postfix `%`; `sqrt(...)` and parentheses recurse into the full expression grammar. Incomplete input, mismatched parentheses, and invalid operator sequences fail here with `invalid_expression`.
3. **Evaluate** — walk the AST with `float64`. Division by zero → `division_by_zero`; negative sqrt / non-real power → `domain_error`; `±Inf` → `numeric_overflow`; `NaN` is never returned. `0 ^ 0` is `1`; negative bases require integer exponents.
4. **Respond** — the handler echoes the original expression and returns `{"expression": ..., "result": ...}` as JSON, or maps a typed engine error to the standard error envelope with `400`. No HTTP or JSON types exist inside the engine.

In the backend evaluation path there is no use of `eval`, a third-party expression parser, or string-based arithmetic shortcuts. The frontend performs no expression evaluation either — it sends the expression string to the API and renders the returned number.

### Frontend structure

- **`src/services/calculatorApi.ts`** — the only network layer: `calculateExpression(expression, { signal })` posts `{"expression":"..."}` to `${VITE_API_BASE_URL}/api/v1/calculate` with `Content-Type: application/json`, `Accept: application/json`, and `X-API-Key: VITE_CALCULATOR_API_KEY`. It reads env lazily, trims the base URL (default `http://localhost:8080`), short-circuits with `missing_api_key` when the key is empty, parses `Retry-After` on 429, maps HTTP/network/payload failures to `ApiError { status, code, message, retryAfterSeconds? }`, and lets aborts (from `fetch` or a response-body read) propagate as `AbortError`. It performs no arithmetic and never puts the key into an error message.
- **`src/lib/errors.ts`** — maps `ApiError` (and the client-side empty-expression check) to display-ready `{ tone, title, message, hint?, code?, status?, inputInvalid }`: 400 engine codes keep the backend message/position with a friendly title and hint; 401 explains the env mismatch; 429 shows the retry delay; 500, 404/405, 413/415, invalid responses, network failures, and missing-key configuration get specific guidance. Constraint lookup is prototype-safe (a `Map`), and `inputInvalid` marks only expression-caused failures for `aria-invalid`.
- **`src/hooks/useCalculation.ts`** — idle → loading → success | error state machine. It aborts any in-flight request when a new submit/reset occurs or the component unmounts and ignores stale responses; empty/whitespace expressions are rejected client-side without a request.
- **`src/components/`** — reusable, typed components:
  - `Calculator` — expression state, caret-aware keypad insertion, selection-aware backspace, clear, and submit. The only string manipulation is slicing tokens; no math is evaluated.
  - `ExpressionInput` — auto-growing textarea; free typing (parentheses, operators, decimals, spaces); Enter and `=` submit instead of inserting a newline.
  - `Keypad` / `KeyButton` — digits `0–9`, `.`, `(`, `)`, `sqrt(`, `%`, `^`, `*`, `/`, `+`, `-`, backspace, Clear, and `=`. Pointer clicks keep focus/caret in the input; keyboard users can Tab to any key.
  - `ResultDisplay` — idle hint, loading spinner, prominent API result with the echoed expression, or a `role="alert"` error with title, backend message, hint, and HTTP/code chips; `aria-live="polite"` / `aria-busy`.
  - `ExampleExpressions` — the five required one-click demos; each fills the input and submits through the API.
  - `CalculatorHelp` — compact syntax guide and limitations; `Kbd` — key hints; `Icons` — inline SVG icons (including the product mark).
- **`src/App.tsx`** — responsive page shell: brand header, expression-focused hero, calculator workspace, examples/help rail, and a footer stating that `VITE_CALCULATOR_API_KEY` ships in the browser bundle and is not a secret.
- **`src/lib/examples.ts`** — the five example expressions as pure data; no results are stored or precomputed.

TypeScript is configured with `strict`, `noUncheckedIndexedAccess`, `noImplicitReturns`, and `exactOptionalPropertyTypes`; there are no `any` types or non-null assertions in `src/`, and the root element is checked before mounting.

**No client-side math.** There is no expression parser, `eval`, `new Function`, arithmetic evaluator, or precomputed result in the frontend. Every displayed result comes from the Go API; a UI test returns a deliberately different mocked value for `(5 + 3) * 2` to prove the screen renders the API response rather than computing locally.

The API key is bundled into the browser build by design for this demo; see [Security notes](#security-notes). React StrictMode double-invokes effects in development, but requests are driven by explicit submits (not mount effects), so no duplicate API calls occur.

## Testing

```bash
make test             # go test ./... + npm test

# Or individually
cd backend && go test ./...                      # all Go tests
cd backend && go test -race ./...                # race detector
cd backend && go test -shuffle=on ./...          # order-independent tests
cd backend && go test -cover ./...               # statement coverage per package
cd backend && go test ./internal/calculator/...  # engine only
cd frontend && npm test                          # vitest run (117 tests)
cd frontend && npm run typecheck                 # tsc -b
```

Current coverage: **98.1% of Go statements overall** — `auth`, `config`, `httpjson`, and `ratelimit` 100%; `calculator` 99.2%; `httpapi` 98.0%; `cmd/server` 84.6% (the composition root and lifecycle seam; real OS-signal wiring and `main` are covered by live smoke runs). The frontend has **117 tests** (App 46, API service 43, error mapping 28) and compiles under `strict`, `noUncheckedIndexedAccess`, `noImplicitReturns`, and `exactOptionalPropertyTypes`.

What is covered:

- **Backend — expression engine (Go stdlib `testing`, no external deps)**
  - Tokenizer: numbers and decimals, operators, parentheses, `%`, `sqrt`, whitespace, token positions; invalid characters/numbers, invalid UTF-8/NUL/non-ASCII digits, huge and 16,000-digit literals, and numeric-literal overflow.
  - Parser: AST shapes proving precedence and associativity (`1 + 2 * 3`, `2 ^ 3 ^ 2`, `-2 ^ 2`, `10 - 3 - 2`, `8 / 4 / 2`, `50%`, `sqrt(9)`); syntax errors, incomplete expressions, mismatched parentheses, and positions; no evaluation in parser tests.
  - Evaluator / `Evaluate`: all supported operations, nested parentheses, precedence, associativity, unary minus, decimals, whitespace, `sqrt`, percentages (including postfix chains and error propagation through `%`, e.g. `(1/0)%`), negative bases, combined expressions, and negative zero; error cases for division by zero, negative sqrt, non-real powers, `0 ^ -1`, huge literals, overflow, empty/incomplete/invalid input, and unsupported syntax; near-body-limit deep nesting (8,000 parentheses, 16,000 unary minuses, 1,000 nested `sqrt`, 8,000 terms, 400 `%`); defensive handling of foreign AST nodes/operators.
  - `FuzzEvaluate`: seed corpus runs under normal `go test`; arbitrary input must never panic, every error must be `*calculator.Error`, and every success must be finite. (Optional extended run: `go test -fuzz=FuzzEvaluate ./internal/calculator`.)
- **Backend — HTTP layer**
  - Config: defaults (`CALCULATOR_API_KEY` required, 60 requests / 1m, port 8080, CORS origins), custom values, invalid ports/rate requests/intervals, old env names ignored, CORS origin parsing.
  - Auth: missing/empty/wrong/prefix/suffix keys, wrong header-name casing, case-sensitive key values, and an empty configured key failing closed, on both `/api/v1/ping` and `/api/v1/calculate`; key never logged; unauthenticated requests consume no rate-limit quota; health is public.
  - Rate limiter: capacity/refill with an injected clock, per-client-IP isolation, same-IP-different-port sharing, IPv4/IPv6, idle-entry cleanup, concurrency safety including concurrent cleanup, `Retry-After` rounding and overflow-safe clamping for extreme intervals, middleware headers, `429` + `Retry-After`, and the 60-requests-per-minute default. HTTP-level concurrency tests mix ping/calculate across clients and assert exactly `limit` successes per IP.
  - Router/handlers: health, ping, `401`, `429`, CORS preflight/allowed/disallowed origins, `404`, `405` with `Allow`, protected-method handling (HEAD/OPTIONS/PUT/DELETE), and `Access-Control-Expose-Headers` on allowed responses (including `401`); per-IP quota shared across ping/calculate; `/healthz` and allowed-origin preflight exempt; exhausted valid-key clients get `429` before routing 404/405; a shared error-envelope matrix across `400/401/404/405/413/415/429/500` (status, content type, `nosniff`, CORS, no internal leaks).
  - Calculate endpoint: example response and echo (including decoded JSON escapes), expression table (nested/precedence/associativity/sqrt/percent/decimals/whitespace), auth, shared per-IP quota, CORS on success and error responses (including `400`, `413`, and `415`), malformed/missing/null/empty/wrong-type requests, unknown fields, trailing data, JSON field matching (case-insensitive/repeated keys), content-type variants, 16 KiB body limit (`413`) including malformed oversized and unknown-length bodies plus the exact 16,384-byte boundary, body-read failures (`400`), invalid UTF-8/lone-surrogate bodies, deep nesting near the body limit, expression error mapping (syntax/domain/div-zero/overflow, including through postfix `%`), `405` with `Allow: POST`, extension-method (`BREW`) behavior, and no negative-zero output.
  - Middleware: panic recovery as JSON `500` (including CORS headers and request ID when the origin is allowed, and partial-write behavior), request IDs, implicit-`200` logging, duplicate `WriteHeader` handling, `http.ResponseController` flushing through wrappers, configurable CORS list parsing, and structured logging that never records API keys, headers, query strings, or request bodies.
  - Server lifecycle (`cmd/server`): config-error paths (missing key, invalid port/rate values, legacy env ignored, no secret leaks), port-conflict failure, signal-driven graceful shutdown, draining an in-flight request, forced shutdown after the timeout, and serve-error propagation via an injected listener/signal seam.
- **Frontend (Vitest + React Testing Library; 117 tests, mocked `fetch`)**
  - API service (43 tests): POST URL/method/headers (`X-API-Key`, JSON content type/Accept), lazy env reads and trimming (including a slashes-only fallback), missing-key short-circuit (no request), 200 echo/result validation (empty/malformed/non-finite payloads rejected), 400 engine errors, 401/413/415/429/500 envelopes, `Retry-After` seconds/HTTP-date/invalid/past values and non-429 handling, non-JSON/invalid-envelope fallbacks, network failures, abort propagation from both `fetch` and response-body reads, and no key leakage in errors.
  - Error mapping (28 tests): prototype-safe constraint lookup (`constructor`/`__proto__` etc.), `inputInvalid` semantics (only expression-caused failures mark the field invalid), all 400 codes and 413/415, 401/429/500/404/405 fallbacks, generic HTTP and transport fallbacks, retry hints, and the client-side empty-expression nudge.
  - Calculator UI (46 tests): landmarks/labels, all 23 keypad keys and 5 examples, free typing with parentheses/decimals/whitespace, Enter and `=` submission (default-prevented; IME composition and Ctrl/Meta/Alt+`=` ignored), API result vs. local-math proof and result edge values, loading state and disabled duplicate submit, every keypad token, caret insertion, selection-aware backspace, Clear, editing resets stale result/error, example clicks, 400/401/413/415/429/500/network/missing-key/malformed-payload states, 429 retry recovery, no API call on empty submit, abort/stale-response handling (unmount, superseded request, edit-during-flight), coarse-pointer/touch behavior and the pointerdown focus-retention contract, and `aria-invalid`/`aria-describedby`/live-region semantics.
  - Tests mock `fetch`; no real network or backend is required.

## Scope and next steps

Implemented:

- Foundation: repository tooling, layered Go API (API-key auth via `CALCULATOR_API_KEY`, per-client-IP token-bucket rate limiting with idle cleanup, CORS, logging, recovery, graceful shutdown), and test setup for both apps.
- Backend expression engine: hand-written tokenizer, recursive-descent parser, AST evaluator, and typed errors with `float64` semantics.
- `POST /api/v1/calculate` with JSON validation, body limit, content-type handling, consistent error envelopes/status codes, and comprehensive handler test coverage (including malformed/oversized bodies, extension methods, deep nesting, and CORS on errors).
- **Frontend calculator:** responsive React + TypeScript + Vite + Tailwind expression calculator with free-typing input, a full keypad (including parentheses, `sqrt(`, `%`, `^`), five one-click examples, API-only results with echoed expression, loading state, and meaningful 400/401/429/500/network/missing-key errors. A dedicated `services/calculatorApi.ts` layer reads `VITE_CALCULATOR_API_KEY` and `VITE_API_BASE_URL`; the keys are treated as a browser-visible demo credential in the UI and docs.
- Reliability hardening from the test/reliability review: server lifecycle seam + tests, race/shuffle/fuzz-verified limiter and handlers, prototype-safe frontend error mapping, abort and body-read handling, touch/keyboard focus fixes, `aria-invalid` semantics, stricter TypeScript flags, and 18 Go test files / 117 frontend tests.
- README, Makefile, env examples, and API documentation.

**Not implemented yet (intentionally):**

- Calculation history (persisted or session list), shareable expression links, result precision/rounding controls, additional functions/constants, and offline mode. Every displayed result comes from the Go API.
- Other functions/constants, factorials, modulo, implicit multiplication, unary plus, scientific notation, and arbitrary-precision arithmetic (see [Expression language](#expression-language)).
- Persistence, user accounts, and multi-instance rate-limit storage (explicitly out of scope: no database, no external auth, no Redis).

Suggested next steps: add optional calculation history and richer error-position highlighting in the input, extend the expression language (e.g., more functions) with matching backend tests, or harden deployment (backend-for-frontend for the key, TLS, edge rate limiting).

## Security notes

- **API key handling.** The expected key is read at startup from `CALCULATOR_API_KEY` only; it has no default and is never hardcoded in the source. The server refuses to start if it is missing or blank. Clients send it in `X-API-Key`; comparison is constant-time over SHA-256 digests, missing and invalid keys return the same `401`, and key values are never written to logs (request logs record only method, path, status, timing, request ID, and remote address). Keep `backend/.env` out of version control and use a long random key anywhere the server is reachable by others.
- **The frontend API key is visible to anyone using the browser.** `VITE_CALCULATOR_API_KEY` (which must match `CALCULATOR_API_KEY`) is compiled into the browser bundle and can also be read from the browser's developer tools/network requests. Treat it as a **demonstration credential for this assignment, not a production secret**: Vite environment variables do not protect client-side values, and nothing in the frontend can hide the key. This is acceptable for a local technical assignment/demo; a real deployment would keep the shared key server-side behind a backend-for-frontend or reverse proxy, or use per-user sessions instead of shipping a key to the browser.
- **Expression evaluation is not code execution.** Expressions are parsed by a small recursive-descent parser and evaluated over a float64 AST; there is no `eval`, shell, template expansion, or reflection. Request bodies for `/api/v1/calculate` are capped at 16 KiB and must be a single JSON object with a string `expression`; unknown fields and trailing data are rejected (field-name matching follows Go's `encoding/json`, as noted in the API reference).
- **Resource bounds:** the body limit bounds expression size; there is no separate token/AST size limit, and recursion depth follows expression nesting within that byte cap. Rate limiting bounds authenticated request volume per client IP. If the API is exposed to untrusted clients, add an edge limit as well.
- **Rate-limit scope and memory.** Rate limiting is per client IP in process memory (direct `RemoteAddr`, `X-Forwarded-For` is not trusted). It does not persist across restarts or coordinate across instances. Idle client entries are pruned once they have been idle for a full refill interval, but cleanup is opportunistic (it runs on request activity, at most once per minute), so a burst of many distinct source addresses — for example IPv6 rotation — can grow the map within a sweep window; use an edge limiter or hard cap in front if that matters. Because authentication runs before rate limiting, invalid-key attempts return `401` without consuming quota; an internet-facing deployment should add edge/gateway rate limiting to slow credential guessing. Clients behind the same NAT share an IP and therefore a quota; behind a reverse proxy all requests appear to come from the proxy's IP, so apply per-client limiting at the proxy/edge or adjust deployment topology. The server speaks plain HTTP locally; terminate TLS at a reverse proxy on untrusted networks.
- Error responses include only stable codes, user-facing messages, and character positions for expression errors; internal details and stack traces are logged, never returned.
- CORS is an explicit allowlist of exact origins; avoid `*` outside local experimentation.
- The API binds all interfaces on `PORT`; there is no separate bind-host setting yet. On an untrusted network, firewall the port or front the API with a reverse proxy, and terminate TLS there — the server itself speaks plain HTTP (appropriate for local development).

## Troubleshooting

| Symptom | Fix |
| --- | --- |
| `go: command not found` | Install Go 1.24+ (`brew install go` on macOS) and reopen your terminal. |
| Vite fails with an unsupported Node version | `nvm use` (uses `.nvmrc` → Node 24) or install Node 24.15+ / Node 22.22.2+. |
| Vite exits because port 5173 is in use | Stop the process using it (`lsof -i :5173`) or run `cd frontend && npm run dev -- --port 5174`; then add that origin to `CORS_ALLOWED_ORIGINS` and restart the backend. |
| Backend exits with a missing `CALCULATOR_API_KEY` error | Copy `backend/.env.example` to `backend/.env` (the example includes a dev key), then run `make dev-backend` (or source `backend/.env` before `go run`, since the binary does not load `.env` itself). Old `API_KEY` variables are ignored. |
| API key rejected in the UI | Make `frontend/.env`'s `VITE_CALCULATOR_API_KEY` match `backend/.env`'s `CALCULATOR_API_KEY`, then restart Vite (Vite reads env at startup) and the backend. |
| UI says the API key is not configured | Copy `frontend/.env.example` to `frontend/.env`, set `VITE_CALCULATOR_API_KEY` to the backend's `CALCULATOR_API_KEY`, and restart the Vite dev server. |
| UI says it cannot reach the API | Start the backend, confirm `VITE_API_BASE_URL` in `frontend/.env` matches its `PORT`, and make sure the page origin is listed in `CORS_ALLOWED_ORIGINS`; restart Vite after env changes. |
| Browser reports a CORS error | The page origin (`http://localhost:5173`) must be listed in `CORS_ALLOWED_ORIGINS`; restart the backend after changing it. |
| Port 8080 is in use | Set `PORT` in `backend/.env` and `VITE_API_BASE_URL` in `frontend/.env` to the new port, then restart both. |
| Rate limit hit while testing | Wait for the current client IP's bucket to refill (`RATE_LIMIT_REQUESTS` per `RATE_LIMIT_INTERVAL`, default 60 per minute) or raise those values and restart the backend. Behind a shared IP/proxy, other clients may be consuming the same bucket; see [Rate limiting](#rate-limiting). |
| `POST /api/v1/calculate` returns `400` | Read `error.code` and `error.message`: `invalid_expression` is syntax, `division_by_zero` / `domain_error` / `numeric_overflow` are evaluation limits, `invalid_request` is JSON/field shape. See [Error format](#error-format). |
| `POST /api/v1/calculate` returns `415` or `413` | Send `Content-Type: application/json` (or omit it) and keep the JSON body under 16 KiB. |

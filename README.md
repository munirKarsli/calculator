# Calculator

A full-stack expression calculator built as a technical assignment: a React + TypeScript + Vite + Tailwind CSS frontend and a Go + Chi REST API with API-key authentication and request rate limiting.

> **Milestone 1 — Foundation.** This repository currently contains the working foundation: project tooling, a layered Go API with authentication and rate limiting, a typed frontend API client, a connectivity status page, and test setup for both applications. The expression calculator itself — parser, operator precedence, parentheses, `/api/v1/calculate`, and the keypad UI — is intentionally **not implemented yet**. See [Scope and next steps](#scope-and-next-steps).

## Stack

| Layer | Technology |
| --- | --- |
| Frontend | React 19, TypeScript 7, Vite 8 |
| Styling | Tailwind CSS 4 (`@tailwindcss/vite`) |
| Backend | Go 1.24+ (verified with Go 1.27.5) |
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
│   │   ├── ratelimit/        # in-memory token bucket + HTTP middleware
│   │   ├── httpapi/          # Chi router, handlers, CORS, logging, recovery
│   │   ├── httpjson/         # shared JSON / error-envelope helpers
│   │   ├── config/           # environment configuration and validation
│   │   └── calculator/       # placeholder for the expression engine (not implemented)
│   ├── .env.example
│   ├── go.mod
│   └── go.sum
├── frontend/
│   ├── src/
│   │   ├── components/       # presentational UI
│   │   ├── hooks/            # useBackendStatus connectivity checks
│   │   ├── lib/              # typed REST API client
│   │   ├── test/             # Vitest setup
│   │   ├── App.tsx           # foundation status page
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
- **Node.js 24.15 or newer** (recommended; verified with Node 24.22.3) or **Node.js 22.22.2+**. The repo includes `.nvmrc` (`nvm use` selects the latest installed Node 24). The frontend's `engines` field mirrors this range because Vite, Vitest, and jsdom require it.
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

Open <http://localhost:5173>. The page runs two live checks against the API: public health (`GET /healthz`) and an authenticated ping (`GET /api/v1/ping` via `X-API-Key`). Both should turn green.

### Without make

```bash
# Backend
cd backend
cp .env.example .env          # only if backend/.env does not exist yet
go mod download
set -a && . ./.env && set +a  # load PORT, API_KEY, rate-limit and CORS settings
go run ./cmd/server

# Frontend (second terminal)
cd frontend
cp .env.example .env          # only if frontend/.env does not exist yet
npm install
npm run dev
```

For the backend you can also export the variables manually (for example `API_KEY=dev-api-key-change-me go run ./cmd/server`) — `API_KEY` is required and the server exits with a clear error if it is missing. The Go binary reads environment variables only; it does not load `.env` by itself (`make dev-backend` sources it for you).

Both `.env` files are git-ignored; only `.env.example` files are committed. The example API key is for local development only — change it if you expose the server beyond your machine.

## Build

```bash
make build             # backend binary + frontend production bundle

# Or individually
cd backend && go build -o bin/server ./cmd/server
cd frontend && npm run build
```

- **Backend binary:** `backend/bin/server` (git-ignored). Export the values from `backend/.env` before running it, or use `make dev-backend` for local development.
- **Frontend bundle:** `frontend/dist` (git-ignored). Vite inlines `VITE_*` values at build time, so set `VITE_API_BASE_URL` and `VITE_API_KEY` before `npm run build` when targeting a different API origin. Serve the bundle from any static host and add that host's origin to `CORS_ALLOWED_ORIGINS`.
- To preview the built bundle locally, run `cd frontend && npm run preview` (serves at `http://localhost:4173`) and add `http://localhost:4173` to `CORS_ALLOWED_ORIGINS` first.

## Configuration

### Backend (`backend/.env`)

| Variable | Default | Description |
| --- | --- | --- |
| `PORT` | `8080` | Port the API listens on (integer, 1–65535). |
| `API_KEY` | **required** | Shared secret checked against the `X-API-Key` request header. No default; the server refuses to start without it. |
| `RATE_LIMIT_RPS` | `5` | Token-bucket refill rate in requests per second (positive number; decimals allowed). |
| `RATE_LIMIT_BURST` | `10` | Token-bucket capacity — maximum burst of requests allowed at once (integer ≥ 1). |
| `CORS_ALLOWED_ORIGINS` | `http://localhost:5173,http://127.0.0.1:5173` | Comma-separated exact browser origins allowed to call the API. `*` allows any origin (local experimentation only). |

### Frontend (`frontend/.env`)

| Variable | Default | Description |
| --- | --- | --- |
| `VITE_API_BASE_URL` | `http://localhost:8080` | Base URL of the Go API. Trailing slashes are trimmed. |
| `VITE_API_KEY` | empty | Sent as `X-API-Key` on protected requests (`/api/v1/ping`). Must match the backend's `API_KEY` for the authenticated check to pass. |

Vite only exposes variables prefixed with `VITE_` to the browser. **A `VITE_` API key is embedded in the client bundle and is not a secret** — see [Security notes](#security-notes).

## API reference

Base URL: `http://localhost:8080`. All responses that carry a body are JSON; CORS preflight responses are `204` with an empty body.

| Method | Path | Auth | Rate limited | Success response |
| --- | --- | --- | --- | --- |
| `GET` | `/healthz` | Public | No | `200 {"status":"ok"}` |
| `GET` | `/api/v1/ping` | `X-API-Key` | Yes | `200 {"message":"pong"}` |

`GET /api/v1/ping` is a foundation connectivity probe used to verify the middleware chain end to end. The calculator endpoint (`/api/v1/calculate`) does not exist yet. Every future `/api/v1/*` route is added inside the same protected, rate-limited group.

### Authentication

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

The comparison is constant-time (SHA-256 digests compared with `subtle.ConstantTimeCompare`).

### Rate limiting

Token bucket per authenticated API key:

- Bucket capacity: `RATE_LIMIT_BURST` (default `10`); refill rate: `RATE_LIMIT_RPS` (default `5` per second); starts full.
- Every allowed response includes `X-RateLimit-Limit` and `X-RateLimit-Remaining`.
- When the bucket is empty the API returns `429 Too Many Requests` with a `Retry-After` header (integer seconds, minimum 1) and code `rate_limit_exceeded`.
- State is in memory: it resets when the server restarts and is per process (no Redis, by design). `/healthz` is exempt, as are CORS preflight requests (answered before auth and rate limiting).
- On `/api/v1/*`, authentication runs before rate limiting. Invalid or missing keys are rejected with `401` and do not consume bucket tokens.

Exhausting the bucket:

```bash
for i in $(seq 1 12); do
  curl -s -o /dev/null -w '%{http_code}\n' http://localhost:8080/api/v1/ping \
    -H 'X-API-Key: dev-api-key-change-me'
done
# 200s while the initial burst lasts, then 429s once it is spent
```

### Error format

Every error uses one envelope:

```json
{
  "error": {
    "code": "unauthorized",
    "message": "Missing or invalid API key"
  }
}
```

| Status | `error.code` | Meaning |
| --- | --- | --- |
| `401` | `unauthorized` | Missing or invalid `X-API-Key`. |
| `404` | `not_found` | No route matches the path. |
| `405` | `method_not_allowed` | Path exists, method does not. The response carries an `Allow` header listing supported methods (currently `GET`). |
| `429` | `rate_limit_exceeded` | Token bucket is empty; see `Retry-After`. |
| `500` | `internal_error` | Unexpected server error; details are logged, never returned. |

On `/api/v1/*`, authentication and rate limiting are attached to the route group and run before route resolution: an unknown path or method without a valid key returns `401`, and a request with a valid key can return `429` ahead of `404`/`405` when the bucket is empty.

### CORS

The API allows browser requests from origins listed in `CORS_ALLOWED_ORIGINS` (exact match; `*` wildcard supported). Preflight requests (`OPTIONS` with an allowed origin and `Access-Control-Request-Method`) are answered before auth and rate limiting and return `204` with:

- `Access-Control-Allow-Origin`: the request origin
- `Access-Control-Allow-Methods`: `GET, POST, OPTIONS`
- `Access-Control-Allow-Headers`: `Content-Type, X-API-Key`
- `Access-Control-Max-Age`: `600`
- `Vary: Origin`

Allowed actual responses (including error responses such as `401` and `429`) also carry `Access-Control-Allow-Origin`, `Vary: Origin`, and:

- `Access-Control-Expose-Headers`: `Retry-After, X-RateLimit-Limit, X-RateLimit-Remaining, X-Request-Id`

Exposing those headers is what lets the browser-side API client read `Retry-After` on a `429` and show a precise retry hint. Disallowed origins receive no CORS headers.

## Architecture

### Backend request flow

```text
Chi router
  └─ global middleware: RequestID → request logging → CORS → panic recovery
       ├─ GET /healthz ──────────────────────────────► health handler
       └─ /api/v1 group
            └─ API-key auth → token-bucket rate limit → handler (ping)
```

Layers are deliberately separate so each concern can be tested and replaced independently:

- **`internal/calculator`** — reserved for pure expression parsing/evaluation (parentheses, precedence). Contains only a package doc placeholder today; it imports nothing from HTTP or auth.
- **`internal/httpapi`** — Chi router, HTTP handlers, request logging, panic recovery, CORS, 404/405 JSON handling.
- **`internal/auth`** — API-key middleware; validates `X-API-Key` and stores the authenticated key in the request context.
- **`internal/ratelimit`** — generic token-bucket limiter + middleware. It knows nothing about auth: the router supplies a key function that reads the authenticated key from context.
- **`internal/httpjson`** — shared JSON response and error-envelope helpers used by handlers and middleware so error shapes stay consistent.
- **`internal/config`** — environment parsing/validation, testable without mutating process env.
- **`cmd/server`** — composition root only: loads config, builds dependencies, starts the HTTP server with timeouts, and shuts down gracefully on `SIGINT`/`SIGTERM`.

Panics are recovered and returned as the standard JSON `500` envelope; stack traces are logged server-side. Request logs are structured (`log/slog`) and include method, path, status, duration, and request ID. The API key is never logged.

### Frontend structure

- **`src/lib/api.ts`** — typed REST client (`getHealth`, `getPing`), `ApiError` with status/code/message, and safe handling of non-JSON/network/missing-key failures. The health check sends no API key; ping sends `X-API-Key`.
- **`src/hooks/useBackendStatus.ts`** — runs both connectivity checks on mount, exposes checking/ok/error states with friendly messages (401, 429, unreachable, missing key), and a `refresh()` for the Recheck button. Stale responses after unmount or a newer check are ignored.
- **`src/components/`** — presentational pieces for the foundation page.
- **`src/App.tsx`** — the status landing page. This is a foundation view, not the calculator UI.

React StrictMode intentionally double-invokes mount effects in development, so the browser may issue two pairs of connectivity checks on first load (the first pair is aborted by the hook). Production builds issue one pair.

When the calculator is added, the natural next steps are a pure `calculator` package with table-driven Go tests, a `POST /api/v1/calculate` handler registered in the existing protected group, and a calculator form consuming it through `src/lib/api.ts`.

## Testing

```bash
make test             # go test ./... + npm test

# Or individually
cd backend && go test ./...          # add -race to check concurrency
cd frontend && npm test              # vitest run
cd frontend && npm run typecheck     # tsc -b
```

What is covered:

- **Backend (Go stdlib `testing` + `httptest`)**
  - Config: defaults, required API key, invalid ports/rate limits, CORS origin parsing.
  - Auth: missing/wrong/valid keys and context propagation.
  - Rate limiter: burst, refill with an injected clock, per-key isolation, concurrency safety, middleware headers, `429` + `Retry-After`.
  - Router integration: health, ping, `401`, `429`, CORS preflight/allowed/disallowed origins, `404`, `405` with `Allow`, and `Access-Control-Expose-Headers` on allowed responses.
  - Middleware: panic recovery as JSON `500` (including CORS headers when the origin is allowed), request IDs, and structured request logging that never records API keys.
- **Frontend (Vitest + React Testing Library)**
  - API client: URLs, `X-API-Key` only on protected calls, error-envelope mapping, non-JSON/network/missing-key handling.
  - Status page: successful health + auth checks, rejected key, rate limiting, network errors, missing key guidance, and Recheck refetching.
  - Tests mock `fetch`; no real network or backend is required.

## Scope and next steps

Implemented in this milestone:

- Repository structure, tooling, and documentation.
- Go + Chi API foundation with layered auth, rate limiting, CORS, logging, recovery, graceful shutdown, and health/ping endpoints.
- React + TypeScript + Vite + Tailwind foundation with a typed API client, live connectivity checks, and a responsive status page.
- Automated tests and build pipelines for both applications.

**Not implemented yet (intentionally):**

- Expression parsing and evaluation — operator precedence, parentheses, unary operators, decimals, validation errors.
- `POST /api/v1/calculate` (or any calculation endpoint) and calculation request/response schemas.
- Calculator UI, input handling, history, keyboard support.
- Persistence, user accounts, and multi-instance rate-limit storage (explicitly out of scope: no database, no external auth, no Redis).

Suggested next milestone: build the pure expression engine in `internal/calculator` with thorough table-driven tests first, then expose it through a thin handler in the existing protected API group, then wire the UI to it.

## Security notes

- **The frontend API key is not secret.** `VITE_API_KEY` is compiled into the browser bundle, so anyone can read it. This is acceptable for a local technical assignment/demo but not for production; a real deployment would keep the key server-side behind a backend-for-frontend or reverse proxy, or use per-user sessions instead of a shared key.
- The example key in `.env.example` (`dev-api-key-change-me`) is a local development placeholder. Use a long random value anywhere the server is reachable by others, and never commit `.env` files.
- Rate limiting is per API key and in process memory. It protects the API from overuse by authenticated clients but does not persist across restarts or coordinate across instances. Because authentication runs before rate limiting, invalid-key attempts return `401` without consuming quota; an internet-facing deployment should add IP-based edge rate limiting or a gateway in front to slow credential guessing.
- Request bodies are not accepted yet, so no request-size limits are configured; add a body limit when the calculate endpoint starts accepting JSON.
- CORS is an explicit allowlist of exact origins; avoid `*` outside local experimentation.
- The API binds all interfaces on `PORT`; there is no separate bind-host setting yet. On an untrusted network, firewall the port or front the API with a reverse proxy, and terminate TLS there — the server itself speaks plain HTTP (appropriate for local development).

## Troubleshooting

| Symptom | Fix |
| --- | --- |
| `go: command not found` | Install Go 1.24+ (`brew install go` on macOS) and reopen your terminal. |
| Vite fails with an unsupported Node version | `nvm use` (uses `.nvmrc` → Node 24) or install Node 24.15+ / Node 22.22.2+. |
| Vite exits because port 5173 is in use | Stop the process using it (`lsof -i :5173`) or run `cd frontend && npm run dev -- --port 5174`; then add that origin to `CORS_ALLOWED_ORIGINS` and restart the backend. |
| Backend exits with a missing `API_KEY` error | Copy `backend/.env.example` to `backend/.env`, then run `make dev-backend` (or source `backend/.env` before `go run`, since the binary does not load `.env` itself). |
| API key rejected in the UI | Make `frontend/.env`'s `VITE_API_KEY` match `backend/.env`'s `API_KEY`, then restart Vite (Vite reads env at startup) and the backend. |
| Browser reports a CORS error | The page origin (`http://localhost:5173`) must be listed in `CORS_ALLOWED_ORIGINS`; restart the backend after changing it. |
| Port 8080 is in use | Set `PORT` in `backend/.env` and `VITE_API_BASE_URL` in `frontend/.env` to the new port, then restart both. |
| Rate limit hit while testing | Wait for the bucket to refill (`RATE_LIMIT_RPS`) or raise `RATE_LIMIT_RPS`/`RATE_LIMIT_BURST` and restart the backend. |

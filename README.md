# Calculator

A full-stack expression calculator: a calculator-only React frontend and a Go API that owns all evaluation. Type whole expressions such as `(5 + 3) * 2`, `sqrt(25) + 5`, or `2 ^ 3 + 10`; the browser checks syntax while you type, and the Go engine validates, evaluates, caches, and returns the result.

> **Live:** [Frontend](https://calculator-frontend-175230600837.europe-west1.run.app) · [Backend API](https://calculator-backend-175230600837.europe-west1.run.app) (health: [`/health`](https://calculator-backend-175230600837.europe-west1.run.app/health))
>
> **Detailed documentation:** [DETAILED_README.md](DETAILED_README.md) — architecture, API reference, authentication and security, environment variables, deployment records, full test/coverage notes, design decisions, limitations, and troubleshooting.

## Summary

- **Expression engine (Go, standard library only).** Hand-written tokenizer, recursive-descent parser, AST evaluator, and typed errors. Supports nested parentheses, `+ - * / ^ %`, unary minus, decimals, postfix percent, and `sqrt`. Exact integers below `1e21` are preserved; non-representable integer results/literals return `inexact_result` instead of a silently rounded value (for example `9007199254740992 + 1`). Other non-integer results are normalized to 15 significant digits with a defined tolerance contract.
- **API (Go + Chi).** `POST /api/v1/calculate` evaluates expressions; `GET /api/v1/ping` verifies the API key; `GET /health` is the public liveness probe. `/api/v1/*` requires `X-API-Key`, is rate limited per client IP (60 requests/minute by default), and successful results are cached in memory for 5 minutes.
- **Frontend (React 19, TypeScript, Vite, Tailwind CSS 4).** One calculator panel following [`frontend/design.md`](frontend/design.md): self-hosted Inter, light/dark themes with distinct canvases (`#9BE7A4` / `#14321E`), responsive tiers (304px phones, 344px tablets/short laptops, 400px desktops), 4-column circular keypad, auto-scaling result display, and an accessible API-key dialog. Local syntax validation is silent: invalid or empty input only disables `=`, with no warning box or error text. Backend/calculation errors still show inline annotations.
- **API key and sessions.** The app verifies the key via `/api/v1/ping` before storing it in `sessionStorage`; the key is never in the bundle or `localStorage`. Theme preference (`calculator.theme`) is the only localStorage value. The update dialog can be cancelled without changing the stored key; initial setup is non-dismissible.
- **Delivery.** Both services run on Google Cloud Run (`europe-west1`); Docker Compose and multi-stage Dockerfiles reproduce the stack locally. Tests: **209 Go test functions + 2 fuzz targets**, **525 frontend tests**. Coverage: **98.6%** backend statements, **96.61%** frontend statements / **91.40%** branches / **100%** functions / **97.22%** lines. Reports are in [`docs/coverage/`](docs/coverage/README.md); screenshots are in [`docs/screenshots/`](docs/screenshots/).

## How to run

### Prerequisites

| Requirement | Notes |
| --- | --- |
| **Go** | 1.24 or newer |
| **Node.js** | 22.22.2+ or 24.15+ (verified on 24.22.3); npm comes with it |
| **OpenSSL** | Optional; used to generate a local API key (`openssl rand -hex 24`) |
| **make** | Optional convenience wrapper; plain commands are in the detailed docs |
| **Docker + Compose v2** | Optional; needed only for the Docker workflow |

### Local development (recommended)

```bash
# 1. Install backend/frontend dependencies and create local .env files
make install

# 2. Generate an API key and put it in backend/.env as CALCULATOR_API_KEY
openssl rand -hex 24
# edit backend/.env -> CALCULATOR_API_KEY=<generated value>

# 3. Run the backend (sources backend/.env; default http://localhost:8080)
make dev-backend

# 4. In another terminal, run the frontend (default http://localhost:5173)
make dev-frontend
```

Open <http://localhost:5173>, enter the same key in the API-key dialog, and calculate. The backend is at <http://localhost:8080>; `GET /health` should return `{"status":"ok"}`.

- `make install` copies `backend/.env.example` → `backend/.env` and `frontend/.env.example` → `frontend/.env` if missing, then installs dependencies. `.env` files are git-ignored.
- `backend/.env` holds `CALCULATOR_API_KEY` (required; the server refuses to start without it). `frontend/.env` only needs `VITE_API_BASE_URL` (default `http://localhost:8080`); the key is never a frontend env var.
- If ports 8080/5173 are busy, change `PORT`, `CORS_ALLOWED_ORIGINS`, and `VITE_API_BASE_URL` together. See [Required environment variables](DETAILED_README.md#8-required-environment-variables) in the detailed README.

### Docker Compose

```bash
# From the repository root
cp .env.example .env
openssl rand -hex 24
# edit .env -> CALCULATOR_API_KEY=<generated value>

docker compose up --build
```

Open <http://localhost:3000> and enter the key. The API is at <http://localhost:8080> (`/health`). Stop with `docker compose down`. Root `.env` also configures published ports, `VITE_API_BASE_URL`, CORS origins, and rate limits; see [Run with Docker Compose](DETAILED_README.md#run-with-docker-compose).

### Tests and build

```bash
make test               # Go tests + Vitest + frontend typecheck
make coverage           # regenerate HTML/text coverage reports under docs/coverage/
make build              # backend binary (backend/bin/server) + frontend bundle (frontend/dist)
```

Individual targets: `make test-backend`, `make test-frontend`, `make test-backend-race`, `make test-backend-shuffle`, `make typecheck`, `make build-backend`, `make build-frontend`. Full lists and the verification record are in [How to run backend and frontend tests](DETAILED_README.md#13-how-to-run-backend-and-frontend-tests).

### Live Cloud Run deployment

The deployed frontend is <https://calculator-frontend-175230600837.europe-west1.run.app>; the API is <https://calculator-backend-175230600837.europe-west1.run.app>. Open the frontend and enter the deployed API key when prompted. That key is kept in Secret Manager (`calculator-api-key`) for project `blissful-epoch-495813-j7`, not in this repository. To redeploy or inspect the services, see [Deployed on Google Cloud Run](DETAILED_README.md#deployed-on-google-cloud-run) and [How this deployment was built](DETAILED_README.md#how-this-deployment-was-built).

> **Key handling:** the key is a shared demo credential entered in the browser and kept in `sessionStorage`; anyone with access to the browser/devtools can read it. Never commit `.env` files or real keys. For production use, put the credential behind a server-side proxy/BFF instead of shipping it to the browser; see [Security notes](DETAILED_README.md#security-notes).

## Documentation

- [DETAILED_README.md](DETAILED_README.md) — full project documentation and verification records.
- [PROMPTS.md](PROMPTS.md) — chronological export of the 30 prompts entered for this project.
- [frontend/design.md](frontend/design.md) — the flat-tactile design system applied to the calculator.
- [docs/coverage/README.md](docs/coverage/README.md) — coverage summary, scope, and report links.
- [docs/screenshots/](docs/screenshots/) — live screenshots at 1440/768/390/320 in light and dark, dialogs, error, and silent-invalid states.

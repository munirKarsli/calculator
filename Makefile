SHELL := /bin/sh
.DEFAULT_GOAL := help

.PHONY: help install dev-backend dev-frontend test test-backend test-backend-race test-backend-shuffle test-frontend coverage coverage-backend coverage-frontend typecheck build build-backend build-frontend

help: ## Show available commands
	@printf 'Calculator workspace commands:\n\n'
	@printf '  make install               Install backend and frontend dependencies, create local .env files if missing\n'
	@printf '  make dev-backend           Run the Go API (default http://localhost:8080; PORT comes from backend/.env)\n'
	@printf '  make dev-frontend          Run the Vite dev server (default http://localhost:5173, strict port)\n'
	@printf '  make test                  Run backend and frontend test suites\n'
	@printf '  make test-backend          Run Go tests\n'
	@printf '  make test-backend-race     Run Go tests with the race detector\n'
	@printf '  make test-backend-shuffle  Run Go tests in randomized order\n'
	@printf '  make test-frontend         Run Vitest tests\n'
	@printf '  make coverage              Generate backend and frontend coverage reports under docs/coverage/\n'
	@printf '  make coverage-backend      Generate Go coverage report under docs/coverage/backend/\n'
	@printf '  make coverage-frontend     Generate Vitest coverage report under docs/coverage/frontend/\n'
	@printf '  make typecheck             Type-check the frontend with tsc -b\n'
	@printf '  make build                 Build the backend binary and the frontend bundle\n'
	@printf '  make build-backend         Build backend/bin/server\n'
	@printf '  make build-frontend        Build the frontend production bundle\n'

install: ## Install dependencies and create local env files
	@[ -f backend/.env ] || cp backend/.env.example backend/.env
	@[ -f frontend/.env ] || cp frontend/.env.example frontend/.env
	cd backend && go mod download
	cd frontend && npm install

dev-backend: ## Run the Go API, loading backend/.env when present
	@cd backend && set -a && if [ -f .env ]; then . ./.env; fi; set +a; go run ./cmd/server

dev-frontend: ## Run the Vite dev server
	cd frontend && npm run dev

test: test-backend test-frontend typecheck ## Run all tests and the frontend typecheck

test-backend: ## Run Go tests
	cd backend && go test ./...

test-backend-race: ## Run Go tests with the race detector
	cd backend && go test -race ./...

test-backend-shuffle: ## Run Go tests in randomized order
	cd backend && go test -shuffle=on ./...

test-frontend: ## Run frontend tests once
	cd frontend && npm test

coverage: coverage-backend coverage-frontend ## Generate backend and frontend coverage reports

coverage-backend: ## Generate the Go coverage report under docs/coverage/backend
	@mkdir -p docs/coverage/backend
	cd backend && go test -count=1 -coverprofile=coverage.out ./... > ../docs/coverage/backend/coverage.txt
	cd backend && go tool cover -func=coverage.out >> ../docs/coverage/backend/coverage.txt
	cd backend && go tool cover -html=coverage.out -o ../docs/coverage/backend/index.html
	cd backend && rm -f coverage.out
	@cat docs/coverage/backend/coverage.txt

coverage-frontend: ## Generate the frontend coverage report under docs/coverage/frontend
	@mkdir -p docs/coverage/frontend
	cd frontend && npm run test:coverage > ../docs/coverage/frontend-coverage.tmp 2>&1
	@mv docs/coverage/frontend-coverage.tmp docs/coverage/frontend/coverage.txt
	@cat docs/coverage/frontend/coverage.txt

typecheck: ## Type-check the frontend
	cd frontend && npm run typecheck

build: build-backend build-frontend ## Build both applications

build-backend: ## Build the Go server binary
	cd backend && mkdir -p bin && go build -o bin/server ./cmd/server

build-frontend: ## Build the frontend production bundle
	cd frontend && npm run build

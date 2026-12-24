# Build stage: compile a static Go binary. The repository has only one
# dependency (chi), fetched from go.sum during the build; no source is run here.
FROM golang:1.24-alpine AS build

WORKDIR /src

# Cache module downloads separately from the source.
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

# Runtime stage: a small Alpine image with a non-root user and no build tools.
# Configuration (including CALCULATOR_API_KEY) is injected at runtime by Docker
# Compose or the operator; no .env file or secret is copied into the image.
FROM alpine:3.21

RUN addgroup -S app && adduser -S -G app -u 10001 app

WORKDIR /app
COPY --from=build /out/server /app/server

USER app

# Informational default; Docker Compose sets PORT explicitly.
ENV PORT=8080
EXPOSE 8080

# /healthz is public and does not touch auth, the rate limiter, or the cache.
HEALTHCHECK --interval=10s --timeout=3s --start-period=5s --retries=5 \
  CMD wget -q -O /dev/null http://127.0.0.1:8080/healthz || exit 1

ENTRYPOINT ["/app/server"]

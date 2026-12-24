# Build stage: install locked dependencies and produce the static Vite bundle.
# VITE_API_BASE_URL is baked in at build time; it is a public URL, never a
# secret. Runtime secrets (the user-entered API key) are not part of the image.
#
# Node runs on the build host's native platform ($BUILDPLATFORM) because the
# output is platform-independent static files; the nginx runtime image is
# pulled for the target platform (e.g. linux/amd64 for Cloud Run from an Apple
# Silicon host).
FROM --platform=$BUILDPLATFORM node:24-alpine AS build

WORKDIR /app

# The API base URL is a build-time setting because Vite inlines VITE_* values.
# Docker Compose passes it from VITE_API_BASE_URL (default http://localhost:8080).
ARG VITE_API_BASE_URL=http://localhost:8080
ENV VITE_API_BASE_URL=${VITE_API_BASE_URL}

COPY package.json package-lock.json ./
RUN npm ci

COPY . .
RUN npm run build

# Runtime stage: nginx serves the static bundle with SPA fallback and health
# endpoint. No Node.js toolchain or secret is present in the final image.
FROM nginx:1.27-alpine

# The official nginx entrypoint renders /etc/nginx/templates/*.template with
# envsubst using environment variables. PORT defaults to 80 for Docker Compose;
# Cloud Run overrides it with PORT=8080 (or the port configured for the
# service), so the same image listens on the port Cloud Run requires.
ENV PORT=80
COPY nginx.conf /etc/nginx/templates/default.conf.template
COPY --from=build /app/dist /usr/share/nginx/html

# Host files may be mode 600 (or otherwise not world-readable); normalize the
# static tree so the unprivileged nginx worker can serve every asset, including
# favicon.svg.
RUN chmod -R a+rX /usr/share/nginx/html

EXPOSE 80

HEALTHCHECK --interval=10s --timeout=3s --start-period=5s --retries=5 \
  CMD wget -q -O /dev/null "http://127.0.0.1:${PORT}/healthz" || exit 1

# nginx's official entrypoint renders the template and serves the SPA on $PORT.

# Squelch — multi-stage build
# Base images are pinned by digest and updated on purpose (docs/adr/0013): bump the tag and the
# digest together, from `docker buildx imagetools inspect IMAGE:TAG`.

# Stage 1: Build frontend (must run before Go so go:embed has files to embed)
FROM node:22.24.0-alpine@sha256:2dcba0c1231f6aeb65339ab6c76a46f4c1e5f697de5a48243abdcbf50edbc498 AS node-builder
WORKDIR /src/frontend
COPY frontend/package.json frontend/pnpm-lock.yaml ./
RUN corepack enable && pnpm install --frozen-lockfile
COPY frontend/ .
RUN pnpm build

# Stage 2: Build Go binary with embedded frontend
FROM golang:1.27.5-alpine@sha256:116c17d8c68fa18fe4d06e6701246279c4640780f2b45d91282fa33b3bc8e3b1 AS go-builder
ARG VERSION=dev
WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download && \
  go install github.com/swaggo/swag/cmd/swag@v1.16.4
COPY backend/ .
# Copy the built frontend dist into the go:embed target path
COPY --from=node-builder /src/frontend/dist ./internal/static/dist/
# Generate Swagger docs (gitignored, must be built in CI)
RUN swag init -d cmd/server,internal/handler -g main.go --parseDependency --parseInternal && \
  go build -ldflags="-s -w -X github.com/revtex/squelch/internal/config.Version=${VERSION}" -o /squelch ./cmd/server
# squelch-rekey re-encrypts secrets after the v3.0.0 key-derivation
# change. It ships in the image because the operators who need it are
# running the container, and the server refuses to start until it has
# been run. It needs --entrypoint, because the image's entrypoint execs
# the server: `docker compose run --rm --no-deps --user 1001 \
#   --entrypoint ./squelch-rekey squelch -db /data/squelch.db`.
RUN go build -ldflags="-s -w" -o /squelch-rekey ./cmd/rekey

# Stage 3: Minimal runtime image. Alpine rather than distroless, because Squelch needs FFmpeg at
# run time (docs/adr/0013). Package versions are pinned too: when Alpine replaces one, the build
# fails until it is updated here on purpose.
FROM alpine:3.21.10@sha256:bc21487101ae47172509130ee1092cc273a831968d64b617776d1f69c81e42ab
RUN apk add --no-cache ffmpeg=6.1.2-r1 ca-certificates=20261020-r0 tzdata=2026f-r0 && \
  adduser -D -u 1001 appuser && \
  mkdir -p /data/recordings && chown -R appuser:appuser /data
WORKDIR /app
COPY --from=go-builder /squelch ./squelch
COPY --from=go-builder /squelch-rekey ./squelch-rekey
COPY --chmod=755 entrypoint.sh ./entrypoint.sh
# The server never runs as root (appuser is 1001:1001). A bind-mounted data folder must be
# writable by that user.
USER 1001:1001
# Defaults for standalone docker run; override via environment or compose.
ENV SQUELCH_LISTEN=0.0.0.0:3022
ENV SQUELCH_DB_FILE=/data/squelch.db
ENV SQUELCH_RECORDINGS_DIR=/data/recordings
EXPOSE 3022
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD ["sh", "-c", "wget -qO- http://localhost:3022/api/v1/health || exit 1"]
ENTRYPOINT ["./entrypoint.sh"]

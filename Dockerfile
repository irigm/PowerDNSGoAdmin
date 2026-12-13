# Многоступенчатая сборка: SPA (Vite) -> Go (embed) -> минимальный образ.
# CGO не нужен: SQLite подключается через pure-Go драйвер modernc.org/sqlite.

# --- 1. Сборка фронтенда ---------------------------------------------------
FROM node:22-alpine AS frontend
WORKDIR /src/frontend
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY frontend/ ./
RUN npm run build

# --- 2. Сборка бинарника --------------------------------------------------
FROM golang:1.24-alpine AS backend
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=frontend /src/frontend/dist ./frontend/dist
ARG VERSION=docker
ARG BUILD_DATE=""
RUN BUILD_DATE="${BUILD_DATE:-$(date -u +%Y-%m-%dT%H:%M:%SZ)}" \
    && CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.Version=${VERSION} -X main.BuildDate=${BUILD_DATE}" -o /out/pdns-panel .

# --- 3. Готовый образ -----------------------------------------------------
FROM alpine:3.20
RUN adduser -D -u 1000 pdns \
    && apk add --no-cache ca-certificates tzdata

# config.yaml и panel.db живут в /data (том), поэтому WORKDIR именно там.
WORKDIR /data
COPY --from=backend /out/pdns-panel /usr/local/bin/pdns-panel

USER 1000:1000
EXPOSE 3000
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD wget -qO- http://127.0.0.1:3000/api/health || exit 1

ENTRYPOINT ["/usr/local/bin/pdns-panel"]
CMD ["-config", "/data/config.yaml"]

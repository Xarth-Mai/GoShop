FROM docker.io/library/golang:1.26-bookworm AS go-builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY api ./api
COPY cmd ./cmd
COPY config ./config
COPY core ./core
COPY handlers ./handlers
COPY internal ./internal
COPY models ./models

RUN set -eux; \
    mkdir -p /out; \
    for dir in ./cmd/goshop-*-service; do \
      service="$(basename "$dir")"; \
      CGO_ENABLED=0 go build -ldflags="-s -w" -o "/out/${service}" "$dir"; \
    done

FROM docker.io/oven/bun:1.3-alpine AS web-builder

WORKDIR /src/web

COPY web/package.json web/bun.lock ./
RUN bun install --frozen-lockfile

COPY web ./
RUN bun run build

FROM docker.io/library/caddy:2-alpine

WORKDIR /app

COPY --from=go-builder /out/ /app/bin/
COPY --from=web-builder /src/web/dist /app/web/dist
COPY deploy/Caddyfile.microservices /etc/caddy/Caddyfile
COPY config.example.yaml /app/config.example.yaml

ENV GOSHOP_CONFIG=/app/config/config.yaml
ENV GOSHOP_WEB_ROOT=/app/web/dist

EXPOSE 8080 8101 8102 8103 8104 8105 8106 8107 8108 8109 9101 9102 9103 9104 9105 9106 9107 9108 9109

CMD ["/app/bin/goshop-scheduler-service"]

# Multi-stage build: produce a static-ish binary, then copy into a small runtime image.
FROM golang:1.25-alpine AS build
WORKDIR /src

# Cache module download layer.
COPY go.mod go.sum ./
RUN go mod download

# Build.
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

# ── runtime ────────────────────────────────────────────────────────────────
FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata && adduser -D -u 10001 app
WORKDIR /app

COPY --from=build /out/server /app/server
# Static directory for placeholder served files and uploads (mount a host
# volume here in production to persist uploaded memes across deploys).
RUN mkdir -p /app/static/uploads/memes && chown -R app:app /app/static

USER app
EXPOSE 8080
ENV HOST_IP=0.0.0.0 HTTP_PORT=8080 STORAGE_DIR=/app/static/uploads/memes
ENTRYPOINT ["/app/server"]

# Build context is src/backend-go/.
FROM golang:1.26-alpine AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/backend-go .

# 3.24 and an upgrade, so each image takes the latest Alpine patches
# (WP-16, D-039 Q-2). CI passes the day as CACHE_DATE, so the cached
# layer is redone at least once a day.
FROM alpine:3.24
ARG CACHE_DATE=unset
RUN echo "patches as of ${CACHE_DATE}" \
    && apk upgrade --no-cache \
    && apk --no-cache add ca-certificates tzdata \
    && adduser -D -u 1000 appuser
WORKDIR /app
COPY --from=builder /out/backend-go ./backend-go
USER appuser

# No EXPOSE and no PORT/HOST default baked in: both are runtime-only, read
# from the environment (.env.be) like the Python backend's.
#
# This image runs no migrations. The schema belongs to the Python
# backend's Alembic migrations, which must have been applied to the
# database first (the Python image does that on start).

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD wget -qO- "http://127.0.0.1:${PORT:-8000}/api/v1/health/live" >/dev/null || exit 1

ENTRYPOINT ["./backend-go"]

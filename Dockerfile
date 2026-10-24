# Multi-stage production container for Project Sentinel
# Stage 1: Build the Vite React TypeScript frontend
FROM node:22-alpine AS frontend-builder
WORKDIR /app/frontend

COPY frontend/package*.json ./
RUN npm ci

COPY frontend/ ./
RUN npm run build

# Stage 2: Build the static Go backend
FROM golang:1.24-alpine AS backend-builder
WORKDIR /build

RUN apk add --no-cache ca-certificates tzdata

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /build/sentinel ./cmd/sentinel

# Stage 3: Minimal, rootless-capable Alpine runtime image
FROM alpine:3.21 AS runtime

RUN apk add --no-cache ca-certificates tzdata libcap \
    && addgroup -g 10001 -S sentinel \
    && adduser -u 10001 -S -G sentinel -h /app sentinel \
    && mkdir -p /data /app/web \
    && chown -R sentinel:sentinel /data /app

# Copy compiled backend binary and pre-built frontend static assets
COPY --from=backend-builder --chown=sentinel:sentinel /build/sentinel /app/sentinel
COPY --from=frontend-builder --chown=sentinel:sentinel /app/frontend/dist /app/web

# Grant network capture capabilities to binary so it can run rootless
RUN setcap cap_net_raw,cap_net_admin+eip /app/sentinel 2>/dev/null || true

# Production default environment configuration
ENV SENTINEL_ENV=production \
    SENTINEL_PORT=8080 \
    SENTINEL_DATABASE_PATH=/data/sentinel.db \
    SENTINEL_STATIC_DIR=/app/web

WORKDIR /app
EXPOSE 8080 2055/udp
VOLUME ["/data"]

USER sentinel:sentinel

ENTRYPOINT ["/app/sentinel"]

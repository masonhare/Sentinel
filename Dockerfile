# Multi-stage production container for Project Sentinel
# Stage 1: Build the Vite React TypeScript frontend
FROM node:22-alpine AS frontend-builder
WORKDIR /app/frontend

COPY frontend/package*.json ./
RUN npm ci

COPY frontend/ ./
RUN npm run build

# Stage 2: Build the static Go backend
FROM golang:1.26-alpine AS backend-builder
WORKDIR /build

RUN apk add --no-cache ca-certificates tzdata

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /build/sentinel ./cmd/sentinel
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /build/sentinel-prune ./cmd/sentinel-prune

# Stage 3: Minimal, rootless-capable Alpine runtime image
FROM alpine:3.21 AS runtime

RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -g 10001 -S sentinel \
    && adduser -u 10001 -S -G sentinel -h /app sentinel \
    && mkdir -p /data /app/web \
    && chown -R sentinel:sentinel /data /app

# Copy compiled backend binary and pre-built frontend static assets
COPY --from=backend-builder --chown=sentinel:sentinel /build/sentinel /app/sentinel
COPY --from=backend-builder --chown=sentinel:sentinel /build/sentinel-prune /app/sentinel-prune
COPY --from=frontend-builder --chown=sentinel:sentinel /app/frontend/dist /app/web

# Capture privileges are supplied by deployment configuration when needed.
# File capabilities requiring NET_ADMIN prevent even fixture mode from starting
# under Docker's default capability bounding set.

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

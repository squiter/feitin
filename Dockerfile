# Multi-stage Dockerfile for the Feitin monolith (Web PWA + Go/SQLite binary).

FROM node:22-alpine AS web-builder

WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci

COPY web/ ./
RUN npm run build

FROM golang:1.26-alpine AS backend-builder

WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download

ARG FEITIN_VERSION=dev
COPY backend/ ./
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w -X main.buildVersion=${FEITIN_VERSION}" -o /out/feitin ./cmd/feitin

FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata wget \
    && adduser -D -H -u 10001 feitin \
    && mkdir -p /data /srv/web \
    && chown -R feitin:feitin /data /srv/web

COPY --from=backend-builder /out/feitin /usr/local/bin/feitin
COPY --from=web-builder /src/web/dist /srv/web

ENV FEITIN_WEB_DIR=/srv/web

USER feitin
WORKDIR /data
EXPOSE 8080

ENTRYPOINT ["/usr/local/bin/feitin"]

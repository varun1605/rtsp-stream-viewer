FROM golang:1.27-alpine AS backend-builder

WORKDIR /src/backend

COPY backend/go.mod backend/go.sum ./
RUN go mod download

COPY backend/ ./
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/rtsp-stream-viewer ./cmd/server

FROM bluenviron/mediamtx:1.22.1 AS mediamtx

FROM alpine:3.22

RUN apk add --no-cache bash ca-certificates curl ffmpeg \
    && addgroup -S app \
    && adduser -S -G app app

COPY --from=backend-builder /out/rtsp-stream-viewer /usr/local/bin/rtsp-stream-viewer
COPY --from=mediamtx /mediamtx /usr/local/bin/mediamtx
COPY test-streams/config/mediamtx-production.yml /etc/mediamtx.yml
COPY deployment/demo-entrypoint.sh /usr/local/bin/demo-entrypoint
COPY deployment/run-demo-publisher.sh /usr/local/bin/run-demo-publisher
COPY deployment/healthcheck.sh /usr/local/bin/healthcheck
RUN chmod 755 /usr/local/bin/demo-entrypoint /usr/local/bin/run-demo-publisher /usr/local/bin/healthcheck

ENV APP_ENV=production \
    PORT=8080 \
    FFMPEG_PATH=ffmpeg

EXPOSE 8080
USER app
HEALTHCHECK --interval=30s --timeout=5s --start-period=60s --retries=3 \
  CMD ["/usr/local/bin/healthcheck"]
ENTRYPOINT ["/usr/local/bin/demo-entrypoint"]

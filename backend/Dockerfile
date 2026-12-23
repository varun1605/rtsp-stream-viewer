FROM golang:1.27-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/rtsp-stream-viewer ./cmd/server

FROM alpine:3.22

RUN apk add --no-cache ca-certificates ffmpeg \
    && addgroup -S app \
    && adduser -S -G app app

COPY --from=builder /out/rtsp-stream-viewer /usr/local/bin/rtsp-stream-viewer

ENV APP_ENV=production \
    PORT=8080 \
    FFMPEG_PATH=ffmpeg

EXPOSE 8080
USER app
ENTRYPOINT ["/usr/local/bin/rtsp-stream-viewer"]

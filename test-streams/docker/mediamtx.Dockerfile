FROM bluenviron/mediamtx:1.22.1 AS mediamtx

FROM alpine:3.22

RUN apk add --no-cache ca-certificates curl \
    && addgroup -S mediamtx \
    && adduser -S -G mediamtx mediamtx

COPY --from=mediamtx /mediamtx /usr/local/bin/mediamtx

USER mediamtx
EXPOSE 8554/tcp
ENTRYPOINT ["/usr/local/bin/mediamtx"]

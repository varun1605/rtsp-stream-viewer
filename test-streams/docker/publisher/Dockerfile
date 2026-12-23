FROM alpine:3.22

RUN apk add --no-cache ffmpeg

COPY publish-demo-stream.sh /usr/local/bin/publish-demo-stream
RUN chmod 755 /usr/local/bin/publish-demo-stream

ENTRYPOINT ["/usr/local/bin/publish-demo-stream"]

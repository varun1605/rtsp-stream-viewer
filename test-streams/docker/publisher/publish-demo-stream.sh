#!/bin/sh
set -eu

: "${STREAM_NAME:?STREAM_NAME is required}"
: "${HUE:?HUE is required}"
: "${RTSP_URL:?RTSP_URL is required}"

exec ffmpeg -nostdin -hide_banner -loglevel warning \
  -re -f lavfi -i "testsrc2=size=640x360:rate=15" \
  -vf "hue=h=${HUE},format=yuv420p" \
  -an -c:v libx264 -preset ultrafast -tune zerolatency -threads 1 \
  -g 30 -b:v 500k -maxrate 500k -bufsize 1000k \
  -f rtsp -rtsp_transport tcp "$RTSP_URL"

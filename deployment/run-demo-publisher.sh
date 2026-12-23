#!/bin/sh
set -eu

if [ "$#" -ne 2 ]; then
  echo "Usage: run-demo-publisher camera1|camera2|camera3 hue" >&2
  exit 2
fi

stream_name="$1"
hue="$2"
case "$stream_name" in
  camera1|camera2|camera3) ;;
  *)
    echo "Unknown demo stream: ${stream_name}" >&2
    exit 2
    ;;
esac

publisher_pid=

stop_publisher() {
  trap - INT TERM
  if [ -n "$publisher_pid" ]; then
    kill -TERM "$publisher_pid" 2>/dev/null || true
    wait "$publisher_pid" 2>/dev/null || true
  fi
  exit 0
}

trap stop_publisher INT TERM

while :; do
  ffmpeg -nostdin -hide_banner -loglevel warning \
    -re -f lavfi -i "testsrc2=size=640x360:rate=15" \
    -vf "hue=h=${hue},format=yuv420p" \
    -an -c:v libx264 -preset ultrafast -tune zerolatency -threads 1 \
    -g 30 -b:v 500k -maxrate 500k -bufsize 1000k \
    -f rtsp -rtsp_transport tcp "rtsp://127.0.0.1:8554/${stream_name}" &
  publisher_pid=$!
  if wait "$publisher_pid"; then
    status=0
  else
    status=$?
  fi
  publisher_pid=
  echo "Publisher ${stream_name} exited with status ${status}; retrying in 2 seconds." >&2

  sleep 2 &
  publisher_pid=$!
  wait "$publisher_pid" || true
  publisher_pid=
done

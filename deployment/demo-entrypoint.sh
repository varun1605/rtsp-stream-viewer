#!/bin/bash
set -euo pipefail

children=()

shutdown_children() {
  trap - INT TERM
  for pid in "${children[@]}"; do
    kill -TERM "$pid" 2>/dev/null || true
  done
  for pid in "${children[@]}"; do
    wait "$pid" 2>/dev/null || true
  done
}

trap 'shutdown_children; exit 0' INT TERM

wait_for_mediamtx() {
  for _ in {1..30}; do
    kill -0 "$mediamtx_pid" 2>/dev/null || return 1
    if curl -fsS http://127.0.0.1:9997/v3/paths/list >/dev/null; then
      return 0
    fi
    sleep 1
  done
  return 1
}

wait_for_publisher() {
  local stream_name="$1"
  local url="rtsp://127.0.0.1:8554/${stream_name}"
  for _ in {1..20}; do
    if ffprobe -v error -rw_timeout 3000000 -rtsp_transport tcp \
      -select_streams v:0 -show_entries stream=codec_type -of csv=p=0 "$url" |
      grep -q '^video$'; then
      return 0
    fi
    sleep 1
  done
  return 1
}

/usr/local/bin/mediamtx /etc/mediamtx.yml &
mediamtx_pid=$!
children+=("$mediamtx_pid")

if ! wait_for_mediamtx; then
  echo "MediaMTX did not become ready." >&2
  shutdown_children
  exit 1
fi

/usr/local/bin/run-demo-publisher camera1 0 &
children+=("$!")
/usr/local/bin/run-demo-publisher camera2 120 &
children+=("$!")
/usr/local/bin/run-demo-publisher camera3 240 &
children+=("$!")

for stream_name in camera1 camera2 camera3; do
  if ! wait_for_publisher "$stream_name"; then
    echo "Demo publisher ${stream_name} did not become ready." >&2
    shutdown_children
    exit 1
  fi
done

/usr/local/bin/rtsp-stream-viewer &
children+=("$!")

set +e
wait -n "${children[@]}"
status=$?
set -e

echo "A supervised service exited unexpectedly (status ${status}); stopping the demo container." >&2
shutdown_children
exit 1

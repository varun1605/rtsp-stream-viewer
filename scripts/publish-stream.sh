#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$SCRIPT_DIR/test-streams-common.sh"

if [[ "$#" -ne 1 ]]; then
  log_error "Usage: $0 camera1|camera2|camera3"
  exit 2
fi

stream_name="$1"
case "$stream_name" in
  camera1|camera2|camera3) ;;
  *)
    log_error "Unknown stream '$stream_name'. Expected camera1, camera2, or camera3."
    exit 2
    ;;
esac

require_commands ffmpeg lsof ps
ensure_runtime_dirs

if [[ ! -s "$SAMPLE_VIDEO" ]]; then
  log_error "Sample video is missing. Run scripts/generate-sample-video.sh first."
  exit 1
fi

if ! managed_pid "$MEDIAMTX_PID_FILE" mediamtx >/dev/null; then
  log_error "The project-managed MediaMTX server is not running. Run scripts/start-mediamtx.sh first."
  exit 1
fi

pid_file="$(pid_file_for_stream "$stream_name")"
if pid="$(managed_pid "$pid_file" publisher "$stream_name")"; then
  log_info "$stream_name is already publishing (PID $pid)."
  exit 0
fi

ffmpeg_bin="$(command -v ffmpeg)"
stream_log="$(log_file_for_stream "$stream_name")"
stream_url="$RTSP_BASE_URL/$stream_name"
: > "$stream_log"

"$ffmpeg_bin" -hide_banner -loglevel warning \
  -re -stream_loop -1 -i "$SAMPLE_VIDEO" \
  -an -vf 'scale=640:360:force_original_aspect_ratio=decrease,pad=640:360:(ow-iw)/2:(oh-ih)/2,fps=15' \
  -c:v libx264 -preset ultrafast -tune zerolatency -threads 1 \
  -pix_fmt yuv420p -g 30 -b:v 500k -maxrate 500k -bufsize 1000k \
  -f rtsp -rtsp_transport tcp "$stream_url" >> "$stream_log" 2>&1 &
pid=$!
umask 077
printf '%s\n' "$pid" > "$pid_file"

sleep 1
if ! kill -0 "$pid" 2>/dev/null || ! process_matches "$pid" publisher "$stream_name"; then
  rm -f "$pid_file"
  log_error "FFmpeg exited while publishing $stream_name. Recent log output:"
  tail -n 40 "$stream_log" >&2
  exit 1
fi

log_info "$stream_name is publishing to $stream_url (PID $pid)."

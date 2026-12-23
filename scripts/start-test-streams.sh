#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$SCRIPT_DIR/test-streams-common.sh"

require_commands ffmpeg ffprobe mediamtx lsof ps
ensure_runtime_dirs

if [[ ! -s "$SAMPLE_VIDEO" ]]; then
  "$SCRIPT_DIR/generate-sample-video.sh"
fi

cleanup_on_failure() {
  status=$?
  if [[ "$status" -ne 0 ]]; then
    log_error "Startup or verification failed; stopping project-managed test processes."
    "$SCRIPT_DIR/stop-test-streams.sh" || true
  fi
}
trap cleanup_on_failure EXIT

"$SCRIPT_DIR/start-mediamtx.sh"
"$SCRIPT_DIR/publish-stream.sh" camera1
"$SCRIPT_DIR/publish-stream.sh" camera2
"$SCRIPT_DIR/publish-stream.sh" camera3

probe_stream() {
  local stream_name="$1"
  local stream_url="$RTSP_BASE_URL/$stream_name"
  local stream_info=""
  local attempt=0

  while [[ "$attempt" -lt 10 ]]; do
    if stream_info="$(ffprobe -v error -rw_timeout 3000000 -rtsp_transport tcp \
      -select_streams v:0 -show_entries stream=codec_name,width,height \
      -of default=noprint_wrappers=1 "$stream_url" 2>/dev/null)" &&
      [[ -n "$stream_info" ]]; then
      log_info "$stream_url verified:"
      printf '%s\n' "$stream_info"
      return 0
    fi
    sleep 0.5
    attempt=$((attempt + 1))
  done

  log_error "Could not probe $stream_url after bounded retries. Recent publisher log:"
  tail -n 40 "$(log_file_for_stream "$stream_name")" >&2
  return 1
}

probe_stream camera1
probe_stream camera2
probe_stream camera3

trap - EXIT
log_info "All three RTSP streams are publishing and readable."

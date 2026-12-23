#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$SCRIPT_DIR/test-streams-common.sh"

require_commands ffmpeg
ensure_runtime_dirs

if [[ -s "$SAMPLE_VIDEO" ]]; then
  log_info "Using existing synthetic sample: $SAMPLE_VIDEO"
  exit 0
fi

if ! ffmpeg -hide_banner -encoders 2>/dev/null | grep -q 'libx264'; then
  log_error "FFmpeg must include the libx264 encoder to create the sample video."
  exit 1
fi

temporary_video="$MEDIA_DIR/sample-cctv.tmp.mp4"
trap 'rm -f "$temporary_video"' EXIT

log_info "Generating a 12-second 640x360, 15 fps synthetic test pattern."
if ! ffmpeg -hide_banner -loglevel error \
  -f lavfi -i 'testsrc2=size=640x360:rate=15' \
  -t 12 -an -c:v libx264 -preset ultrafast -crf 30 \
  -pix_fmt yuv420p -movflags +faststart "$temporary_video"; then
  log_error "FFmpeg could not generate the synthetic sample video."
  exit 1
fi

mv "$temporary_video" "$SAMPLE_VIDEO"
log_info "Created $SAMPLE_VIDEO ($(du -h "$SAMPLE_VIDEO" | awk '{print $1}'))."

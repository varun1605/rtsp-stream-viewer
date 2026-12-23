#!/usr/bin/env bash

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
TEST_STREAMS_DIR="$PROJECT_ROOT/test-streams"
RUNTIME_DIR="$TEST_STREAMS_DIR/.runtime"
LOG_DIR="$TEST_STREAMS_DIR/logs"
MEDIA_DIR="$TEST_STREAMS_DIR/media"
SAMPLE_VIDEO="$MEDIA_DIR/sample-cctv.mp4"
MEDIAMTX_CONFIG="$TEST_STREAMS_DIR/config/mediamtx.yml"
MEDIAMTX_PID_FILE="$RUNTIME_DIR/mediamtx.pid"
RTSP_BASE_URL="rtsp://127.0.0.1:8554"

log_info() {
  printf '[test-streams] %s\n' "$*"
}

log_error() {
  printf '[test-streams] ERROR: %s\n' "$*" >&2
}

require_commands() {
  local name
  for name in "$@"; do
    if ! command -v "$name" >/dev/null 2>&1; then
      log_error "Required command '$name' was not found in PATH."
      return 1
    fi
  done
}

ensure_runtime_dirs() {
  mkdir -p "$RUNTIME_DIR" "$LOG_DIR" "$MEDIA_DIR"
  chmod 700 "$RUNTIME_DIR"
}

pid_file_for_stream() {
  printf '%s/%s.pid\n' "$RUNTIME_DIR" "$1"
}

log_file_for_stream() {
  printf '%s/%s.log\n' "$LOG_DIR" "$1"
}

process_matches() {
  local pid="$1"
  local kind="$2"
  local stream="${3:-}"
  local process_command

  process_command="$(ps -p "$pid" -o command= 2>/dev/null || true)"
  [[ -n "$process_command" ]] || return 1

  case "$kind" in
    mediamtx)
      [[ "$process_command" == *mediamtx* && "$process_command" == *"$MEDIAMTX_CONFIG"* ]]
      ;;
    publisher)
      [[ "$process_command" == *ffmpeg* &&
        "$process_command" == *"$SAMPLE_VIDEO"* &&
        "$process_command" == *"$RTSP_BASE_URL/$stream"* &&
        "$process_command" == *"-rtsp_transport tcp"* ]]
      ;;
    *)
      return 1
      ;;
  esac
}

managed_pid() {
  local pid_file="$1"
  local kind="$2"
  local stream="${3:-}"
  local pid

  [[ -f "$pid_file" ]] || return 1
  IFS= read -r pid < "$pid_file" || true

  if [[ ! "$pid" =~ ^[1-9][0-9]*$ ]]; then
    log_error "Ignoring invalid PID file: $pid_file"
    rm -f "$pid_file"
    return 1
  fi

  if kill -0 "$pid" 2>/dev/null && process_matches "$pid" "$kind" "$stream"; then
    printf '%s\n' "$pid"
    return 0
  fi

  if kill -0 "$pid" 2>/dev/null; then
    log_error "PID $pid no longer matches the recorded $kind process; leaving it untouched."
  fi
  rm -f "$pid_file"
  return 1
}

stop_managed_process() {
  local pid_file="$1"
  local kind="$2"
  local label="$3"
  local stream="${4:-}"
  local pid
  local attempt=0

  if ! pid="$(managed_pid "$pid_file" "$kind" "$stream")"; then
    return 0
  fi

  if ! process_matches "$pid" "$kind" "$stream"; then
    log_error "Process identity changed before stopping $label; leaving it untouched."
    return 1
  fi

  log_info "Stopping $label (PID $pid)."
  if ! kill -TERM "$pid" 2>/dev/null; then
    log_error "Could not send SIGTERM to $label (PID $pid)."
    return 1
  fi

  while [[ "$attempt" -lt 50 ]]; do
    if ! kill -0 "$pid" 2>/dev/null; then
      break
    fi
    sleep 0.1
    attempt=$((attempt + 1))
  done

  if kill -0 "$pid" 2>/dev/null && process_matches "$pid" "$kind" "$stream"; then
    log_info "$label did not stop after SIGTERM; sending SIGKILL to the verified process."
    kill -KILL "$pid" 2>/dev/null || true
  fi

  attempt=0
  while [[ "$attempt" -lt 20 ]] && kill -0 "$pid" 2>/dev/null; do
    sleep 0.1
    attempt=$((attempt + 1))
  done

  if kill -0 "$pid" 2>/dev/null && process_matches "$pid" "$kind" "$stream"; then
    log_error "$label (PID $pid) is still running; its PID file was retained."
    return 1
  fi

  rm -f "$pid_file"
  log_info "$label stopped."
}

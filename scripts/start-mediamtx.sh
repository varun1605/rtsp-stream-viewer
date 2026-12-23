#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$SCRIPT_DIR/test-streams-common.sh"

require_commands mediamtx lsof ps
ensure_runtime_dirs

if pid="$(managed_pid "$MEDIAMTX_PID_FILE" mediamtx)"; then
  log_info "MediaMTX is already running under this project (PID $pid)."
  exit 0
fi

port_pids="$(lsof -nP -iTCP:8554 -sTCP:LISTEN -t 2>/dev/null || true)"
if [[ -n "$port_pids" ]]; then
  log_error "TCP port 8554 is already in use by PID(s): $(printf '%s' "$port_pids" | tr '\n' ' ')."
  log_error "No process was stopped. Stop the conflicting service or choose another port."
  exit 1
fi

if ! mediamtx --validate-conf "$MEDIAMTX_CONFIG"; then
  log_error "MediaMTX rejected $MEDIAMTX_CONFIG."
  exit 1
fi

mediamtx_bin="$(command -v mediamtx)"
mediamtx_log="$(log_file_for_stream mediamtx)"
: > "$mediamtx_log"
"$mediamtx_bin" "$MEDIAMTX_CONFIG" >> "$mediamtx_log" 2>&1 &
pid=$!
umask 077
printf '%s\n' "$pid" > "$MEDIAMTX_PID_FILE"

attempt=0
while [[ "$attempt" -lt 40 ]]; do
  if ! kill -0 "$pid" 2>/dev/null || ! process_matches "$pid" mediamtx; then
    break
  fi
  if lsof -nP -iTCP:8554 -sTCP:LISTEN >/dev/null 2>&1; then
    log_info "MediaMTX is listening on 127.0.0.1:8554 (PID $pid)."
    exit 0
  fi
  sleep 0.25
  attempt=$((attempt + 1))
done

stop_managed_process "$MEDIAMTX_PID_FILE" mediamtx "MediaMTX" || true
log_error "MediaMTX did not open port 8554. Recent log output:"
tail -n 40 "$mediamtx_log" >&2
exit 1

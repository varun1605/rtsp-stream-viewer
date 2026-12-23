#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "$SCRIPT_DIR/test-streams-common.sh"

require_commands ps

stop_managed_process "$(pid_file_for_stream camera1)" publisher "camera1 publisher" camera1
stop_managed_process "$(pid_file_for_stream camera2)" publisher "camera2 publisher" camera2
stop_managed_process "$(pid_file_for_stream camera3)" publisher "camera3 publisher" camera3
stop_managed_process "$MEDIAMTX_PID_FILE" mediamtx "MediaMTX"

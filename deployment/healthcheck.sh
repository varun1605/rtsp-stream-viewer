#!/bin/sh
set -eu

port="${PORT:-8080}"
curl -fsS "http://127.0.0.1:${port}/health" >/dev/null

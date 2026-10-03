#!/usr/bin/env bash
set -euo pipefail

pids=()
cleanup() {
  trap - EXIT INT TERM
  if ((${#pids[@]})); then
    kill "${pids[@]}" 2>/dev/null || true
    wait "${pids[@]}" 2>/dev/null || true
  fi
}
trap cleanup EXIT
trap 'exit 0' INT TERM

mkdir -p /data /login-state
Xvfb "${DISPLAY:-:99}" -screen 0 "${XVFB_GEOMETRY:-1365x900x24}" -nolisten tcp &
pids+=("$!")
for attempt in {1..30}; do
  if xdpyinfo -display "${DISPLAY:-:99}" >/dev/null 2>&1; then break; fi
  sleep 0.2
done
xdpyinfo -display "${DISPLAY:-:99}" >/dev/null

/app/sparkpilot &
pids+=("$!")
wait -n "${pids[@]}"
exit 1

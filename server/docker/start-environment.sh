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

mkdir -p /data
Xvfb "$DISPLAY" -screen 0 "${XVFB_GEOMETRY:-1365x900x24}" -nolisten tcp &
pids+=("$!")
for attempt in {1..30}; do
  if xdpyinfo -display "$DISPLAY" >/dev/null 2>&1; then break; fi
  sleep 0.2
done
xdpyinfo -display "$DISPLAY" >/dev/null

x11vnc -display "$DISPLAY" -localhost -rfbport 5900 -forever -shared -nopw -noxdamage &
pids+=("$!")
websockify --web=/usr/share/novnc 6081 localhost:5900 &
pids+=("$!")

if [ "${MANUAL_BROWSER:-false}" = "true" ]; then
  node /workspace/docker/manual-browser.cjs &
  pids+=("$!")
fi

if [ -n "${SPARKPILOT_SERVER_BINARY:-}" ]; then
  mkdir -p "$(dirname "$SPARKPILOT_SERVER_BINARY")"
  go build -o "$SPARKPILOT_SERVER_BINARY" ./cmd/sparkpilot
  "$SPARKPILOT_SERVER_BINARY" &
  pids+=("$!")
fi

echo 'Sparkpilot environment services started.'
echo 'noVNC: http://127.0.0.1:6081/vnc.html'
wait -n "${pids[@]}"
exit 1

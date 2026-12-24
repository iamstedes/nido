#!/usr/bin/env bash
# Test the built Tauri binary with a private X server, mock socket and profile.
set -euo pipefail
cd "$(dirname "$0")/.."
# xdotool matches the title "Nidō" only in a UTF-8 locale; the default of a bare container is not.
export LANG=C.UTF-8 LC_ALL=C.UTF-8
app=${1:-src-tauri/target/debug/nido}
if [[ ! -x "$app" || ! -x "$(dirname "$app")/agentctl" ]]; then
  echo "Build the Linux app and sidecar first (npm run build:linux)." >&2
  exit 1
fi
profile=$(mktemp -d /tmp/nido-x11.XXXXXXXX)
trap 'rm -rf -- "$profile"' EXIT
export HOME=$profile TMPDIR=$profile XDG_CONFIG_HOME=$profile/config XDG_DATA_HOME=$profile/data
export XDG_CACHE_HOME=$profile/cache XDG_RUNTIME_DIR=$profile/run XDG_STATE_HOME=$profile/state
mkdir -m 700 "$XDG_RUNTIME_DIR"
export WEBKIT_DISABLE_COMPOSITING_MODE=1 GDK_BACKEND=x11 GDK_SCALE=1 GDK_DPI_SCALE=1
unset WAYLAND_DISPLAY SESSION_MANAGER
xvfb-run -a -s '-screen 0 1280x800x24 -nolisten tcp' dbus-run-session -- bash -eu -o pipefail -s "$app" <<'TEST'
app=$1
pids=()
cleanup() {
  result=$?
  if ((result)); then
    echo "Failure on X11 display $DISPLAY" >&2
    tail -30 "$HOME/app.log" || true
    xwininfo -root -tree | head -35 || true
  fi
  for pid in "${pids[@]}"; do kill "$pid" 2>/dev/null || true; done
}
trap cleanup EXIT
xfwm4 --compositor=on >"$HOME/wm.log" 2>&1 &
pids+=($!)
for i in {1..100}; do
  if xprop -root _NET_SUPPORTING_WM_CHECK | grep -q 'window id'; then break; fi
  sleep .1
done
xprop -root _NET_SUPPORTING_WM_CHECK | grep -q 'window id'
xmessage -title 'Nido focus test' -geometry 600x400+340+150 'Background window' &
pids+=($!)
other=$(timeout 10 xdotool search --sync --onlyvisible --name '^Nido focus test$')
xdotool windowactivate --sync "$other" mousemove 100 700
# Slow the mock so a permission cannot interrupt the test. No TCP listener.
"$(dirname "$app")/agentctl" desk-mock --socket "$TMPDIR/nido-mock.sock" --addr '' --speed 0.01 &
pids+=($!)
for i in {1..50}; do [[ -S "$TMPDIR/nido-mock.sock" ]] && break; sleep .1; done
[[ -S "$TMPDIR/nido-mock.sock" ]]
"$app" >"$HOME/app.log" 2>&1 &
pids+=($!)
pill=$(timeout 25 xdotool search --sync --onlyvisible --name '^Nidō$') || {
  echo 'The Nidō window did not appear in 25 s: see the app log below (a non-UTF-8 locale also hides the title).' >&2
  false
}
geometry() {
  eval "$(xdotool getwindowgeometry --shell "$pill")"
}
wait_height() {
  for i in {1..150}; do
    geometry
    if ((HEIGHT == $1)); then
      echo "Nidō  ${WIDTH}x${HEIGHT} at $X,$Y"
      return
    fi
    sleep .1
  done
  echo "Expected height $1, got $HEIGHT" >&2
  return 1
}
centered() { ((Y == 0 && X == (1280-WIDTH)/2)); }
# A new profile gets the welcome card in the pill's quick panel: wait for it, answer
# “Stay in the demo” (34 px above the bottom edge), then “No, thanks” to the tour, which comes
# in the same place, then wait for a pill that stays.
answered=0 calm=0
for i in {1..160}; do
  geometry
  if ((HEIGHT >= 180 && HEIGHT <= 260 && WIDTH == 420 && Y == 0)); then
    xdotool mousemove "$((X+241))" 60 sleep .1 mousemove "$((X+241))" "$((HEIGHT-34))" sleep .3 click 1
    answered=1 calm=0
  elif ((HEIGHT == 52)); then
    calm=$((calm+1))
    if ((answered && calm >= 12)); then break; fi
  else
    calm=0
  fi
  sleep .25
done
((answered)) || { echo 'The welcome card did not appear' >&2; false; }
xdotool mousemove 100 700
wait_height 52
centered
xdotool windowactivate --sync "$other"
xprop -id "$pill" _NET_WM_STATE | grep _NET_WM_STATE_ABOVE
# A stable GTK width prevents an X11 move between the two layouts.
# Sample the left edge while closing, not just at the endpoints.
check_close() {
  xdotool key Escape mousemove 100 700
  for i in {1..100}; do
    geometry
    ((WIDTH == 420 && X == 430))
    if ((HEIGHT == 52)); then return; fi
    sleep .02
  done
  echo 'Pill did not collapse' >&2
  return 1
}
# Wait for the mock avatars, then click the right-hand disclosure button.
for i in {1..100}; do
  geometry
  if ((WIDTH == 420 && HEIGHT == 52)); then break; fi
  sleep .1
done
((WIDTH == 420 && HEIGHT == 52))
centered
sleep 1
xdotool mousemove "$((X+WIDTH/2+61))" 24 click 1 mousemove 640 24
wait_height 540
sleep 1.2
geometry
((WIDTH == 420 && HEIGHT == 540))
drag() {
  xdotool mousemove "$((X+30))" "$((Y+24))" mousedown 1 sleep .2 \
    mousemove_relative 40 40 sleep .2 mousemove_relative 100 80 sleep .2 mouseup 1
}
# Pinned at the top centre (the default): dragging the rail does nothing.
drag
sleep .6
geometry
centered
# “Pin to top center” is in the settings, which keep the panel open. Without it the rail drags.
xdotool mousemove "$((X+353))" "$((Y+66))" click 1
sleep .8
xdotool mousemove "$((X+368))" "$((Y+309))" click 1
sleep .3
drag
sleep 1.2
geometry
echo "After drag: $WIDTH x $HEIGHT at $X,$Y"
((X + WIDTH/2 > 640 && Y > 0))
((HEIGHT == 540))
xdotool mousemove "$((X+368))" "$((Y+309))" click 1
for i in {1..40}; do
  geometry
  if centered; then break; fi
  sleep .05
done
echo "After lock: $WIDTH x $HEIGHT at $X,$Y"
centered
((HEIGHT == 540))
check_close
centered
xdotool mousemove 640 300 click 1
[[ "$(xdotool getactivewindow)" == "$other" ]]
# Keep the other app active and verify the pill is still under the pointer.
wmctrl -i -r "$other" -b add,fullscreen
sleep .8
xprop -id "$other" _NET_WM_STATE | grep _NET_WM_STATE_FULLSCREEN
# The two transparent sides of the 420px GTK window must pass clicks through.
for x in 480 800; do
  xdotool mousemove "$x" 24
  xdotool getmouselocation --shell | grep -Fx "WINDOW=$other"
done
xdotool mousemove 640 24
xdotool getmouselocation --shell | grep -Fx "WINDOW=$pill"
[[ "$(xdotool getactivewindow)" == "$other" ]]
echo 'OK: focus, centering, expansion, drag, recentering, Escape, external click and fullscreen'
TEST

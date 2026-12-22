#!/bin/bash
# Memory of Nidō on macOS, one line per process, for docs/ram-mac-test.md.
#
#   scripts/mem-mac.sh baseline    before starting Nidō: notes the WebKit
#                                  processes other apps already have
#   scripts/mem-mac.sh <moment>    with Nidō running: prints, and appends to
#                                  mem-mac.log, the memory of Nidō, its
#                                  daemon, its WebKit processes and whisper-cli
#
# Two figures: RSS (from ps) and the physical footprint (from `footprint`,
# what Activity Monitor shows as "Memoria"), when that tool is there.
# Plain bash 3.2 (the one macOS ships): no associative arrays.

set -u
base="${TMPDIR:-/tmp}/nido-mem-baseline.txt"
out="mem-mac.log"

webkit_pids() {
  ps -axo pid=,comm= | awk '/com\.apple\.WebKit\./ {print $1}'
}

if [ "${1:-}" = "baseline" ]; then
  webkit_pids >"$base"
  echo "WebKit già attivi: $(wc -l <"$base" | tr -d ' ') processi (salvati in $base)"
  echo "Ora avvia Nidō e, dopo un minuto: scripts/mem-mac.sh avvio"
  exit 0
fi

moment="${1:?uso: scripts/mem-mac.sh baseline | <momento>, es. avvio}"
[ -f "$base" ] || { echo "manca la baseline: scripts/mem-mac.sh baseline (prima di avviare Nidō)"; exit 1; }

footprint_mb() {
  command -v footprint >/dev/null 2>&1 || { echo "-"; return; }
  # "Footprint: 123 MB" in the summary; "-" when the line is not there.
  footprint -p "$1" 2>/dev/null | awk '/[Ff]ootprint:/ {for (i=1;i<=NF;i++) if ($i ~ /^[0-9.]+$/) {print $i" "$(i+1); exit}}' | grep . || echo "-"
}

row() { # pid role
  rss_kb=$(ps -o rss= -p "$1" 2>/dev/null | tr -d ' ')
  [ -n "$rss_kb" ] || return
  printf '%s\t%s\t%s\tRSS %d MB\tfootprint %s\n' "$moment" "$2" "$1" $((rss_kb / 1024)) "$(footprint_mb "$1")"
}

{
  echo "# $(date '+%Y-%m-%d %H:%M:%S') · $moment · macOS $(sw_vers -productVersion 2>/dev/null) $(uname -m)"
  found=0
  for p in $(ps -axo pid=,command= | awk '/Nid[^\/]*\.app\/Contents\/MacOS\// && !/awk/ {print $1}'); do
    case "$(ps -o command= -p "$p")" in
      *agentctl*) row "$p" "daemon (agentctl)" ;;
      *) row "$p" "app (Nidō)"; found=1 ;;
    esac
  done
  for p in $(pgrep -x agentctl); do
    ps -o command= -p "$p" | grep -q 'Nid[^/]*\.app' || row "$p" "daemon (agentctl, fuori dall'app)"
  done
  for p in $(pgrep -x whisper-cli); do row "$p" "whisper-cli"; done
  for p in $(webkit_pids); do
    grep -qx "$p" "$base" || row "$p" "WebKit $(ps -o comm= -p "$p" | sed 's/.*com\.apple\.WebKit\.//')"
  done
  [ "$found" = 1 ] || echo "# Nidō non trovato: è avviato dal pacchetto .app?"
} | tee -a "$out"
echo "(aggiunto a $(pwd)/$out)"

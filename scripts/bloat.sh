#!/usr/bin/env bash
# Prints live LOC and % share for each Illuminate subsystem.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

loc() {
  local sum=0
  for f in "$@"; do
    if [ -f "$f" ]; then
      sum=$((sum + $(wc -l < "$f")))
    fi
  done
  echo "$sum"
}

s_agents=$(loc backend/internal/agents/processes.go backend/internal/agents/transcripts.go backend/internal/agents/scorer.go)
s_s1_core=$(loc backend/internal/s1/probes.go backend/internal/s1/client.go backend/internal/s1/queue.go backend/internal/s1/config.go)
s_s1_mgr=$(loc backend/internal/s1/models.go backend/internal/s1/server.go)
s_tasks=$(loc backend/internal/tasks/store.go)
s_daemon=$(loc backend/cmd/illuminate/main.go backend/internal/daemon/server.go backend/internal/types/types.go)
s_electron=$(loc app/electron/main.js app/electron/backendClient.js app/electron/ipc/hud.js app/electron/preload.js)
s_ui=$(loc app/ui/index.html app/ui/styles/app.css app/ui/js/state.js app/ui/js/meters.js app/ui/js/sidebar.js app/ui/js/stage.js app/ui/js/app.js)
s_hud=$((s_electron + s_ui))

s_tests=$(loc backend/internal/agents/transcripts_test.go backend/internal/s1/probes_test.go backend/internal/tasks/store_test.go)
total=$((s_agents + s_s1_core + s_s1_mgr + s_tasks + s_daemon + s_hud))

row() {
  local name="$1" n="$2"
  local pct
  pct=$(awk "BEGIN { printf \"%.1f\", ($n / $total) * 100 }")
  printf "%-34s %6d LOC  (%5s%%)\n" "$name" "$n" "$pct"
}

echo "Illuminate — Subsystem Code Bloat"
echo "=========================================================="
row "1. Agents (Discovery & Transcripts)" "$s_agents"
row "2. S1 Core (Probe, Client, Queue)"   "$s_s1_core"
row "3. S1 Model Registry & Server Mgr"   "$s_s1_mgr"
row "4. Completed Task Log"               "$s_tasks"
row "5. Daemon, CLI & Shared Types"       "$s_daemon"
row "6. Electron HUD & UI"                "$s_hud"
echo "----------------------------------------------------------"
printf "%-34s %6d LOC  (100.0%%)\n" "TOTAL (prod code)" "$total"
printf "%-34s %6d LOC\n" "Tests (Go)" "$s_tests"

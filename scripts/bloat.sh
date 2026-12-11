#!/usr/bin/env bash
# Prints live LOC and % share for the 3 Illuminate subsystems: UI, Daemon/API, System 1.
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

s_ui=$(loc \
  mac/main.swift \
  ui/index.html ui/styles/app.css \
  ui/js/state.js ui/js/meters.js ui/js/sidebar.js ui/js/phases.js ui/js/stage.js ui/js/app.js)

s_backend=$(loc \
  backend/cmd/illuminate/main.go \
  backend/internal/daemon/server.go \
  backend/internal/daemon/godspeed.go \
  backend/internal/daemon/fin_hook.go \
  backend/internal/daemon/focus.go \
  backend/internal/daemon/s2_why.go \
  backend/internal/types/types.go \
  backend/internal/agents/processes.go \
  backend/internal/agents/transcripts.go \
  backend/internal/agents/trace.go \
  backend/internal/agents/scorer.go \
  backend/internal/tasks/store.go \
  backend/internal/workspace/workspace.go \
  backend/internal/workspace/history.go)

s_s1=$(loc \
  backend/internal/s1/probes.go \
  backend/internal/s1/client.go \
  backend/internal/s1/queue.go \
  backend/internal/s1/config.go \
  backend/internal/s1/server.go)

s_tests=$(loc \
  backend/internal/agents/scorer_test.go \
  backend/internal/agents/transcripts_test.go \
  backend/internal/daemon/fin_hook_test.go \
  backend/internal/daemon/focus_test.go \
  backend/internal/daemon/refresh_test.go \
  backend/internal/daemon/s2_why_test.go \
  backend/internal/daemon/workspace_api_test.go \
  backend/internal/s1/probes_test.go \
  backend/internal/s1/queue_test.go \
  backend/internal/tasks/store_test.go \
  backend/internal/workspace/workspace_test.go \
  backend/internal/workspace/history_test.go)

total=$((s_ui + s_backend + s_s1))

row() {
  local name="$1" n="$2"
  local pct
  pct=$(awk "BEGIN { printf \"%.1f\", ($n / $total) * 100 }")
  printf "%-22s %6d LOC  (%5s%%)\n" "$name" "$n" "$pct"
}

echo "Illuminate — Code Bloat by Subsystem"
echo "============================================"
row "1. UI (mac + web)"     "$s_ui"
row "2. Daemon & API"       "$s_backend"
row "3. System 1"           "$s_s1"
echo "--------------------------------------------"
printf "%-22s %6d LOC  (100.0%%)\n" "TOTAL (prod)" "$total"
printf "%-22s %6d LOC\n" "Tests (Go)" "$s_tests"

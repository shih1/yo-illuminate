#!/usr/bin/env bash
# Prints live LOC and % share for the 3 Illuminate subsystems: UI, Backend, System 1.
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
  app/electron/main.js app/electron/backendClient.js app/electron/ipc/hud.js app/electron/preload.js \
  app/ui/index.html app/ui/styles/app.css \
  app/ui/js/state.js app/ui/js/meters.js app/ui/js/sidebar.js app/ui/js/stage.js app/ui/js/app.js)

s_backend=$(loc \
  backend/cmd/illuminate/main.go \
  backend/internal/daemon/server.go \
  backend/internal/types/types.go \
  backend/internal/agents/processes.go \
  backend/internal/agents/transcripts.go \
  backend/internal/agents/scorer.go \
  backend/internal/tasks/store.go)

s_s1=$(loc \
  backend/internal/s1/probes.go \
  backend/internal/s1/client.go \
  backend/internal/s1/queue.go \
  backend/internal/s1/config.go \
  backend/internal/s1/models.go \
  backend/internal/s1/server.go)

s_tests=$(loc \
  backend/internal/agents/transcripts_test.go \
  backend/internal/s1/probes_test.go \
  backend/internal/tasks/store_test.go)

total=$((s_ui + s_backend + s_s1))

row() {
  local name="$1" n="$2"
  local pct
  pct=$(awk "BEGIN { printf \"%.1f\", ($n / $total) * 100 }")
  printf "%-20s %6d LOC  (%5s%%)\n" "$name" "$n" "$pct"
}

echo "Illuminate — Code Bloat by Subsystem"
echo "=========================================="
row "1. UI"        "$s_ui"
row "2. Backend"   "$s_backend"
row "3. System 1"  "$s_s1"
echo "------------------------------------------"
printf "%-20s %6d LOC  (100.0%%)\n" "TOTAL (prod)" "$total"
printf "%-20s %6d LOC\n" "Tests (Go)" "$s_tests"

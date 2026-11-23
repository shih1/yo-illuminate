# Illuminate

Minimal real-time agent confidence HUD and completed task log — Go daemon (`http://127.0.0.1:17171`) + native macOS `WKWebView` window (`mac/main.swift`). Zero Electron, zero `node_modules`.

## What It Does
- **Live Agents (`AGENTS (PS)`):** Discovers strictly running CLI coding agents (`agy`, `claude`, `codex`, `aider`, `openhands`) via `ps aux` + `lsof` and tails their on-disk JSONL transcripts.
- **Local System-1 Readiness (`godspeed`):** Probes local System One (`POST /v1/systemone`) with a single Godspeed readiness prompt and plots confidence vs. context size over turns.
- **S1 Model Selector:** Topbar dropdown to hot-swap local GGUF / HuggingFace / external HTTP System-1 models (`~/.illuminate/s1-models.json`) and manage local `llama serve`.
- **Completed Task Log (`Completed`):** Append-only log (`~/.illuminate/completed-tasks.jsonl`) tracing completed tasks (`PLAN → SESSION → COMMIT → VERIFY`) with an inline plan viewer.

---

## Architecture & Data Flow

```mermaid
flowchart LR
    OS["Host OS & Disk<br/>ps aux · lsof · JSONL transcripts<br/>completed-tasks.jsonl"]
    BE["Daemon & API (:17171)<br/>backend/cmd, daemon, agents, tasks, types"]
    S1["System 1<br/>backend/internal/s1"]
    LLAMA["llama serve (:8080)<br/>POST /v1/systemone"]
    UI["UI (macOS WKWebView / Browser)<br/>mac/main.swift · ui/*"]

    OS <--> BE
    BE <-->|"stateText / p(godspeed) / hot-swap"| S1
    S1 <-->|"noul probe · spawn/stop"| LLAMA
    BE <-->|"GET /api/state · POST /api/s1/models/hot-swap<br/>GET /api/tasks/plan · static ui/"| UI
```

---

## Subsystem Bloat Monitor

Run `./scripts/bloat.sh` anytime to track LOC per subsystem.

| # | Subsystem | Paths | LOC | Share | What Lives Here & Known Bloat |
| :--- | :--- | :--- | ---: | ---: | :--- |
| **1** | **UI (mac + web)** | [mac/main.swift](mac/main.swift), [ui/](ui/) | 1,232 | 22.2% | Native macOS `WKWebView` shell (122 LOC, 79 KB binary) + vanilla HTML/JS/CSS (`ui/`). Zero npm dependencies. |
| **2** | **Daemon & API** | [backend/cmd/](backend/cmd/), [daemon/](backend/internal/daemon/), [agents/](backend/internal/agents/), [tasks/](backend/internal/tasks/), [types/](backend/internal/types/) | 2,319 | 41.8% | HTTP server (`:17171`), CLI, `ps`/`lsof` discovery, AGY+Claude transcript parser, scorer, completed task log. **Bloat:** unused card fields (`Role`, `S1BState`, `Callout`, `Tone`, `StateText` on poll, unused metrics) + dead structs in `types.go`. |
| **3** | **System 1** | [backend/internal/s1/](backend/internal/s1/) | 1,994 | 36.0% | Godspeed prompt, `/v1/systemone` client (`:8080`), SHA-1 cache/queue, GGUF registry & `llama serve` manager. **Bloat:** dead telemetry (`GetTelemetrySnapshot`, `PingSystemOne`, p95/ring buffer), multi-probe bank scaffolding for 1 prompt, unused `AddModel`/`RemoveModel`. |
| — | **Total (prod)** | *+ 235 LOC Go tests* | **5,545** | **100%** | — |

---

## Quick Commands

```bash
# Build Go daemon + native macOS WKWebView app (~100KB)
go -C backend build -o bin/illuminate ./cmd/illuminate
swiftc -O -framework Cocoa -framework WebKit mac/main.swift -o mac/illuminate-hud

# Launch native macOS HUD (auto-starts Go daemon)
./mac/illuminate-hud

# Or run headless and open http://127.0.0.1:17171 in any browser
./backend/bin/illuminate serve

# Monitor code bloat per subsystem
./scripts/bloat.sh

# Verify Go backend + tests + UI JS syntax
go -C backend vet ./... && go -C backend test ./... && for f in ui/js/*.js; do node --check "$f" || exit 1; done

# Log / list completed tasks
./backend/bin/illuminate complete --title "<title>" --summary "<summary>" --verify "<check>"
./backend/bin/illuminate completed
```

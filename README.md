# Illuminate

Minimal real-time agent confidence HUD and completed task log — Go daemon (`http://127.0.0.1:17171`) + native macOS `WKWebView` window (`mac/main.swift`). Zero Electron, zero `node_modules`.

## What It Does
- **Live Agents (`AGENTS (PS)`):** Discovers strictly running `agy` CLI agent sessions via `ps aux` + `lsof` and tails their on-disk JSONL transcripts.
- **Local System-1 Readiness (`godspeed`):** Probes local Clef-Flash (`POST http://127.0.0.1:8080/v1/systemone`) with a single Godspeed readiness prompt and plots confidence vs. context size over turns.
- **Godspeed & Trace Controls:** Launch `/godspeed` → `/fin` runs, inspect local turn traces (`/api/trace`), open PR/commit results, and spin up follow-up agents.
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
    BE <-->|"stateText / p(godspeed)"| S1
    S1 <-->|"noul probe"| LLAMA
    BE <-->|"GET /api/state · GET /api/trace<br/>GET /api/tasks/plan · static ui/"| UI
```

---

## Subsystem Bloat Monitor

Run `make bloat` (or `./scripts/bloat.sh`) anytime to track LOC per subsystem.

| # | Subsystem | Paths | LOC | Share | What Lives Here |
| :--- | :--- | :--- | ---: | ---: | :--- |
| **1** | **UI (mac + web)** | [mac/main.swift](mac/main.swift), [ui/](ui/) | 2,217 | 35.9% | Native macOS `WKWebView` launcher (~90 KB binary) + vanilla HTML/JS/CSS (`ui/`). Zero npm dependencies. |
| **2** | **Daemon & API** | [backend/cmd/](backend/cmd/), [daemon/](backend/internal/daemon/), [agents/](backend/internal/agents/), [tasks/](backend/internal/tasks/), [types/](backend/internal/types/) | 3,105 | 50.3% | HTTP server (`:17171`), CLI, `ps`/`lsof` discovery, transcript/trace parser, scorer, Godspeed runner, `/fin` hook callback, completed task log. |
| **3** | **System 1** | [backend/internal/s1/](backend/internal/s1/) | 846 | 13.7% | Single Godspeed prompt, `/v1/systemone` client (`:8080`), SHA-1 cache/queue, Clef-Flash process detection. |
| — | **Total (prod)** | *+ 363 LOC Go tests* | **6,168** | **100%** | — |

---

## Quick Commands

```bash
# Launch native macOS HUD (rebuilds Go + Swift if stale, auto-starts Go daemon)
make          # or: make start

# Run headless daemon only and open http://127.0.0.1:17171 in any browser
make serve

# Start local Clef-Flash System-1 server (llama serve on :8080)
make s1

# Build both binaries without launching
make build

# Verify Go backend + tests + UI JS syntax
make test

# Install illuminate binaries (~/.local/bin) + agy plugin (pray/godspeed/fin skills + /fin Stop/PreToolUse hooks)
make install

# Monitor code bloat per subsystem
make bloat

# Log / list completed tasks
./backend/bin/illuminate complete --title "<title>" --summary "<summary>" --verify "<check>"
./backend/bin/illuminate completed
```

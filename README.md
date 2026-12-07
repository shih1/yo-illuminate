# Illuminate

Minimal real-time agent confidence HUD and completed task log — Go daemon (`http://127.0.0.1:17171`) + native macOS `WKWebView` window (`mac/main.swift`). Zero Electron, zero `node_modules`.

## What It Does
- **Live Agents (`AGENTS (PS)`):** Discovers strictly running `agy` CLI agent sessions via `ps aux` + `lsof` and tails their on-disk JSONL transcripts.
- **Local System-1 Readiness (`godspeed`):** Probes local Clef-Flash (`POST http://127.0.0.1:8080/v1/systemone`) with a 2-stage load-bearing turn filter + readiness prompt once `/pray` is active, and plots confidence over turns.
- **Phase Lifecycle, Telemetry & Trace:** Tracks `/pray` → `/godspeed` → `/fin` phases with local turn traces (`/api/trace`), S1 diagnostics (`/api/s1/debug`), System-2 readiness diagnosis (`/api/s2/why`), and terminal focus (`/api/agent/focus`).
- **Zero-Git Worktree Isolation:** `/pray` provisions an isolated per-task worktree inside `<repo>/.illuminate/worktrees/<id>` (excluded via `.git/info/exclude`), `/godspeed` executes inside it leaving `main` clean, and the HUD `Fin` tab provides 1-click **Ship** (squash-merge + cleanup) or **Discard**.
- **Completed Task Log:** Append-only log (`~/.illuminate/completed-tasks.jsonl`) recording `PLAN → SESSION → COMMIT → VERIFY` via `illuminate complete`.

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
    BE <-->|"GET /api/state · /api/trace<br/>/api/s1/debug · /api/s2/why · static ui/"| UI
```

---

## Subsystem Bloat Monitor

Run `make bloat` (or `./scripts/bloat.sh`) anytime to track LOC per subsystem.

| # | Subsystem | Paths | LOC | Share | What Lives Here |
| :--- | :--- | :--- | ---: | ---: | :--- |
| **1** | **UI (mac + web)** | [mac/main.swift](mac/main.swift), [ui/](ui/) | 5,100 | 45.9% | Native macOS `WKWebView` launcher (~90 KB binary) + vanilla HTML/JS/CSS (`ui/`). Zero npm dependencies. |
| **2** | **Daemon & API** | [backend/cmd/](backend/cmd/), [daemon/](backend/internal/daemon/), [agents/](backend/internal/agents/), [tasks/](backend/internal/tasks/), [workspace/](backend/internal/workspace/), [types/](backend/internal/types/) | 5,035 | 45.4% | HTTP server (`:17171`), CLI, `ps`/`lsof` discovery, transcript/trace parser, scorer, isolated git worktree workspaces, S2 Why?, terminal focus, `/fin` hook callback, completed task log. |
| **3** | **System 1** | [backend/internal/s1/](backend/internal/s1/) | 966 | 8.7% | 2-stage Clef-Flash filter & readiness prompt, `/v1/systemone` client (`:8080`), SHA-1 cache/queue, Clef-Flash process detection. |
| — | **Total (prod)** | *+ 1,678 LOC Go tests* | **11,101** | **100%** | — |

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

# Manage isolated task workspaces (create / list / ship squash-merge / discard)
./backend/bin/illuminate workspace create --conversation "<id>" --slug "<slug>"
./backend/bin/illuminate workspace ship "<workspace-id>" --message "<commit-msg>"
./backend/bin/illuminate workspace discard "<workspace-id>"
```

# Illuminate

Minimal real-time agent confidence HUD and completed task log.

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
    BE["Backend<br/>(backend/cmd, daemon, agents, tasks, types)"]
    S1["System 1<br/>(backend/internal/s1)"]
    LLAMA["llama serve<br/>POST /v1/systemone"]
    UI["UI<br/>(app/electron + app/ui)"]

    OS <--> BE
    BE <-->|"stateText / p(godspeed) / hot-swap"| S1
    S1 <-->|"noul probe · spawn/stop"| LLAMA
    BE <-->|"HTTP 127.0.0.1:17171 + IPC"| UI
```

---

## Subsystem Bloat Monitor

Run `./scripts/bloat.sh` (or `cd app && npm run bloat`) anytime to track LOC per subsystem.

| # | Subsystem | Paths | LOC | Share | What Lives Here & Known Bloat |
| :--- | :--- | :--- | ---: | ---: | :--- |
| **1** | **UI** | [app/electron/](app/electron/), [app/ui/](app/ui/) | 1,335 | 23.7% | Thin Electron shell & IPC (226), HTML/JS renderer (588), CSS (521). |
| **2** | **Backend** | [backend/cmd/](backend/cmd/), [daemon/](backend/internal/daemon/), [agents/](backend/internal/agents/), [tasks/](backend/internal/tasks/), [types/](backend/internal/types/) | 2,295 | 40.8% | `ps`/`lsof` discovery, AGY+Claude transcript parser, scorer, completed task log, HTTP daemon (`:17171`) & CLI. **Bloat:** unused card fields (`Role`, `S1BState`, `Callout`, `Tone`, `StateText` on poll, unused metrics) + dead structs in `types.go`. |
| **3** | **System 1** | [backend/internal/s1/](backend/internal/s1/) | 1,994 | 35.5% | Godspeed prompt, `/v1/systemone` client, SHA-1 cache/queue, GGUF registry & `llama serve` manager. **Bloat:** dead telemetry (`GetTelemetrySnapshot`, `PingSystemOne`, p95/ring buffer), multi-probe bank scaffolding for 1 prompt, unused `AddModel`/`RemoveModel`. |
| — | **Total (prod)** | *+ 235 LOC Go tests* | **5,624** | **100%** | — |

---

## Quick Commands

```bash
# Monitor code bloat per subsystem
./scripts/bloat.sh
# or: cd app && npm run bloat

# Verify Go backend + tests + Electron JS syntax
cd app && npm run check

# Launch HUD
cd app && npm start

# Log a completed task
./backend/bin/illuminate complete --title "<title>" --summary "<summary>" --verify "<check>"

# List completed tasks
./backend/bin/illuminate completed
```

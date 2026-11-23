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
    subgraph OS["Host OS & Disk"]
        PS["ps aux + lsof"]
        TR["JSONL Transcripts<br/>(~/.gemini, ~/.claude)"]
        GGUF["GGUF Models & Registry<br/>(~/.illuminate/s1-models.json)"]
        LOG["Completed Tasks Log<br/>(~/.illuminate/completed-tasks.jsonl)"]
    end

    subgraph BE["Go Backend (backend/)"]
        S1["1. Agents<br/>processes · transcripts · scorer"]
        S2["2. S1 Core<br/>probes · client · queue · config"]
        S3["3. S1 Model & Server Mgr<br/>models · server"]
        S4["4. Completed Tasks<br/>store"]
        S5["5. Daemon, CLI & Types<br/>main · daemon/server · types"]
    end

    LLAMA["Local llama serve<br/>POST /v1/systemone"]

    subgraph HUD["6. Electron HUD & UI (app/)"]
        EL["Electron Shell & IPC<br/>main · backendClient · ipc/hud"]
        UI["Renderer UI<br/>index · app.css · js/*"]
    end

    PS --> S1
    TR --> S1
    S1 -->|"stateText"| S2
    S2 -->|"noul probe"| LLAMA
    LLAMA -->|"p(godspeed)"| S2

    GGUF <--> S3
    S3 -->|"spawn / stop / swap"| LLAMA

    LOG <--> S4

    S1 --> S5
    S2 --> S5
    S3 --> S5
    S4 --> S5

    S5 <-->|"HTTP 127.0.0.1:17171<br/>(1s poll + hot-swap + plan)"| EL
    EL <-->|"Electron IPC"| UI
```

---

## Subsystem Bloat Monitor

Run `./scripts/bloat.sh` (or `cd app && npm run bloat`) at any time to check live line counts and percentage share per subsystem.

| # | Subsystem | Files | LOC | Share | Role & Known Bloat |
| :--- | :--- | :--- | ---: | ---: | :--- |
| **1** | **Agents (Discovery & Transcripts)** | [processes.go](backend/internal/agents/processes.go), [transcripts.go](backend/internal/agents/transcripts.go), [scorer.go](backend/internal/agents/scorer.go) | 1,322 | 23.5% | `ps`/`lsof` discovery, AGY+Claude JSONL parsing, 2-pass PID matching, 6.4k-char state serializer. **Bloat:** unused `inferRole`, `S1BState`, `Callout`, `Tone`, `StateText` on poll, unused metrics. |
| **2** | **S1 Core (Probe, Client, Queue)** | [probes.go](backend/internal/s1/probes.go), [client.go](backend/internal/s1/client.go), [queue.go](backend/internal/s1/queue.go), [config.go](backend/internal/s1/config.go) | 993 | 17.7% | Godspeed prompt, `/v1/systemone` HTTP client, SHA-1 cache & async coalescing worker queue. **Bloat:** dead telemetry (`GetTelemetrySnapshot`, `PingSystemOne`, p95/ring buffer) + multi-probe bank scaffolding for 1 prompt. |
| **3** | **S1 Model Registry & Server Mgr** | [models.go](backend/internal/s1/models.go), [server.go](backend/internal/s1/server.go) | 1,001 | 17.8% | GGUF auto-discovery, `s1-models.json`, `llama serve` spawn/stop/hot-swap. **Bloat:** unused `AddModel`/`RemoveModel`, heavy `ps aux` & lifecycle plumbing. |
| **4** | **Completed Task Log** | [store.go](backend/internal/tasks/store.go) | 372 | 6.6% | Append-only `completed-tasks.jsonl`, git diff stats, plan reader. Clean & self-contained. |
| **5** | **Daemon, CLI & Shared Types** | [main.go](backend/cmd/illuminate/main.go), [server.go](backend/internal/daemon/server.go), [types.go](backend/internal/types/types.go) | 601 | 10.7% | `illuminate` CLI, HTTP API (`:17171`), shared payload structs. **Bloat:** dead telemetry/multi-probe/unused card fields in `types.go`. |
| **6** | **Electron HUD & UI** | [electron/](app/electron/), [ui/](app/ui/) | 1,335 | 23.7% | Thin Electron window + IPC (226 LOC), HTML/JS renderer (588 LOC), CSS (521 LOC). |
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

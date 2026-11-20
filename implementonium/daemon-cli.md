# Daemon & CLI (`backend/cmd/illuminate/main.go`, `backend/internal/daemon/server.go`)

## Behavior & Invariants
- **One canonical backend (Commandment 1):** A single zero-dependency Go 1.25 binary (`backend/bin/illuminate`) powers both the Electron HUD and terminal CLI—no duplicate JS backend logic.
- **Parent-linked daemon (`serve --watch-stdin`):** Runs local HTTP JSON API on `127.0.0.1:17171`; when started with `--watch-stdin`, exits automatically as soon as the parent Electron process closes stdin.
- **HTTP API surface:**
  - State & settings: `/api/health`, `/api/state` (includes `completedTasks`), `/api/settings` (GET/POST), `/api/mode/toggle` (`AUTO` ↔ `DEMO`), `/api/pin-transcript`.
  - S1 lifecycle & models: `/api/s1/telemetry`, `/api/s1/start`, `/api/s1/stop`, `/api/s1/restart`, `/api/s1/boot`, `/api/s1/ping`, `/api/s1/models`, `/api/s1/models/hot-swap`, `/api/s1/models/add`, `/api/s1/models/remove`.
  - System-2 explainer: `/api/s1/explain-why`.
  - Completed task log: `GET/POST /api/tasks/completed` (append-only `~/.illuminate/completed-tasks.jsonl`, newest-first), `GET /api/tasks/plan?id=<taskId>` (reads linked `implementation_plan.md` or returns an explicit error if missing).
- **CLI subcommands:** `serve`, `state` (`agents`), `procs`, `complete --title ... --summary ... [--plan ...] [--conversation ...] [--commit ...] [--verify ...]`, `completed`, `models [list|use <id>]`, `use <id>`, `why [agentId|transcriptPath]`, `s1 [start|stop|restart|status|boot-on|boot-off]`.
- **Settings mutation hygiene:** Changing `s1Endpoint` resets the S1 probe cache; changing `llmEndpoint` or `llmModel` clears the `WHY?` explanation cache; all changes persist to `~/.illuminate/hud-settings.json`.

## Knobs & Defaults
- Daemon listen address: `127.0.0.1:17171` (`--addr` override), `ReadHeaderTimeout = 5s`.
- Settings defaults (`~/.illuminate/hud-settings.json`): `alwaysOnTop: false`, `allWorkspaces: false`, `pollIntervalMs: 1000`, `loopThreshold: 3`, `s1SleepIdleSec: 60`.
- `DEMO` mode advances its scripted timeline every `2800ms`.

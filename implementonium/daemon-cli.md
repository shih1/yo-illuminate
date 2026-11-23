# Daemon & API (`backend/cmd/illuminate/main.go`, `backend/internal/daemon/server.go`, `backend/internal/tasks/store.go`)

## Behavior & Invariants
- **One canonical backend (Commandment 1):** A single zero-dependency Go binary (`backend/bin/illuminate`) powers the HTTP server, static `ui/` serving, and terminal CLI.
- **Parent-linked daemon (`serve --watch-stdin`):** Runs local HTTP server on `127.0.0.1:17171`; exits automatically when the parent `mac/illuminate-hud` process closes stdin.
- **HTTP API surface (`127.0.0.1:17171`):**
  - `GET /` (serves `ui/` static HTML/CSS/JS)
  - `GET /api/health`
  - `GET /api/state` (live CLI agents, `completedTasks`, `s1Server`, `s1Models`)
  - `GET /api/s1/models` and `POST /api/s1/models/hot-swap` (powers the topbar model selector)
  - `GET/POST /api/tasks/completed` (append-only `~/.illuminate/completed-tasks.jsonl`, newest-first)
  - `GET /api/tasks/plan?id=<taskId>` (reads linked `implementation_plan.md` or returns an explicit error if missing)
- **CLI subcommands:** `serve`, `state` (`agents`), `procs`, `models [list|use <id>]`, `use <id>`, `complete --title ... --summary ... [--plan ...] [--conversation ...] [--commit ...] [--verify ...]`, `completed`.

## Knobs & Defaults
- Daemon listen address: `127.0.0.1:17171` (`--addr` override), `ReadHeaderTimeout = 5s`.

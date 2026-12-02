# Daemon & API (`backend/cmd/illuminate/main.go`, `backend/internal/daemon/`, `backend/internal/tasks/store.go`)

## Behavior & Invariants
- **One canonical backend (Commandment 1):** A single zero-dependency Go binary (`backend/bin/illuminate`) powers the HTTP server, static `ui/` serving, lifecycle hooks, and CLI.
- **Parent-linked daemon (`serve --watch-stdin`):** Serves `http://127.0.0.1:17171` and exits automatically when the parent `mac/illuminate-hud` closes stdin.

## CLI Commands

```text
USAGE:
  illuminate <pid>
  illuminate <command> [flags]

COMMANDS:
  <pid>       Run local Clef-Flash Godspeed calculation synchronously for a live agy PID
  serve       Start local HTTP daemon + UI server (default 127.0.0.1:17171, --watch-stdin)
  state       Print live agy agents, Clef-Flash status, and history as JSON (alias: agents)
  procs       List detected live agy PIDs and CWDs
  complete    Record a completed task to ~/.illuminate/completed-tasks.jsonl and arm /fin
  completed   List completed tasks [--conversation <id>]
  hook        Handle Antigravity lifecycle hook JSON on stdin (PreToolUse / Stop / PreInvocation)
  help        Show usage
```

## HTTP API (`127.0.0.1:17171`)

| Endpoint | Method | Purpose |
| :--- | :--- | :--- |
| `/` | `GET` | Serves static `ui/` assets |
| `/api/health` | `GET` | Daemon liveness probe (polled by `mac/main.swift`) |
| `/api/state` | `GET` | Live `agy` agents, S1 server status, completed tasks, and Godspeed runs |
| `/api/s1/refresh` | `POST` | Clears S1 hash cache while preserving turn history and re-enqueues `/pray` agents |
| `/api/s1/debug` | `GET` | Returns `S1ContextDebug` (`stateText`, filter events, dropped turns, cached score) for `?pid=` or `?conversation=` |
| `/api/s2/why` | `GET` / `POST` | Triggers or reads isolated System-2 diagnosis explaining readiness gaps |
| `/api/trace` | `GET` | Local turn-by-turn trace (`TraceResponse`) for `?pid=` or `?conversation=` |
| `/api/agent/focus` | `POST` | Focuses the agent's terminal/editor (iTerm2, Terminal.app, tmux, Cursor) by PID/TTY/CWD |
| `/api/agent/fin` | `POST` | Callback invoked by the `/fin` `Stop` hook to mark a conversation complete |
| `/api/open-url` | `POST` | Opens an `http(s)` PR or commit URL in the default browser from `WKWebView` |

## Completed Task Storage
- Appends records to `~/.illuminate/completed-tasks.jsonl` and per-conversation files under `~/.illuminate/conversations/<conversation-id>.jsonl` directly via `illuminate complete`.
- Auto-captures git branch/commit/diff stats from CWD and auto-detects `implementation_plan.md` + `transcript_full.jsonl` when present.

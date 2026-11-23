# UI (`mac/main.swift`, `ui/`)

## Behavior & Invariants
- **Native macOS `WKWebView` shell:** `mac/main.swift` (compiled to `mac/illuminate-hud`, ~79 KB) auto-starts `backend/bin/illuminate serve --watch-stdin` and opens `http://127.0.0.1:17171` in a native `NSWindow` + `WKWebView`. Zero Electron, zero `node_modules`.
- **Direct HTTP UI:** `ui/js/` talks directly to `/api/state` (1s poll), `POST /api/s1/models/hot-swap`, and `GET /api/tasks/plan?id=...` via `fetch()`.
- **Topbar:** `ILLUMINATE` title, S1 status pill (honest colored status dot + state), and S1 **model selector** dropdown (`#s1ModelSelect`).
- **Sidebar:**
  - Compact view switcher (`Live` and `Completed` with counts).
  - `AGENTS (PS)`: strictly live CLI processes from `ps aux` (empty when none are running) with repo and Godspeed `%`.
- **Live Agent Cards:** Clean card per live agent showing header, working directory, primary objective, current command, Godspeed `%` (+ delta), inline `GODSPEED` SVG curve (`0% red → 50% amber → 100% green`), and compact telemetry footer (`ctx · cache · step · s1`).
- **Completed Task Log & Inline Plan Viewer:** Selecting `Completed` renders task cards with title, repo, timestamp, summary, single-line `plan · commit · session` trace metadata, verification chips, and a `Plan` toggle that fetches `/api/tasks/plan?id=<taskId>` and displays `implementation_plan.md` inline (or an explicit error if missing).
- **Single Stylesheet:** All UI styles live in `ui/styles/app.css`.

## Knobs & Defaults
- Poll interval: `1000ms`.

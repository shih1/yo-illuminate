# HUD (`app/electron/`, `app/ui/`)

## Behavior & Invariants
- **Thin Electron shell:** `app/electron/` manages the window (`alwaysOnTop: false`) and IPC bridges (`hud:get-state`, `s1:hot-swap`, `tasks:get-plan`, `hud:close`) to the Go daemon (`127.0.0.1:17171`).
- **Topbar:** `ILLUMINATE` title, S1 status pill (honest colored status dot + state), S1 **model selector** dropdown (`#s1ModelSelect`), and close button.
- **Sidebar:**
  - Compact view switcher (`Live` and `Completed` with counts).
  - `AGENTS (PS)`: strictly live CLI processes from `ps aux` (empty when none are running) with repo and Godspeed `%`.
- **Live Agent Cards:** Clean card per live agent showing header, working directory, primary objective, current command, Godspeed `%` (+ delta), inline `GODSPEED` SVG curve (`0% red → 50% amber → 100% green`), and compact telemetry footer (`ctx · cache · step · s1`).
- **Completed Task Log & Inline Plan Viewer:** Selecting `Completed` renders task cards with title, repo, timestamp, summary, single-line `plan · commit · session` trace metadata, verification chips, and a `Plan` toggle that fetches `/api/tasks/plan?id=<taskId>` and displays `implementation_plan.md` inline (or an explicit error if missing).
- **Single Stylesheet:** All HUD styles live in `app/ui/styles/app.css`.

## Knobs & Defaults
- Poll interval: `1000ms`.
- Apple Silicon note: after fresh `npm install`, re-sign `app/node_modules/electron/dist/Electron.app` with `codesign --force --deep --sign -`.

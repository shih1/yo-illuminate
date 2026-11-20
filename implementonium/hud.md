# HUD (`app/electron/`, `app/ui/`)

## Behavior & Invariants
- **Thin Electron shell:** `app/electron/` manages the window (`alwaysOnTop: false`) and IPC bridges (`hud:get-state`, `s1:hot-swap`, `tasks:get-plan`, `hud:close`) to the Go daemon (`127.0.0.1:17171`).
- **Topbar:** Live count badge, S1 status pill, and S1 **model selector** dropdown (`#s1ModelSelect`) for 1-click model hot-swapping.
- **Sidebar:**
  - `AGENTS (PS)`: strictly live CLI processes from `ps aux` (empty when none are running).
  - `VIEWS`: `All Agents` (default) and `Completed` (with count badge).
- **Single Unified Confidence Meter:** Each live agent card renders one always-visible `Confidence vs Context` SVG curve (`0% red → 50% amber → 100% green`) with probe component bars directly below.
- **Completed Task Log & Inline Plan Viewer:** Selecting `Completed` renders task cards showing `PLAN → SESSION → COMMIT → VERIFY` with a `VIEW PLAN` toggle that fetches `/api/tasks/plan?id=<taskId>` and displays `implementation_plan.md` inline (or an explicit error if missing).

## Knobs & Defaults
- Poll interval: `1000ms`.
- Apple Silicon note: after fresh `npm install`, re-sign `app/node_modules/electron/dist/Electron.app` with `codesign --force --deep --sign -`.

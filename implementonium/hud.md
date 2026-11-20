# HUD (`app/electron/`, `app/ui/`)

## Behavior & Invariants
- **Thin Electron shell:** `app/electron/` manages window lifecycle and IPC bridges to the Go daemon (`127.0.0.1:17171`); it owns no scoring or discovery logic.
- **Window policy:** Defaults to `alwaysOnTop: false` and `allWorkspaces: false` (persisted in `~/.illuminate/hud-settings.json`, editable in `SET`).
- **Sidebar & Views:**
  - `VIEWS`: dynamic presets (`All Agents` default, `Local Only` filtering `category === 'local_model'`, and `Completed` showing append-only completed task cards with count badge).
  - `AGENTS (PS)`: live running processes only (empty when none are running), with top-right filter input and sort (`Recent` by `lastActiveMs`, `Largest Context` by latest turn tokens).
  - `CUSTOM VIEWS`: dragging any agent onto the stage (`SPLIT LEFT` / `SPLIT RIGHT` / `SPLIT BELOW`) creates a multi-pane workspace tab (up to 4 panes) and smoothly widens the window.
- **Completed Task Log & Inline Plan Viewer:** Selecting `Completed` renders completed task cards showing the full trace chain (`Plan → Session/Transcript → Commit → Verification`) with a `VIEW PLAN` action that fetches `/api/tasks/plan?id=<taskId>` and renders the linked `implementation_plan.md` inline (or shows an explicit error if missing/unreadable).
- **Continuous Confidence Spectrum (no callout pill):** Composite confidence uses a smooth HSL color ramp directly from `P%` (`hue = P * 1.25`: `0% = red` → `50% = amber` → `100% = green`). No discrete pass/fail gate or `.callout-pill` on agent panes.
- **Confidence-vs-Context monitor + 8 components below:** Each live CLI agent pane renders an always-visible inline SVG curve (`Y = P%`, `X = context tokens` growth, with current `%`, delta, and token count), with all 8 probe components (`GOAL..GUES`) as compact bars directly below (flagging `CNFL >= 25%`).
- **Topbar & overlays:** `AUTO`/`DEMO` mode toggle, clickable `S1` status pill (opens `S1 SERVER` telemetry + `MODELS` registry/hot-swapper), model quick-switcher dropdown, `SET` settings overlay, and per-pane `WHY?` overlay (shows live 8-channel breakdown + triggers on-demand System-2 LLM explanation).

## Knobs & Defaults
- Poll interval: `1000ms`; loop warning threshold: `3`.
- Max panes per custom split view: `4`.
- Apple Silicon note: after fresh `npm install`, re-sign `app/node_modules/electron/dist/Electron.app` with `codesign --force --deep --sign -`.

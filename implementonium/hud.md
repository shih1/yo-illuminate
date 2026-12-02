# HUD & UX (`mac/main.swift`, `ui/`)

## Core Philosophy — Passive Monitor
- **Monitor-only HUD (Oura-ring model):** Observes live `agy` agents and communicates lifecycle state and readiness at a glance. The user triggers `/pray`, `/godspeed`, and `/fin` directly in their terminal.
- **Commandment 1 invariant:** `AGENTS (PS)` shows only running `agy` processes from `ps aux`. If none are running, render `no live agents` — never backfill closed transcripts or synthetic scores.

## Three-Word Lifecycle & Purple Visual Language
All states share one cohesive monochrome purple palette differentiated by shape, border geometry, and elevation (both Dark and Light themes, toggleable via the topbar switch):

| Phase | Trigger | Sidebar Tile Treatment |
| :--- | :--- | :--- |
| **`idle`** | Live `agy` process without `/pray` | Neutral tile, no VU bar, no `%` |
| **`PRAY`** | `/pray` invoked in transcript (`inPray: true`) | Dashed blueprint rectangle (`border: 2px dashed`), purple wash intensifies from `0% → 75%`, vertical VU bar + `%` badge |
| **`GODSPEED`** | `inPray && pPercent >= 75%` (`ctaReady`) or active Godspeed run | Elevated electric neon purple pill-capsule (`⚡ GODSPEED`), full VU bar + `%` badge |
| **`FIN`** | Conversation completed via `/fin` hook or `illuminate complete` | Compact sealed archival bar (`✓ FIN`, `100%`) |

## Layout & Interactions

```text
┌────────────────────────────────────────────────────────────────────────┐
│ ILLUMINATE (click = refresh S1)                       [✨ / 🌙 toggle] │
├────────────────────┬───────────────────────────────────────────────────┤
│ AGENTS (PS)        │ [Trace] [Telemetry] [Pray] [Godspeed] [Fin]       │
│ ────────────────── │                                                   │
│ ┃ repo-a  ⚡ 88%   │  Selected agent phase view:                       │
│ ╻ repo-b  ◌  42%   │  • Trace: turn stepper, tool spans, outputs       │
│   repo-c           │  • Telemetry: turn % chart, S2 Why?, S1 debug,    │
│                    │    and Session Handoff Copy                       │
│                    │  • Pray / Godspeed / Fin: structured spec,        │
│                    │    execution ledger, wake-up report & PR link     │
└────────────────────┴───────────────────────────────────────────────────┘
```

- **Topbar:**
  - `ILLUMINATE` button — triggers `POST /api/s1/refresh` to force a fresh S1 pass across `/pray` agents while preserving turn history.
  - Theme switch (`✨` Light / `🌙` Dark) — persists in `localStorage`.
- **Left Sidebar (`AGENTS (PS)`):**
  - Click tile → select agent (opens `Trace`, or `Fin` if completed).
  - Double-click tile → jump directly to `Telemetry`.
  - Right-click tile → `POST /api/agent/focus` to focus the agent's terminal/editor (iTerm2, Terminal.app, tmux, or Cursor).
- **Right Stage (Progressive Tabs):**
  - `idle` / `pray`: `Trace`, `Telemetry`.
  - `godspeed`: unlocks `Pray`, `Godspeed`.
  - `fin`: unlocks `Fin` (with wake-up report, human verification checklist, `Open Result` via `POST /api/open-url`, and clipboard handoff copy).

## Implementation Notes
- Native macOS `WKWebView` launcher (`mac/main.swift`, zero Electron, zero `node_modules`) starts `backend/bin/illuminate serve --watch-stdin` and opens `http://127.0.0.1:17171`.
- Frontend (`ui/index.html`, `ui/styles/app.css`, `ui/js/{state,meters,sidebar,phases,stage,app}.js`) polls `GET /api/state` every `1000ms`.

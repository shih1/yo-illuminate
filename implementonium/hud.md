# UI (`mac/main.swift`, `ui/`)

## Visual Inspiration
Illuminate borrows from three familiar interfaces:
1. **Modern Chat App Layout:** Left sidebar = list of live `agy` agents (turns green when `P >= 75%`). Right stage = split-screenable monitor.
2. **Audio Voltage / VU Meter:** $P(\text{godspeed} \mid \text{context})$ is a **vertical 10-segment LED meter** that gradually fills up over time.
3. **Local Braintrust-Style Trace Viewer:** Click **Trace** on any live `agy` card or completed conversation to step through each turn (`← Prev` / `Next →` or click any turn in the left rail) and inspect User Input, Tool Spans + outputs, token/cache chips, and Assistant Output — 100% locally from on-disk transcripts (`GET /api/trace?pid=<pid>|conversation=<id>`).

## Wireframes

### 1. Main Desktop HUD (Live + Parallel Split-Screen Monitor)
```text
┌────────────────────────────────────────────────────────────────────────────┐
│ ILLUMINATE          [● S1: ready]  [Model: Clef-Flash Q4_K_M ▾]            │
├──────────────────────┬─────────────────────────────────────────────────────┤
│ [Live (3)] [History] │  ┌──────────────────────┐  ┌──────────────────────┐ │
│                      │  │ agy · api-refactor   │  │ agy · data-ingest    │ │
│ AGENTS (PS)          │  │ ~/yo-illuminate      │  │ ~/analytics          │ │
│ ──────────────────── │  │                      │  │                      │ │
│ ★ api-refactor  88%  │  │  █ 88%   Goal: ...   │  │  ░ 46%   Goal: ...   │ │
│   [READY: GODSPEED]  │  │  █       Cmd: go tst │  │  ░       Cmd: rg ... │ │
│                      │  │  █       Files: 4    │  │  ▒       Files: 2    │ │
│ ● data-ingest   46%  │  │  █       Phrases: 14 │  │  ▒       Phrases: 5  │ │
│                      │  │  █       Errs: 0     │  │  ▒       Errs: 1     │ │
│ ● ui-polish     79%  │  │ [VU]     ctx: 18k    │  │ [VU]     ctx: 9k     │ │
│   [READY: GODSPEED]  │  └──────────────────────┘  └──────────────────────┘ │
│                      │                                                     │
│ ──────────────────── │  ┌────────────────────────────────────────────────┐ │
│ [ ⚡ FULL SEND (2) ] │  │ Swarm Comms / In-Progress Telemetry            │ │
│                      │  │ 12:04 api-refactor -> ui-polish: schema locked │ │
└──────────────────────┴──┴────────────────────────────────────────────────┴─┘
```
- **Left bar:** Shows live `AGENTS (PS)` with a clear visual CTA change (`★` / glow) when an agent is ready for Godspeed, plus a batch action when multiple are ready.
- **Right panel:** Split-screenable monitor showing each agent's vertical VU-style Godspeed meter, current objective, active command, and in-progress telemetry.

### 2. Time-Travel View (Per-Conversation Completed History)
```text
┌──────────────────────┬─────────────────────────────────────────────────────┐
│ [Live (3)] [History] │  Conversation: agy · 7f158b34 (Nov 28 · yo-illum)   │
│                      │  ─────────────────────────────────────────────────  │
│ CONVERSATIONS        │  ✓ Rewrite implementonium specs                     │
│ ──────────────────── │    plan · commit a1b2c3d · go test ./...            │
│ > 7f158b34 (2 done)  │    [View Plan]                                      │
│   9c441e02 (1 done)  │                                                     │
│   3a10bb19 (4 done)  │  ✓ Add vertical VU meter                            │
│                      │    plan · commit d4e5f6g · manual check             │
└──────────────────────┴─────────────────────────────────────────────────────┘
```
- Completed tasks are grouped **per agent conversation** so you can step back in time, pick an old conversation, and inspect everything it completed (plus its `implementation_plan.md`).

### 3. Native / External Integrations (API-First)
```text
Claude Code / Codex Status Bar (via HTTP API :17171)
─────────────────────────────────────────────────────────────────────────────
[yo-illuminate | agy | VU ████░ 82% GODSPEED READY | ctx 18k | 3 swarm live]
```
- Because Illuminate exposes its state over local HTTP, the UI can be consumed as:
  1. The native macOS desktop app (`mac/illuminate-hud`, ~79 KB `WKWebView`).
  2. A compact top monitor strip.
  3. A native status-bar / skill widget inside **Claude Code** or **Codex**.

## Simple Usage Patterns
1. **Glance & Prep:** Keep Illuminate open beside your terminal; watch the vertical VU meters climb as you clarify requirements.
2. **Batch & Full Send:** When multiple agents light up in the left bar, trigger Godspeed across the batch before stepping away.
3. **Monitor Swarms:** Watch split-screen in-progress telemetry (commands, files, errors, peer messages) across parallel agents.
4. **Time-Travel Review:** Switch to `History` to inspect completed tasks and plans per past conversation.

## Current Implementation Notes & Knobs
- Native macOS `WKWebView` (`mac/main.swift`, zero Electron, zero `node_modules`) launches `backend/bin/illuminate serve --watch-stdin` and opens `http://127.0.0.1:17171`.
- Direct `fetch()` polling every `1000ms`; single stylesheet `ui/styles/app.css`.

## Open Questions
1. **Vertical VU meter vs. sparkline:** Should the vertical voltage meter replace the current `GODSPEED` SVG sparkline, or sit side-by-side (vertical VU for instant glance + small sparkline for trend)?
2. **Split-screen layout:** How many parallel panes do you want visible at once (e.g., auto-grid up to 4–6 panes, or manual drag-to-split)?
3. **Compact top-monitor mode:** Do you want a slim always-on-top strip / macOS menu-bar mode in addition to the full window?
4. **Claude Code / Codex status-bar integration:** What exact fields should a minimal `/api/statusline?pid=<pid>` endpoint return so a Claude Code bar skill can render it in one line?

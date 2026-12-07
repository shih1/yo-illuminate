# Implementonium

Human-readable, human-editable behavioral mirror for `yo-illuminate` (**Illuminate**).

Illuminate is a passive macOS HUD ("Oura Ring" for coding agents): it monitors live `agy` CLI sessions via `ps aux` + `lsof`, estimates $P(\text{godspeed} \mid \text{context})$ with local Clef-Flash (`output_tokens = 0`) once `/pray` is active, and tracks the `/pray` → `/godspeed` → `/fin` lifecycle with local trace, telemetry, and System-2 diagnosis views.

## Modules

| Module | Status | Code |
| :--- | :--- | :--- |
| [discovery.md](./discovery.md) | Live (`agy`-only) | `backend/internal/agents/{processes,transcripts,trace}.go` |
| [cta.md](./cta.md) | Live (`/pray` → `⚡ GODSPEED`) | `backend/internal/s1/probes.go`, `backend/internal/agents/scorer.go` |
| [s1-runtime.md](./s1-runtime.md) | Live (2-stage Clef-Flash) | `backend/internal/s1/{config,client,queue,server}.go` |
| [daemon-cli.md](./daemon-cli.md) | Live (`:17171` + CLI) | `backend/cmd/illuminate/main.go`, `backend/internal/daemon/`, `backend/internal/tasks/store.go` |
| [refresh_rate.md](./refresh_rate.md) | Live (Fast/Slow + S1/S2) | `backend/internal/{daemon/server,agents/scorer,agents/transcripts}.go`, `ui/js/{app,state,sidebar,stage}.js` |
| [hud.md](./hud.md) | Live (macOS WKWebView HUD) | `mac/main.swift`, `ui/` |
| [godspeed.md](./godspeed.md) | Live (`/pray` → `/godspeed` → `/fin`) | `.agents/skills/{pray,godspeed,fin}/SKILL.md`, `.agents/plugins/illuminate/` |
| [ui-workflow.md](./ui-workflow.md) | Live (`~/yo-figma`) | External visual prototyping studio |

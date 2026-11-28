# Implementonium

Human-readable, human-editable behavioral mirror and design spec for `yo-illuminate` (**Illuminate**).

Illuminate has two purposes:
1. **Primary — Background Telemetry & CTA ("Oura Ring" for Agents):** Quietly monitor live coding agents, estimate $P(\text{godspeed} \mid \text{context})$ via local/cloud System 1 models, and surface a clear Call to Action when a session is ready for autonomous execution.
2. **Secondary — Agent Swarm & Parallel Execution Manager:** Batch Godspeed-ready tasks, launch parallel workstreams (e.g., stacked/parallel PRs or cascading data analyses) for speed and cost savings, monitor in-progress telemetry, coordinate agent-to-agent communication, and browse per-conversation task history.

## Modules

| Module | Status | Code |
| :--- | :--- | :--- |
| [discovery.md](./discovery.md) | Live + Evolving | `backend/internal/agents/{processes,transcripts}.go` |
| [cta.md](./cta.md) | Live + Evolving | `backend/internal/s1/probes.go`, `backend/internal/agents/scorer.go` |
| [s1-runtime.md](./s1-runtime.md) | Live + Evolving | `backend/internal/s1/{config,client,queue,server,models}.go` |
| [daemon-cli.md](./daemon-cli.md) | Live + Evolving | `backend/cmd/illuminate/main.go`, `backend/internal/daemon/server.go`, `backend/internal/tasks/store.go` |
| [hud.md](./hud.md) | Live + Evolving | `mac/main.swift`, `ui/` |
| [godspeed.md](./godspeed.md) | Live + Evolving | `skills/godspeed/SKILL.md` |
| [agent-comms.md](./agent-comms.md) | Live (v1) | `backend/internal/comms/bus.go`, `backend/cmd/illuminate/main.go` |

# Implementonium

Human-readable, human-editable behavioral mirror of the 3 live `yo-illuminate` subsystems (`mac/` + `ui/`, `backend/` Daemon & API, `backend/internal/s1/` System 1).

## Live Modules

| Module | Code |
| :--- | :--- |
| [discovery.md](./discovery.md) | `backend/internal/agents/{processes,transcripts}.go` |
| [scoring.md](./scoring.md) | `backend/internal/s1/probes.go`, `backend/internal/agents/scorer.go` |
| [s1-runtime.md](./s1-runtime.md) | `backend/internal/s1/{config,client,queue,server,models}.go` |
| [daemon-cli.md](./daemon-cli.md) | `backend/cmd/illuminate/main.go`, `backend/internal/daemon/server.go`, `backend/internal/tasks/store.go` |
| [hud.md](./hud.md) | `mac/main.swift`, `ui/` |
| [godspeed.md](./godspeed.md) | `skills/godspeed/SKILL.md` |

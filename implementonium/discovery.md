# Discovery (`backend/internal/agents/{processes,transcripts}.go`)

## Behavior & Invariants
- **Strictly live `ps aux` CLI processes (Commandment 1):** `FindAgents()` runs `ps aux` + `lsof -d cwd` and returns only running CLI coding agents (`agy`, `claude`, `codex`, `aider`, `openhands`). If none are running, the list is empty — never backfilled from closed transcripts.
- **2-pass PID-to-transcript matching:** Matches exact `repo` from CWD first, then assigns remaining unclaimed transcripts by agent kind.
- **Transcript parsing:** Tails on-disk JSONL transcripts (`~/.gemini/antigravity-cli/brain/<id>/.system_generated/logs/transcript_full.jsonl` and `~/.claude/projects/<project>/<session>.jsonl`) with `(filePath, mtimeMs, size)` caching.

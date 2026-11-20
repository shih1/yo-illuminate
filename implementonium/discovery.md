# Discovery (`backend/internal/agents/processes.go`, `transcripts.go`, `scorer.go`)

## Behavior & Invariants
- **Live processes only (Commandment 1):** `FindAgents` runs `ps aux` + `lsof -a -p <pids> -d cwd -Fn` + optional Ollama `/api/ps`. Never backfill closed or historical transcripts when no agent process is running.
- **Detected categories:**
  - `cli_agent`: running CLI coding agents (`agy`, `claude`, `codex`, `aider`, `openhands`).
  - `local_model`: active local model runners (`ollama run` paired with its backing `llama-server`, standalone `llama.cpp`, `mlx_lm`, `vllm`). Idle background daemons (`ollama serve`, `Ollama hidden`) are filtered out.
- **Transcript tailing & caching:** Reads on-disk JSONL transcripts from Antigravity (`~/.gemini/antigravity-cli/brain/<id>/.system_generated/logs/transcript_full.jsonl`) and Claude Code (`~/.claude/projects/<project>/<session>.jsonl`), cached by `(filePath, mtimeMs, size)`.
- **Prompt cleaning & compression:** Strips harness XML tags (`<USER_REQUEST>`, `<ADDITIONAL_METADATA>`, `<USER_SETTINGS_CHANGE>`) and CLI spinner/git-object noise. Long prompts use head+tail truncation (`TruncateHeadTail`) so both opening context and trailing instructions survive.
- **2-pass PID-to-transcript matching:**
  - **Pass 1:** Match every live CLI process whose `RepoFromCWD` exactly matches an unclaimed transcript's `Repo`.
  - **Pass 2:** Assign remaining unclaimed transcripts to remaining processes so an agent running in `~` never steals another agent's repo-matched transcript.
- **Role inference:** Classifies recent tool activity into human-readable roles (`git ops`, `debugger`, `code monkey`, `builder`, `researcher`, `sys ops`).

## Knobs & Defaults
- Ollama `/api/ps` timeout: `350ms` (`http://127.0.0.1:11434/api/ps`).
- Antigravity transcripts dir: `~/.gemini/antigravity-cli/brain/`.
- Claude Code transcripts dir: `~/.claude/projects/`.
- `TruncateHeadTail` defaults: `maxLen = 650`, `tailRatio = 0.55`.
- Ignored top-level home dirs for repo extraction: `Desktop`, `Downloads`, `Documents`, `Library`.

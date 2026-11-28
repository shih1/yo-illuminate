too ambgious. hyper optimize for agy for now. 



# Discovery (`backend/internal/agents/{processes,transcripts}.go`)

## Behavior & Invariants
- **Strictly live `ps aux` CLI processes (Commandment 1):** `FindAgents()` runs `ps aux` + `lsof -d cwd` and returns only running CLI coding agents (`agy`, `claude`, `codex`, `aider`, `openhands`). If none are running, the live list is empty — never backfilled from closed transcripts.
- **2-pass PID-to-transcript matching:** Matches exact `repo` from CWD first, then assigns remaining unclaimed transcripts by agent kind.
- **Transcript parsing:** Tails on-disk JSONL transcripts with `(filePath, mtimeMs, size)` caching.
- **Live PIDs vs. Historical Conversations:** Live `AGENTS (PS)` strictly reflects running PIDs. Old/closed conversations on disk remain separately browsable so the user can go back in time and inspect what each conversation completed without polluting the live process list.

## What We Derive Per PID (and Where Metadata Lives)

| Signal | Derived From / On-Disk Location | Status |
| :--- | :--- | :--- |
| **PID, Command, CPU/Mem, Uptime** | `ps aux` | Live |
| **Working Dir & Repo Name** | `lsof -a -p <pids> -d cwd -Fn` | Live |
| **Agent Harness** | Process binary/argv (`agy`, `claude`, `codex`, `aider`, `openhands`) | Live |
| **Transcript Path** | `agy`: `~/.gemini/antigravity-cli/brain/<id>/.system_generated/logs/transcript_full.jsonl`<br>`claude`: `~/.claude/projects/<project>/<session>.jsonl` | Live |
| **Model Provider & Model ID** | Parsed from transcript turn metadata (`LatestModel`, e.g., Gemini, Claude, OpenAI) | Live (agy/claude) |
| **Token Usage** | Transcript per-turn `input_tokens`, `cache_read_tokens`, `output_tokens`, `LastTurnContextTokens`, `LastCacheHitRate` | Live (agy/claude) |
| **Artifacts & Plan** | `agy`: `~/.gemini/antigravity-cli/brain/<id>/implementation_plan.md` | Live (agy) |
| **In-Progress Telemetry** | Current tool/command, files read/written, step count, error/stall streaks (critical for parallel swarm visibility) | Live (partial) |
| **Task-Aware Context Length** | Human phrase count vs. high-signal filtered agent length, evaluated relative to task type (directly impacts S1 accuracy & latency) | Planned |

## Context Length & Task-Aware Measurement
Context length has a major impact on System 1 performance (both latency and calibration). Rather than treating raw token/character count as one flat number, Discovery should surface:
- **Human length** (lightweight indicator of how much the human has specified — e.g., phrase count).
- **Agent length** (high-signal output only, after dropping verbose noise/slop).
- **Task-conditioned framing** — measuring whether the context is sufficient *for the kind of task* being attempted (e.g., multi-file code edit vs. UI design vs. data workflow).

## Open Questions
1. **Other harnesses & metadata paths:** Which additional CLI agents need first-class transcript + metadata discovery next (e.g., Codex CLI session logs, Aider history, OpenHands)?
2. **Task-type classification:** How should we tag or infer what the task *is* (code-monkey, UI design, data pipeline, research) so context length is measured against the right baseline?
3. **In-progress telemetry for parallel swarms:** Beyond current command, files touched, and token usage, what per-PID telemetry do you want most when 3–5 agents are running in parallel (e.g., elapsed wall time, consecutive errors/stalls, estimated dollar burn)?
4. **Historical conversation index:** Should time-travel browsing read transcripts directly from `~/.gemini/antigravity-cli/brain/` and `~/.claude/projects/`, or index lightweight per-conversation summaries under `~/.illuminate/`?

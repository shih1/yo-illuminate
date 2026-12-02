# Discovery — `agy` Process & Transcript Tracking (`backend/internal/agents/{processes,transcripts,trace}.go`)

## Behavior & Invariants
- **Strictly live `agy` processes (Commandment 1):** `FindAgents()` runs `ps aux` + `lsof -d cwd` and returns only running `agy` CLI sessions (excluding isolated System-2 helper invocations). If none are running, the live list is empty — never backfilled from closed transcripts.
- **Active conversation binding:** Uses `lsof` open-file descriptors plus 2-pass PID-to-transcript matching (exact `repo` from CWD first, then unclaimed fallback) so `/clear` resets bind cleanly to the new conversation.
- **Transcript parsing:** Tails `~/.gemini/antigravity-cli/brain/<conversation-id>/.system_generated/logs/transcript_full.jsonl` with `(filePath, mtimeMs, size)` caching.

## Signals Derived Per PID

| Signal | Derived From |
| :--- | :--- |
| **PID, TTY, Command, Elapsed** | `ps aux` |
| **Working Dir & Repo Name** | `lsof -a -p <pids> -d cwd -Fn` |
| **Active Transcript Path** | `lsof` open-file binding + `~/.gemini/antigravity-cli/brain/<id>/.system_generated/logs/transcript_full.jsonl` |
| **Model Provider & Model ID** | Transcript turn metadata (`LatestModel`) |
| **Token & Cache Telemetry** | Per-turn `input_tokens`, `cache_read_tokens`, `output_tokens`, `LastTurnContextTokens`, `LastCacheHitRate` |
| **Phase Detection** | `/pray` invocation (`inPray`), active Godspeed run, and `/fin` completion state |
| **Turn Trace & Activity** | Current tool/command, files read/written, step count, human phrase count, agent signal chars, error count |

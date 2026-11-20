# Illuminate

Minimal real-time agent confidence HUD and completed task log.

## What It Does
- **Live Agents (`AGENTS (PS)`):** Discovers strictly running CLI coding agents (`agy`, `claude`, `codex`, `aider`, `openhands`) via `ps aux` + `lsof` and tails their on-disk JSONL transcripts.
- **Local System-1 Confidence (`staged_cm`):** Probes local System One (`POST /v1/systemone`) with a 2-stage code-monkey gate → unsupervised confidence + guess risk geometric mean, rendered as a single `Confidence vs Context` meter.
- **S1 Model Selector:** Topbar dropdown to hot-swap local GGUF / HuggingFace / external HTTP System-1 models (`~/.illuminate/s1-models.json`).
- **Completed Task Log (`Completed`):** Append-only log (`~/.illuminate/completed-tasks.jsonl`) tracing every completed task from `PLAN → SESSION → COMMIT → VERIFY` with an inline `VIEW PLAN` markdown viewer.

## Quick Commands

```bash
# Verify Go backend + tests + Electron JS syntax
cd app && npm run check

# Launch HUD
cd app && npm start

# Log a completed task
./backend/bin/illuminate complete --title "<title>" --summary "<summary>" --verify "<check>"

# List completed tasks
./backend/bin/illuminate completed
```

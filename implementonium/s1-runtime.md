# S1 Runtime & Model Kwargs (`backend/internal/s1/{config,client,queue,server}.go`, `backend/internal/agents/{transcripts,scorer}.go`)

> Interactive spec & filter simulator: [s1.html](./s1.html)

## Design Principle: Hyper-Optimize for Clef-Flash
Illuminate's System 1 runtime is hyper-optimized around one model: **`Clef-Flash` (`POST /v1/systemone`)** with `output_tokens = 0` (single prefill forward pass, `-ub 8192`).

- **Zero registry bloat:** Single model (`clef-flash`), persistent HTTP keep-alive connection pooling.
- **Local or Cloud (Modal) via one env var:** Defaults to `http://127.0.0.1:8080/v1/systemone`; set `ILLUMINATE_S1_URL` to point at a remote/Modal endpoint.

## 2-Stage S1 Pipeline (`POST /v1/systemone`)
Every `/pray` session runs through two Clef-Flash (`output_tokens = 0`) stages sharing the same local endpoint (`127.0.0.1:8080`, optional `ILLUMINATE_S1_FILTER_URL` override for Stage 1):

### Stage 1 — Per-Turn Load-Bearing Gate (`H3` / `A6`)
- Each new user turn (`U1..Uk`) and each new filtered agent reply (`A1..Ak`) is scored **once** (`noul` ≥ `0.50` = keep, `< 0.50` = drop) and cached permanently by SHA-1 (`turnFilterCache` in `queue.go`).
- Runs asynchronously in the background S1 worker ahead of Stage 2 so `/api/state` never blocks.
- Dropped turns are logged as `S1FilterEvent` (`H3` for user side-chatter, `A6` for non-load-bearing agent replies) so side answers never evict the active Pre-Flight Spec.

### Stage 2 — Plain-English Readiness Probe
Passes 3 top-level kwargs on the clean, load-bearing-only `state`:
1. **`model`**: `"clef-flash"`
2. **`questions`**: `{ "godspeed": { "type": "noul", "instructions": "Is the plan clear and complete enough to start coding without asking more questions?" } }`
3. **`state` (`context`)**:
   - **Human Stream (`H1–H3`):** Strip XML wrappers (`H1`), collapse pasted logs/slop (`H2`), drop non-load-bearing turns via Stage 1 (`H3`).
   - **Agent Stream (`A1, A3–A6`):** Drop tool-calling narration (`A1`), strip `file://` URLs (`A3`), collapse fenced code blocks & ASCII wireframes (`A4`), append compact `Files: read=[...] | edited=[...]` (`A5`), drop non-load-bearing replies via Stage 1 (`A6`).
   - **Overflow Safety Guard (`maxStateChars = 16000` runes, ~4k tokens):** Trims oldest human turns at turn boundaries only if exceeded.

## Local Eval Suite (`scripts/eval_s1.py`)
- Builds `~/.illuminate/s1-eval-cases.json` (untracked, never committed) from recent local transcripts and evaluates both Stage 1 (per-turn load-bearing) and Stage 2 (readiness) against live Clef-Flash.

## Live Diagnostics (`GET /api/s1/debug` + HUD Telemetry Tab)
- `GET /api/s1/debug?pid=<pid>` (or `?conversation=<id>`) returns `S1ContextDebug`: exact `stateText`, `model`, `questionPrompt`, Human/Agent raw vs. kept rune counts, `truncated`, `droppedTurns`, `events` (`H1–H2`, `A1–A5`, `OVERFLOW`), and cached `pPercent` / `latencyMs` / `inputTokens`.
- Rendered directly inside the HUD **Telemetry** tab (`ui/js/stage.js`) with `context (state)`, `Filter Log`, `questions`, and `Copy Kwargs JSON`.

## Behavior & Invariants
- **Non-blocking coalescing queue:** Probes Clef-Flash via a single background worker keyed by SHA-1 of serialized context.
- **Honest states (Commandment 1):** Reports exact `scoring` / `updating` / `ready` / `offline` / `no_context` states with zero heuristic fallback.
